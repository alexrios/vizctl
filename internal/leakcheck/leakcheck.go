// Package leakcheck scans diagram sources and rendered assets for private paths,
// emails, secrets, disallowed URLs, and deny-list terms, including split tokens
// across SVG/XML/HTML text elements and Excalidraw/JSON nodes.
package leakcheck

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/alexrios/vizctl/internal/cli"
)

var defaultAllowHosts = map[string]bool{
	"localhost":       true,
	"127.0.0.1":       true,
	"::1":             true,
	"www.w3.org":      true,
	"vega.github.io":  true,
	"json-schema.org": true,
	"d2lang.com":      true,
	"mermaid.js.org":  true,
	"plantuml.com":    true,
	"excalidraw.com":  true,
}

var binaryExtensions = map[string]bool{
	".png":   true,
	".jpg":   true,
	".jpeg":  true,
	".gif":   true,
	".webp":  true,
	".ico":   true,
	".pdf":   true,
	".pyc":   true,
	".woff":  true,
	".woff2": true,
	".ttf":   true,
	".otf":   true,
	".zip":   true,
	".gz":    true,
}

var ignoredDirs = map[string]bool{
	".git":         true,
	"__pycache__":  true,
	"node_modules": true,
	".venv":        true,
}

var xmlExtensions = map[string]bool{
	".svg":   true,
	".xml":   true,
	".html":  true,
	".htm":   true,
	".xhtml": true,
}

var jsonExtensions = map[string]bool{
	".excalidraw": true,
	".json":       true,
}

type boundedPattern struct {
	prefilter string
	re        *regexp.Regexp
	okBound   func(text string, start, end int) bool
}

var pathPatterns = []boundedPattern{
	{
		prefilter: "/Users/",
		re:        regexp.MustCompile(`/Users/[A-Za-z0-9_.-]+`),
		okBound:   notPrecededByUnixPathChar,
	},
	{
		prefilter: "/home/",
		re:        regexp.MustCompile(`/home/[A-Za-z0-9_.-]+`),
		okBound:   notPrecededByUnixPathChar,
	},
	{
		prefilter: "sers",
		re:        regexp.MustCompile(`[A-Za-z]:(?:\\\\?|/)[Uu]sers(?:\\\\?|/)[A-Za-z0-9_.-]+`),
		okBound:   notPrecededByAlphaNum,
	},
	{
		prefilter: "/workspace/",
		re:        regexp.MustCompile(`/workspace/`),
		okBound:   notPrecededByUnixPathChar,
	},
	{
		prefilter: "/root/",
		re:        regexp.MustCompile(`/root/`),
		okBound:   notPrecededByUnixPathChar,
	},
	{
		prefilter: "~/",
		re:        regexp.MustCompile(`~/[A-Za-z0-9_.-]+/`),
		okBound:   notPrecededByTildePathChar,
	},
}

var emailPattern = boundedPattern{
	re:      regexp.MustCompile(`[A-Za-z0-9_%+-][A-Za-z0-9._%+-]*@[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?\.[A-Za-z]{2,}`),
	okBound: notPrecededByEmailLocalChar,
}

var assetDomainRe = regexp.MustCompile(
	`(?i)^(?:` +
		`\d+(?:\.\d+)?x\.(?:png|jpe?g|gif|webp|svg|ico|avif|bmp|tiff?|woff2?|ttf|otf|eot)[A-Za-z0-9_-]*` +
		`|[A-Za-z0-9._-]+\.(?:png|jpe?g|gif|webp|svg|ico|avif|bmp|tiff?|woff2?|ttf|otf|eot)` +
		`)$`,
)

type secretRule struct {
	prefix string
	re     *regexp.Regexp
}

