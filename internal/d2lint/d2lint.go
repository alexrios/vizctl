// Package d2lint checks D2 architecture diagram sources against C4 and readability heuristics.
package d2lint

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alexrios/vizctl/internal/cli"
)

var reservedKeys = map[string]bool{
	"shape":            true,
	"style":            true,
	"label":            true,
	"icon":             true,
	"near":             true,
	"tooltip":          true,
	"link":             true,
	"class":            true,
	"constraint":       true,
	"direction":        true,
	"width":            true,
	"height":           true,
	"top":              true,
	"left":             true,
	"grid-rows":        true,
	"grid-columns":     true,
	"grid-gap":         true,
	"vertical-gap":     true,
	"horizontal-gap":   true,
	"source-arrowhead": true,
	"target-arrowhead": true,
	"layers":           true,
	"scenarios":        true,
	"steps":            true,
	"title":            true,
	"legend":           true,
	"vars":             true,
	"classes":          true,
}

var skipBlocks = map[string]bool{
	"classes":   true,
	"vars":      true,
	"legend":    true,
	"title":     true,
	"style":     true,
	"d2-config": true,
}

var (
	contextClasses   = map[string]bool{"person": true, "system": true, "system-external": true}
	containerClasses = map[string]bool{"container": true}
	componentClasses = map[string]bool{"component": true}
)

var (
	quoteMaskRe   = regexp.MustCompile(`"[^"]*"`)
	edgeRe        = regexp.MustCompile(`\s(?:<->|->|<-|--)\s`)
	edgeLabelRe   = regexp.MustCompile(`(?:<->|->|<-|--)\s*[^:]+(?::\s*(.*))?$`)
	nodeDeclRe    = regexp.MustCompile(`^("[^"]*"|[^:]+?)\s*(?::\s*(.*))?$`)
	inlineClassRe = regexp.MustCompile(`\bclass\s*:\s*([^;}]+)`)
)

type d2Node struct {
	line       int
	key        string
	label      string
	cls        string
	inBoundary bool
}

type d2Edge struct {
	line  int
	text  string
	label string
}

type stackFrame struct {
	key  string
	node *d2Node
	edge *d2Edge
}

type jsonFileReport struct {
	Path     string   `json:"path"`
	OK       bool     `json:"ok"`
	Failures []string `json:"failures"`
	Warnings []string `json:"warnings"`
}

type jsonReport struct {
	OK    bool             `json:"ok"`
	Files []jsonFileReport `json:"files"`
}

// Run executes the lint-d2 CLI subcommand and returns its process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	const usage = "Uso: vizctl lint-d2 <arquivo.d2> [...] [--format text|json]"
	format := "text"
	var paths []string
	sc := cli.NewScanner(args)
	for sc.Next() {
		if !sc.IsFlag() {
			paths = append(paths, sc.Raw())
			continue
		}
		switch sc.Name() {
		case "-h", "--help":
			fmt.Fprintln(stdout, usage)
			return 0
		case "--format":
			val, err := sc.Value()
			if err != nil {
				fmt.Fprintf(stderr, "lint-d2: %v\n", err)
				return 2
			}
			if val != "text" && val != "json" {
				fmt.Fprintf(stderr, "lint-d2: --format inválido %q: esperado text ou json\n", val)
				return 2
			}
			format = val
		default:
			fmt.Fprintf(stderr, "lint-d2: flag desconhecida: %s\n", sc.Raw())
			return 2
		}
	}
	if len(paths) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}

	totalFails := 0
	files := make([]jsonFileReport, 0, len(paths))
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(stderr, "lint-d2: cannot read '%s': %v\n", path, err)
			return 2
		}
		fails, warns := LintContent(string(raw))
		if fails == nil {
			fails = []string{}
		}
		if warns == nil {
			warns = []string{}
		}
		totalFails += len(fails)
		if format == "json" {
			files = append(files, jsonFileReport{
				Path:     path,
				OK:       len(fails) == 0,
				Failures: fails,
				Warnings: warns,
			})
			continue
		}
		for _, f := range fails {
			fmt.Fprintf(stdout, "FALHA %s: %s\n", path, f)
		}
		for _, w := range warns {
			fmt.Fprintf(stdout, "AVISO %s: %s\n", path, w)
		}
		status := "OK"
		if len(fails) > 0 {
			status = "FALHA"
		}
		fmt.Fprintf(stdout, "%s %s: %d falhas, %d avisos\n", status, path, len(fails), len(warns))
	}
	if format == "json" {
		out, err := json.Marshal(jsonReport{
			OK:    totalFails == 0,
			Files: files,
		}, jsontext.WithIndent("  "))
		if err != nil {
			fmt.Fprintf(stderr, "lint-d2: marshal JSON: %v\n", err)
			return 2
		}
		fmt.Fprintln(stdout, string(out))
	}
	if totalFails > 0 {
		return 1
	}
	return 0
}