var secretPatterns = []secretRule{
	{prefix: "AKIA", re: regexp.MustCompile(`AKIA[0-9A-Z]{16}`)},
	{prefix: "ASIA", re: regexp.MustCompile(`ASIA[0-9A-Z]{16}`)},
	{prefix: "glpat-", re: regexp.MustCompile(`glpat-[A-Za-z0-9_.-]{20,}`)},
	{prefix: "gh", re: regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{30,}`)},
	{prefix: "github_pat_", re: regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`)},
	{prefix: "xox", re: regexp.MustCompile(`xox[baprs]-[A-Za-z0-9-]{10,}`)},
	{prefix: "-----BEGIN ", re: regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`)},
}

var (
	schemeRe        = regexp.MustCompile(`(?i)https?://`)
	whitespaceRe    = regexp.MustCompile(`[\r\n\t]+`)
	hostSplitRe     = regexp.MustCompile(`[\s,]+`)
	xmlEntitySuffix = []string{"&quot;", "&apos;", "&gt;", "&lt;", "&#34;", "&#39;"}
)

const (
	urlStopChars  = " \t\r\n\"'<>`"
	trailingPunct = ".,;:!?)']}>\""
)

type denyRule struct {
	key     string
	label   string
	re      *regexp.Regexp
	wholeWd bool
}

type Hit struct {
	Category string
	File     string
	Source   string
	Detail   string
	Snippet  string
}

type cliOptions struct {
	paths      []string
	denyList   string
	hasDeny    bool
	allowHosts []string
	showHelp   bool
}

// Run executes the leak-check CLI subcommand and returns its exit code:
// 0 when clean, 1 when hits are found, and 2 on CLI/path/deny-list usage errors.
func Run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "leak_check: error: %v\n", err)
		return 2
	}
	if opts.showHelp {
		printHelp(stdout)
		return 0
	}

	rawPaths := opts.paths
	if len(rawPaths) == 0 {
		rawPaths = []string{"."}
	}

	targets := make([]string, 0, len(rawPaths))
	for _, rawP := range rawPaths {
		if _, err := os.Stat(rawP); err != nil {
			fmt.Fprintf(stderr, "leak_check: error: path not found: %s\n", rawP)
			return 2
		}
		targets = append(targets, filepath.Clean(rawP))
	}

	var (
		denyPath  string
		denyInfo  fs.FileInfo
		denyRules []denyRule
	)
	if opts.hasDeny {
		if strings.TrimSpace(opts.denyList) == "" {
			fmt.Fprintln(stderr, "leak_check: error: --deny-list path cannot be empty")
			return 2
		}
		info, err := os.Stat(opts.denyList)
		if err != nil {
			fmt.Fprintf(stderr, "leak_check: error: deny-list file not found: %s\n", opts.denyList)
			return 2
		}
		if info.IsDir() {
			fmt.Fprintf(stderr, "leak_check: error: deny-list path is a directory: %s\n", opts.denyList)
			return 2
		}
		denyPath = filepath.Clean(opts.denyList)
		denyInfo = info
		if err := checkDenyListOutsideTargets(opts.denyList, denyInfo, rawPaths); err != nil {
			fmt.Fprintf(stderr, "leak_check: error: %v\n", err)
			return 2
		}
		rules, err := loadDenyRules(opts.denyList)
		if err != nil {
			fmt.Fprintf(stderr, "leak_check: error: %v\n", err)
			return 2
		}
		denyRules = rules
	}

	allowHosts := buildAllowHosts(opts.allowHosts, os.Getenv("ALLOW_HOSTS"))

	files, err := collectFiles(targets, denyPath, denyInfo)
	if err != nil {
		fmt.Fprintf(stderr, "leak_check: error: %v\n", err)
		return 2
	}

	var allHits []Hit
	for _, fpath := range files {
		hits, err := scanFile(fpath, denyRules, allowHosts)
		if err != nil {
			fmt.Fprintf(stderr, "leak_check: error: %v\n", err)
			return 2
		}
		allHits = append(allHits, hits...)
	}

	targetsLabel := strings.Join(rawPaths, ", ")
	if len(allHits) > 0 {
		for _, hit := range allHits {
			fmt.Fprintf(stdout, "[%s] %s:%s: %s\n", hit.Category, hit.File, hit.Source, hit.Snippet)
		}
		fmt.Fprintf(stderr, "leak_check: %d hit(s) in %s\n", len(allHits), targetsLabel)
		return 1
	}

	fmt.Fprintf(stdout, "leak_check: clean (%s)\n", targetsLabel)
	return 0
}

func parseArgs(args []string) (cliOptions, error) {
	var opts cliOptions
	sc := cli.NewScanner(args)
	for sc.Next() {
		if !sc.IsFlag() {
			opts.paths = append(opts.paths, sc.Raw())
			continue
		}
		switch sc.Name() {
		case "-h", "--help":
			opts.showHelp = true
			return opts, nil
		case "--deny-list":
			v, err := sc.Value()
			if err != nil {
				return opts, err
			}
			opts.denyList, opts.hasDeny = v, true
		case "--allow-host":
			v, err := sc.Value()
			if err != nil {
				return opts, err
			}
			opts.allowHosts = append(opts.allowHosts, v)
		default:
			return opts, fmt.Errorf("unrecognized argument: %s", sc.Raw())
		}
	}
	return opts, nil
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, `Usage: vizctl leak-check [PATHS...] [--deny-list FILE] [--allow-host HOST ...]

Scan diagram sources and rendered assets (SVG, D2, Excalidraw, HTML, Markdown)
for private paths, emails, secrets, disallowed URLs, and deny-list terms.

Options:
  --deny-list FILE   Optional file with one forbidden term per line ('#' comments
                     and blank lines ignored; 'word:<term>' matches whole words).
                     Must live outside scanned paths.
  --allow-host HOST  Extend the safe URL host allow-list (repeatable; also reads
                     ALLOW_HOSTS env var).
  -h, --help         Show this help message and exit.`)
}

func normalizeHost(raw string) string {
	host := strings.ToLower(strings.TrimSpace(raw))
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}
	return strings.TrimRight(host, ".")
}

func buildAllowHosts(cliHosts []string, envHosts string) map[string]bool {
	allowed := make(map[string]bool, len(defaultAllowHosts)+len(cliHosts))
	for h := range defaultAllowHosts {
		allowed[h] = true
	}
	groups := append(slices.Clone(cliHosts), envHosts)
	for _, group := range groups {
		trimmed := strings.TrimSpace(group)
		if trimmed == "" {
			continue
		}
		for _, token := range hostSplitRe.Split(trimmed, -1) {
			if norm := normalizeHost(token); norm != "" {
				allowed[norm] = true
			}
		}
	}
	return allowed
}

func loadDenyRules(denyPath string) ([]denyRule, error) {
	raw, err := os.ReadFile(denyPath)
	if err != nil {
		return nil, fmt.Errorf("cannot read deny-list '%s': %w", denyPath, err)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(raw) {
		return nil, fmt.Errorf("cannot read deny-list '%s': invalid UTF-8 encoding", denyPath)
	}

	var rules []denyRule
	for idx, rawLine := range splitLines(string(raw)) {
		lineno := idx + 1
		stripped := strings.TrimSpace(rawLine)
		if stripped == "" || strings.HasPrefix(stripped, "#") {
			continue
		}
		if after, ok := strings.CutPrefix(stripped, "word:"); ok {
			term := strings.TrimSpace(after)
			if term == "" {
				return nil, fmt.Errorf("empty 'word:' entry in deny-list '%s' line %d", denyPath, lineno)
			}
			re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(term))
			if err != nil {
				return nil, err
			}
			rules = append(rules, denyRule{
				key:     "word:" + strings.ToLower(term),
				label:   term,
				re:      re,
				wholeWd: true,
			})
		} else {
			re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(stripped))
			if err != nil {
				return nil, err
			}
			rules = append(rules, denyRule{
				key:   "sub:" + strings.ToLower(stripped),
				label: stripped,
				re:    re,
			})
		}
	}
	return rules, nil
}