// LintContent analyzes D2 source text and returns failure and warning messages.
func LintContent(content string) (fails, warns []string) {
	lines := splitLines(content)
	nodes, edges, seen := parseLines(lines)

	if !seen["title"] {
		fails = append(fails, "D1 sem `title:` [Brown C4; Read cap. 3: todo diagrama tem título]")
	}
	if !seen["direction"] {
		fails = append(fails, "D2 sem `direction:` [Brown C4: fluxo de leitura explícito]")
	}
	for _, e := range edges {
		if e.label == "" {
			fails = append(fails, fmt.Sprintf("D4 linha %d: aresta sem rótulo `%s` [Brown C4: verbo + protocolo]", e.line, e.text))
		}
	}
	if len(nodes) > 20 {
		warns = append(warns, fmt.Sprintf("D5 %d nós; considerar dividir a vista [20 é heurística]", len(nodes)))
	}

	classes := make(map[string]bool)
	for _, n := range nodes {
		if n.cls != "" && n.cls != "boundary" {
			classes[n.cls] = true
		}
	}
	if len(classes) > 1 && !seen["legend"] {
		fails = append(fails, fmt.Sprintf("D6 %d classes visíveis e sem `legend:` [Brown C4: legenda obrigatória]", len(classes)))
	}
	if hasIntersection(classes, componentClasses) && hasIntersection(classes, containerClasses) {
		fails = append(fails, "D7 mistura `component` com `container` [Brown C4: um nível por diagrama]")
	}
	if hasIntersection(classes, componentClasses) && hasIntersection(classes, contextClasses) {
		hasLooseComponent := slices.ContainsFunc(nodes, func(n *d2Node) bool {
			return componentClasses[n.cls] && !n.inBoundary
		})
		if hasLooseComponent {
			ctx := intersectSorted(classes, contextClasses)
			fails = append(fails, fmt.Sprintf("D7 `component` fora de boundary junto de %s [Brown C4]", formatSingleQuotedSlice(ctx)))
		}
	}
	for _, n := range nodes {
		if (n.cls == "container" || n.cls == "database") && !strings.Contains(n.label, "[") {
			warns = append(warns, fmt.Sprintf("D9 linha %d: `%s` sem tecnologia entre colchetes [Brown C4]", n.line, n.key))
		}
	}
	return fails, warns
}