func checkDenyListOutsideTargets(denyPath string, denyInfo fs.FileInfo, targets []string) error {
	denyAbs, err := filepath.Abs(denyPath)
	if err != nil {
		return err
	}
	denyReal := evalRealPath(denyAbs)

	for _, target := range targets {
		targetInfo, err := os.Stat(target)
		if err != nil {
			continue
		}
		targetAbs, err := filepath.Abs(target)
		if err != nil {
			return err
		}
		targetReal := evalRealPath(targetAbs)

		if targetInfo.IsDir() {
			if isWithinOrEqual(denyReal, targetReal) ||
				isWithinOrEqual(denyAbs, targetAbs) ||
				os.SameFile(denyInfo, targetInfo) {
				return fmt.Errorf(
					"deny-list '%s' resolves inside scanned target '%s'; keep the deny-list outside scanned paths so it never ships",
					denyPath, target,
				)
			}
		} else {
			if denyReal == targetReal || denyAbs == targetAbs || os.SameFile(denyInfo, targetInfo) {
				return fmt.Errorf(
					"deny-list '%s' matches scanned file '%s'; keep the deny-list outside scanned paths so it never ships",
					denyPath, target,
				)
			}
		}
	}
	return nil
}

func evalRealPath(absPath string) string {
	if resolved, err := filepath.EvalSymlinks(absPath); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(absPath)
}

func isWithinOrEqual(child, dir string) bool {
	child = filepath.Clean(child)
	dir = filepath.Clean(dir)
	if child == dir {
		return true
	}
	rel, err := filepath.Rel(dir, child)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return false
	}
	return true
}

func collectFiles(targets []string, denyPath string, denyInfo fs.FileInfo) ([]string, error) {
	var discovered []string
	seenReal := make(map[string]bool)

	for _, target := range targets {
		info, err := os.Stat(target)
		if err != nil {
			return nil, fmt.Errorf("path not found: %s", target)
		}

		if info.Mode().IsRegular() {
			if denyInfo != nil && os.SameFile(info, denyInfo) {
				return nil, fmt.Errorf("deny-list '%s' matches scanned file '%s'", denyPath, target)
			}
			ext := strings.ToLower(filepath.Ext(target))
			if !binaryExtensions[ext] {
				abs, err := filepath.Abs(target)
				if err != nil {
					return nil, err
				}
				real := evalRealPath(abs)
				if !seenReal[real] {
					seenReal[real] = true
					discovered = append(discovered, target)
				}
			}
			continue
		}

		if info.IsDir() {
			if err := walkTargetDir(target, denyPath, denyInfo, seenReal, &discovered); err != nil {
				return nil, err
			}
			continue
		}

		return nil, fmt.Errorf("unsupported path type: '%s'", target)
	}

	return discovered, nil
}

func walkTargetDir(
	root string,
	denyPath string,
	denyInfo fs.FileInfo,
	seenReal map[string]bool,
	discovered *[]string,
) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		return fmt.Errorf("cannot read '%s': %w", root, err)
	}
	// os.ReadDir returns entries sorted by filename; collect subdirectories and files
	// identically to Python's topdown os.walk with sorted dirs and sorted files.
	var subdirs []string
	for _, entry := range entries {
		name := entry.Name()
		fullPath := filepath.Join(root, name)

		// Distinguish directories vs files (note: os.walk treats symlinked dirs as files/non-walked
		// unless followlinks=True, while fpath.is_file() follows symlinks to regular files).
		if entry.IsDir() {
			if !ignoredDirs[name] {
				subdirs = append(subdirs, fullPath)
			}
			continue
		}

		fi, statErr := os.Stat(fullPath)
		if denyInfo != nil && statErr == nil && os.SameFile(fi, denyInfo) {
			return fmt.Errorf(
				"deny-list '%s' resolves to scanned file '%s'; keep the deny-list outside scanned paths so it never ships",
				denyPath, fullPath,
			)
		}
		ext := strings.ToLower(filepath.Ext(name))
		if binaryExtensions[ext] {
			continue
		}
		if statErr != nil || !fi.Mode().IsRegular() {
			continue
		}
		abs, absErr := filepath.Abs(fullPath)
		if absErr != nil {
			continue
		}
		real, realErr := filepath.EvalSymlinks(abs)
		if realErr != nil {
			continue
		}
		real = filepath.Clean(real)
		if !seenReal[real] {
			seenReal[real] = true
			*discovered = append(*discovered, fullPath)
		}
	}

	for _, subdir := range subdirs {
		if err := walkTargetDir(subdir, denyPath, denyInfo, seenReal, discovered); err != nil {
			return err
		}
	}
	return nil
}

func readTextIfNonBinary(path string) (string, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false, fmt.Errorf("cannot read '%s': %w", path, err)
	}
	if len(raw) >= 2 {
		if raw[0] == 0xFF && raw[1] == 0xFE {
			text, ok := decodeUTF16Strict(raw[2:], true)
			return text, ok, nil
		}
		if raw[0] == 0xFE && raw[1] == 0xFF {
			text, ok := decodeUTF16Strict(raw[2:], false)
			return text, ok, nil
		}
	}
	if bytes.IndexByte(raw, 0) != -1 {
		return "", false, nil
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if utf8.Valid(raw) {
		return string(raw), true, nil
	}
	return strings.ToValidUTF8(string(raw), "\uFFFD"), true, nil
}

func decodeUTF16Strict(raw []byte, littleEndian bool) (string, bool) {
	if len(raw)%2 != 0 {
		return "", false
	}
	n := len(raw) / 2
	u16 := make([]uint16, n)
	for i := range n {
		b0, b1 := raw[2*i], raw[2*i+1]
		if littleEndian {
			u16[i] = uint16(b0) | uint16(b1)<<8
		} else {
			u16[i] = uint16(b0)<<8 | uint16(b1)
		}
	}

	var b strings.Builder
	b.Grow(len(raw))
	for i := 0; i < len(u16); i++ {
		r1 := rune(u16[i])
		if r1 >= 0xD800 && r1 <= 0xDBFF {
			if i+1 >= len(u16) {
				return "", false
			}
			r2 := rune(u16[i+1])
			if r2 < 0xDC00 || r2 > 0xDFFF {
				return "", false
			}
			b.WriteRune(utf16.DecodeRune(r1, r2))
			i++
			continue
		}
		if r1 >= 0xDC00 && r1 <= 0xDFFF {
			return "", false
		}
		b.WriteRune(r1)
	}
	return b.String(), true
}

type urlCandidate struct {
	url   string
	start int
	end   int
}

func extractURLs(text string) []urlCandidate {
	var results []urlCandidate
	n := len(text)
	for _, loc := range schemeRe.FindAllStringIndex(text, -1) {
		start := loc[0]
		end := start
		for end < n && !strings.ContainsRune(urlStopChars, rune(text[end])) {
			end++
		}
		chunk := text[start:end]
		sepIdx := strings.Index(chunk, "://")
		if sepIdx == -1 {
			continue
		}
		schemeEnd := sepIdx + 3
		if len(chunk) <= schemeEnd {
			continue
		}

		slashIdx := len(chunk)
		for _, delim := range []byte{'/', '?', '#'} {
			if idx := strings.IndexByte(chunk[schemeEnd:], delim); idx != -1 && schemeEnd+idx < slashIdx {
				slashIdx = schemeEnd + idx
			}
		}
		hasAtInAuthority := strings.Contains(chunk[schemeEnd:slashIdx], "@")

		var (
			parenDepth   int
			bracketDepth int
			braceDepth   int
			cut          = len(chunk)
		)
	scanLoop:
		for i := schemeEnd; i < len(chunk); i++ {
			ch := chunk[i]
			inUserinfoZone := i < slashIdx && hasAtInAuthority
			switch ch {
			case '(':
				parenDepth++
			case ')':
				if parenDepth > 0 {
					parenDepth--
				} else if !inUserinfoZone {
					cut = i
					break scanLoop
				}
			case '[':
				bracketDepth++
			case ']':
				if bracketDepth > 0 {
					bracketDepth--
				} else if !inUserinfoZone {
					cut = i
					break scanLoop
				}
			case '{':
				braceDepth++
			case '}':
				if braceDepth > 0 {
					braceDepth--
				} else if !inUserinfoZone {
					cut = i
					break scanLoop
				}
			}
		}

		cleaned := cleanURL(chunk[:cut])
		if len(cleaned) <= schemeEnd {
			continue
		}
		results = append(results, urlCandidate{
			url:   cleaned,
			start: start,
			end:   start + len(cleaned),
		})
	}
	return results
}