func parseLines(lines []string) ([]*d2Node, []*d2Edge, map[string]bool) {
	var (
		stack []stackFrame
		nodes []*d2Node
		edges []*d2Edge
		seen  = make(map[string]bool)
	)

	for idx, raw := range lines {
		ln := idx + 1
		line := strings.TrimSpace(stripComment(raw))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "...@") {
			continue
		}
		if strings.HasPrefix(line, "}") {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}

		inline := ""
		// Split at the last '{' when closing '}' is on the same line because quoted
		// labels can contain route placeholders like "/items/{id}".
		if strings.HasSuffix(line, "}") && strings.Contains(line, "{") {
			if before, after, ok := strings.CutLast(line[:len(line)-1], "{"); ok {
				line = strings.TrimSpace(before)
				inline = after
			}
		}

		opens := strings.HasSuffix(line, "{")
		body := line
		if opens {
			body = strings.TrimSpace(line[:len(line)-1])
		}

		skipping := slices.ContainsFunc(stack, func(f stackFrame) bool {
			return skipBlocks[f.key]
		})

		quoted := quoteMaskRe.ReplaceAllStringFunc(body, func(m string) string {
			inner := strings.TrimSpace(m[1 : len(m)-1])
			if inner == "" {
				return `""`
			}
			return `"Q"`
		})
		if edgeRe.MatchString(quoted) && !strings.HasPrefix(body, "(") {
			label := ""
			if m := edgeLabelRe.FindStringSubmatch(quoted); m != nil {
				label = strings.Trim(strings.TrimSpace(m[1]), `"`)
			}
			edge := &d2Edge{
				line:  ln,
				text:  body,
				label: label,
			}
			if !skipping {
				edges = append(edges, edge)
			}
			if opens {
				stack = append(stack, stackFrame{key: "<edge>", edge: edge})
			}
			continue
		}

		key, rest := body, ""
		if m := nodeDeclRe.FindStringSubmatch(body); m != nil {
			key = strings.TrimSpace(m[1])
			rest = strings.TrimSpace(m[2])
		}

		frame := stackFrame{key: key}
		var top *stackFrame
		if len(stack) > 0 {
			top = &stack[len(stack)-1]
		}

		if isReservedOrProperty(key) {
			if !skipping && len(stack) == 0 {
				seen[key] = true
			}
			if top != nil && top.node != nil {
				switch key {
				case "class":
					trimmed := strings.Trim(rest, "[]")
					first, _, _ := strings.Cut(trimmed, ";")
					top.node.cls = strings.TrimSpace(first)
				case "label":
					top.node.label = rest
				}
			}
		} else if !skipping {
			inBoundary := slices.ContainsFunc(stack, func(f stackFrame) bool {
				return f.node != nil && f.node.cls == "boundary"
			})
			node := &d2Node{
				line:       ln,
				key:        key,
				label:      rest,
				cls:        extractInlineClass(inline),
				inBoundary: inBoundary,
			}
			nodes = append(nodes, node)
			frame.node = node
		}

		if opens {
			stack = append(stack, frame)
		}
	}

	return nodes, edges, seen
}

func isReservedOrProperty(key string) bool {
	return reservedKeys[key] ||
		strings.HasPrefix(key, "style") ||
		strings.HasPrefix(key, "label.") ||
		strings.HasPrefix(key, "(")
}

func extractInlineClass(inline string) string {
	if inline == "" {
		return ""
	}
	m := inlineClassRe.FindStringSubmatch(inline)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// stripComment strips trailing D2 '#' comments at start-of-line or after whitespace
// when outside double quotes and not followed by a 6-digit hex color with a word boundary.
func stripComment(raw string) string {
	inQuotes := false
	escaped := false

	for i := 0; i < len(raw); {
		r, w := utf8.DecodeRuneInString(raw[i:])
		if inQuotes {
			if escaped {
				escaped = false
			} else if r == '\\' {
				escaped = true
			} else if r == '"' {
				inQuotes = false
			}
			i += w
			continue
		}

		if r == '"' {
			inQuotes = true
			i += w
			continue
		}

		if r == '#' && isStartOrAfterSpace(raw, i) && !isSixHexColor(raw[i+1:]) {
			return raw[:i]
		}
		i += w
	}
	return raw
}

func isStartOrAfterSpace(s string, idx int) bool {
	if idx == 0 {
		return true
	}
	prev, _ := utf8.DecodeLastRuneInString(s[:idx])
	return unicode.IsSpace(prev)
}

func isSixHexColor(afterHash string) bool {
	if len(afterHash) < 6 {
		return false
	}
	for i := range 6 {
		if !isHexByte(afterHash[i]) {
			return false
		}
	}
	if len(afterHash) == 6 {
		return true
	}
	next, _ := utf8.DecodeRuneInString(afterHash[6:])
	return !isWordRune(next)
}

func isHexByte(b byte) bool {
	return (b >= '0' && b <= '9') ||
		(b >= 'a' && b <= 'f') ||
		(b >= 'A' && b <= 'F')
}

func isWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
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

func hasIntersection(a, b map[string]bool) bool {
	for k := range a {
		if b[k] {
			return true
		}
	}
	return false
}

func intersectSorted(a, b map[string]bool) []string {
	both := make(map[string]bool)
	for k := range a {
		if b[k] {
			both[k] = true
		}
	}
	return slices.Sorted(maps.Keys(both))
}

func formatSingleQuotedSlice(items []string) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteByte('\'')
		b.WriteString(item)
		b.WriteByte('\'')
	}
	b.WriteByte(']')
	return b.String()
}