func cleanURL(raw string) string {
	lowerCheck := true
	for lowerCheck && raw != "" {
		lowerCheck = false
		low := strings.ToLower(raw)
		for _, suffix := range xmlEntitySuffix {
			if strings.HasSuffix(low, suffix) {
				raw = raw[:len(raw)-len(suffix)]
				lowerCheck = true
				break
			}
		}
	}
	raw = strings.TrimRight(raw, `\`)
	for raw != "" && strings.ContainsRune(trailingPunct, rune(raw[len(raw)-1])) {
		ch := raw[len(raw)-1]
		if opener, isCloser := closerToOpener(ch); isCloser {
			if strings.Count(raw, string(ch)) <= strings.Count(raw, string(opener)) {
				break
			}
		}
		raw = raw[:len(raw)-1]
	}
	return raw
}

func closerToOpener(ch byte) (byte, bool) {
	switch ch {
	case ')':
		return '(', true
	case ']':
		return '[', true
	case '}':
		return '{', true
	default:
		return 0, false
	}
}

func rawAuthority(rawURL string) string {
	_, afterScheme, ok := strings.Cut(rawURL, "://")
	if !ok {
		return ""
	}
	end := len(afterScheme)
	for _, delim := range []byte{'/', '?', '#'} {
		if idx := strings.IndexByte(afterScheme, delim); idx != -1 && idx < end {
			end = idx
		}
	}
	return afterScheme[:end]
}

func checkURLLeak(rawURL string, allowHosts map[string]bool) string {
	auth := rawAuthority(rawURL)
	if strings.Contains(auth, "@") {
		return "userinfo:" + rawURL
	}
	if strings.Contains(auth, `\`) {
		return "backslash-netloc:" + rawURL
	}

	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "malformed:" + rawURL
	}
	if parsed.User != nil || strings.Contains(parsed.Host, "@") {
		return "userinfo:" + rawURL
	}
	if strings.Contains(parsed.Host, `\`) {
		return "backslash-netloc:" + rawURL
	}

	rawHost := parsed.Hostname()
	if rawHost == "" {
		return "missing-host:" + rawURL
	}
	host := normalizeHost(rawHost)
	if host == "" || !allowHosts[host] {
		return "host:" + host + ":" + rawURL
	}
	return ""
}

func makeSnippet(text string, start, end int) string {
	const maxLen = 180
	single := strings.TrimSpace(whitespaceRe.ReplaceAllString(text, " "))
	singleRunes := []rune(single)
	if len(singleRunes) <= maxLen {
		return single
	}
	target := strings.TrimSpace(whitespaceRe.ReplaceAllString(text[start:end], " "))
	targetRunes := []rune(target)
	pos := -1
	if len(targetRunes) > 0 {
		if bytePos := strings.Index(single, target); bytePos != -1 {
			pos = utf8.RuneCountInString(single[:bytePos])
		}
	}
	if pos == -1 {
		return string(singleRunes[:maxLen-3]) + "..."
	}
	half := max(20, (maxLen-len(targetRunes))/2)
	left := max(0, pos-half)
	right := min(len(singleRunes), pos+len(targetRunes)+half)
	prefix := ""
	if left > 0 {
		prefix = "..."
	}
	suffix := ""
	if right < len(singleRunes) {
		suffix = "..."
	}
	return prefix + string(singleRunes[left:right]) + suffix
}

func scanTextUnit(
	text string,
	fileLabel string,
	source string,
	denyRules []denyRule,
	allowHosts map[string]bool,
) []Hit {
	if text == "" {
		return nil
	}

	var hits []Hit

	// 1. Deny-list rules.
	for _, rule := range denyRules {
		var spans [][2]int
		if rule.wholeWd {
			spans = findAllWithBoundaries(text, rule.re, hasWordBoundaries)
		} else {
			for _, loc := range rule.re.FindAllStringIndex(text, -1) {
				spans = append(spans, [2]int{loc[0], loc[1]})
			}
		}
		for _, sp := range spans {
			hits = append(hits, Hit{
				Category: "deny",
				File:     fileLabel,
				Source:   source,
				Detail:   rule.key,
				Snippet:  makeSnippet(text, sp[0], sp[1]),
			})
		}
	}

	// 2. Local machine / home paths (prefiltered by literal substring).
	if strings.IndexByte(text, '/') >= 0 || strings.IndexByte(text, '\\') >= 0 {
		for _, pat := range pathPatterns {
			if pat.prefilter != "" && !strings.Contains(text, pat.prefilter) {
				continue
			}
			for _, sp := range findAllWithBoundaries(text, pat.re, pat.okBound) {
				hits = append(hits, Hit{
					Category: "path",
					File:     fileLabel,
					Source:   source,
					Detail:   text[sp[0]:sp[1]],
					Snippet:  makeSnippet(text, sp[0], sp[1]),
				})
			}
		}
	}

	// 3. URLs & authority spans (used to avoid double-tagging URL userinfo as [email]).
	var authoritySpans [][2]int
	if strings.Contains(text, "://") {
		urlCandidates := extractURLs(text)
		authoritySpans = make([][2]int, 0, len(urlCandidates))
		for _, cand := range urlCandidates {
			if sep := strings.Index(cand.url, "://"); sep != -1 {
				authStart := cand.start + sep + 3
				relEnd := len(cand.url)
				for _, delim := range []byte{'/', '?', '#'} {
					if idx := strings.IndexByte(cand.url[sep+3:], delim); idx != -1 && sep+3+idx < relEnd {
						relEnd = sep + 3 + idx
					}
				}
				authoritySpans = append(authoritySpans, [2]int{authStart, cand.start + relEnd})
			}
			if leakKey := checkURLLeak(cand.url, allowHosts); leakKey != "" {
				hits = append(hits, Hit{
					Category: "url",
					File:     fileLabel,
					Source:   source,
					Detail:   cand.url,
					Snippet:  makeSnippet(text, cand.start, cand.end),
				})
			}
		}
	}

	// 4. Email addresses (filtering retina/asset suffixes like icon@2x.png).
	if strings.IndexByte(text, '@') >= 0 {
		for _, sp := range findAllWithBoundaries(text, emailPattern.re, emailPattern.okBound) {
			candidate := text[sp[0]:sp[1]]
			atRel := strings.IndexByte(candidate, '@')
			if atRel == -1 {
				continue
			}
			atOffset := sp[0] + atRel
			inAuthority := slices.ContainsFunc(authoritySpans, func(a [2]int) bool {
				return a[0] <= atOffset && atOffset < a[1]
			})
			if inAuthority {
				continue
			}
			_, domain, _ := strings.Cut(candidate, "@")
			if assetDomainRe.MatchString(domain) {
				continue
			}
			hits = append(hits, Hit{
				Category: "email",
				File:     fileLabel,
				Source:   source,
				Detail:   strings.ToLower(candidate),
				Snippet:  makeSnippet(text, sp[0], sp[1]),
			})
		}
	}

	// 5. High-confidence secrets / tokens / private keys (prefiltered by literal prefix).
	for _, pat := range secretPatterns {
		if !strings.Contains(text, pat.prefix) {
			continue
		}
		for _, loc := range pat.re.FindAllStringIndex(text, -1) {
			hits = append(hits, Hit{
				Category: "secret",
				File:     fileLabel,
				Source:   source,
				Detail:   text[loc[0]:loc[1]],
				Snippet:  makeSnippet(text, loc[0], loc[1]),
			})
		}
	}

	return hits
}

func scanFile(path string, denyRules []denyRule, allowHosts map[string]bool) ([]Hit, error) {
	content, ok, err := readTextIfNonBinary(path)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}

	type exactKey struct {
		category, file, source, detail string
	}
	type fileDetailKey struct {
		category, file, detail string
	}

	var (
		collected      []Hit
		seenExact      = make(map[exactKey]bool)
		seenFileDetail = make(map[fileDetailKey]bool)
	)

	record := func(candidates []Hit, isReconstructed bool) {
		for _, h := range candidates {
			fdKey := fileDetailKey{h.Category, h.File, h.Detail}
			if isReconstructed && seenFileDetail[fdKey] {
				continue
			}
			eKey := exactKey{h.Category, h.File, h.Source, h.Detail}
			if seenExact[eKey] {
				continue
			}
			seenExact[eKey] = true
			seenFileDetail[fdKey] = true
			collected = append(collected, h)
		}
	}

	// Pass 1: Line-by-line scan splitting on \r\n, \n, and bare \r without allocating a []string slice.
	lineIdx := 0
	for start := 0; start <= len(content); {
		if start == len(content) && lineIdx > 0 {
			break
		}
		end := start
		for end < len(content) && content[end] != '\n' && content[end] != '\r' {
			end++
		}
		line := content[start:end]
		lineIdx++
		record(
			scanTextUnit(line, path, strconv.Itoa(lineIdx), denyRules, allowHosts),
			false,
		)
		if end >= len(content) {
			break
		}
		if content[end] == '\r' && end+1 < len(content) && content[end+1] == '\n' {
			start = end + 2
		} else {
			start = end + 1
		}
	}

	// Pass 2: Structured / split-token reconstruction for XML/SVG/HTML and Excalidraw/JSON.
	ext := strings.ToLower(filepath.Ext(path))
	switch {
	case xmlExtensions[ext]:
		isHTML := ext == ".html" || ext == ".htm"
		for _, stream := range extractXMLReconstructions(content, allowHosts, isHTML) {
			record(
				scanTextUnit(stream, path, "svg-text", denyRules, allowHosts),
				true,
			)
		}
	case jsonExtensions[ext]:
		jsonTexts, jsonLinks := extractJSONReconstructions(content, allowHosts)
		for _, stream := range jsonLinks {
			record(
				scanTextUnit(stream, path, "json-link", denyRules, allowHosts),
				true,
			)
		}
		for _, stream := range jsonTexts {
			record(
				scanTextUnit(stream, path, "json-text", denyRules, allowHosts),
				true,
			)
		}
	}

	return collected, nil
}

func findAllWithBoundaries(
	text string,
	re *regexp.Regexp,
	okBound func(text string, start, end int) bool,
) [][2]int {
	var matches [][2]int
	offset := 0
	for offset <= len(text) {
		loc := re.FindStringIndex(text[offset:])
		if loc == nil {
			break
		}
		start := offset + loc[0]
		end := offset + loc[1]
		if okBound == nil || okBound(text, start, end) {
			matches = append(matches, [2]int{start, end})
			if end > start {
				offset = end
			} else {
				_, w := utf8.DecodeRuneInString(text[start:])
				if w == 0 {
					break
				}
				offset = start + w
			}
		} else {
			if start >= len(text) {
				break
			}
			_, w := utf8.DecodeRuneInString(text[start:])
			offset = start + w
		}
	}
	return matches
}

func hasWordBoundaries(text string, start, end int) bool {
	if start > 0 {
		prev, _ := utf8.DecodeLastRuneInString(text[:start])
		if isWordRune(prev) {
			return false
		}
	}
	if end < len(text) {
		next, _ := utf8.DecodeRuneInString(text[end:])
		if isWordRune(next) {
			return false
		}
	}
	return true
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
}

func notPrecededByUnixPathChar(text string, start, _ int) bool {
	if start == 0 {
		return true
	}
	b := text[start-1]
	return !isASCIIAlphaNum(b) && b != '_' && b != '.' && b != '-'
}

func notPrecededByTildePathChar(text string, start, _ int) bool {
	if start == 0 {
		return true
	}
	b := text[start-1]
	return !isASCIIAlphaNum(b) && b != '_' && b != '.' && b != '-' && b != '~'
}

func notPrecededByAlphaNum(text string, start, _ int) bool {
	if start == 0 {
		return true
	}
	return !isASCIIAlphaNum(text[start-1])
}

func notPrecededByEmailLocalChar(text string, start, _ int) bool {
	if start == 0 {
		return true
	}
	b := text[start-1]
	return !isASCIIAlphaNum(b) && b != '_' && b != '%' && b != '+' && b != '-'
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= 'A' && b <= 'Z') ||
		(b >= 'a' && b <= 'z') ||
		(b >= '0' && b <= '9')
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\r':
			lines = append(lines, s[start:i])
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			start = i + 1
		case '\n':
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
