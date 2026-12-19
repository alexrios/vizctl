package tablelint

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const usageText = `Usage: vizctl lint-table <file.md|file.html> [--max-cols 7] [--locale pt|en] [--format text|json]

Lint Markdown and HTML tables against the viz-table canon (T1..T14).

Options:
  --max-cols N        Maximum allowed column count (default: 7)
  --locale pt|en      Decimal/thousands separator locale (default: pt)
  --format text|json  Output format (default: text)
  -h, --help          Show this help message
`

var (
	errHelp = errors.New("help requested")

	// Optional suffix unit is allowed because T2 pushes units to the header; accepts R$, sign, and thousands separators.
	numRe              = regexp.MustCompile(`^(R\$ ?)?[+-]?\d{1,3}([.,]\d{3})*([.,]\d+)?( ?(%|ms|s|min|h|d|dias|k|M|MB|GB|x))?$`)
	lastSepRe          = regexp.MustCompile(`([.,])(\d+)$`)
	wrongPtRe          = regexp.MustCompile(`\.(\d{1,2}|\d{4,})$`)
	wrongEnRe          = regexp.MustCompile(`,(\d{1,2}|\d{4,})$`)
	alignRightRe       = regexp.MustCompile(`^-+:$`)
	percentileHeaderRe = regexp.MustCompile(`(?i)\b(p50|p90|p95|p99|percentil|percentile)\b`)

	nonAdditiveTokens = map[string]bool{
		"ms":         true,
		"s":          true,
		"min":        true,
		"h":          true,
		"p50":        true,
		"p90":        true,
		"p95":        true,
		"p99":        true,
		"percentil":  true,
		"percentile": true,
		"delta":      true,
		"variação":   true,
		"variacao":   true,
		"ratio":      true,
		"média":      true,
		"media":      true,
		"avg":        true,
		"mean":       true,
		"taxa":       true,
		"rate":       true,
		"budget":     true,
		"mttr":       true,
		"cobertura":  true,
		"coverage":   true,
	}

	unitSuffixes = []string{
		"dias",
		"min",
		"qtd",
		"ms",
		"un",
		"nº",
		"n°",
		"s",
		"h",
		"d",
		"x",
	}
)

type options struct {
	filePath string
	maxCols  int
	locale   string
	format   string
}

type jsonCheck struct {
	Rule   string `json:"rule"`
	OK     bool   `json:"ok"`
	Reason string `json:"reason,omitempty"`
	Source string `json:"source,omitempty"`
}

type jsonReport struct {
	OK       bool        `json:"ok"`
	Path     string      `json:"path"`
	Failures int         `json:"failures"`
	Checks   []jsonCheck `json:"checks"`
}

type reporter struct {
	stdout   io.Writer
	jsonMode bool
	checks   []jsonCheck
	failures int
}

func (r *reporter) ok(rule string) {
	if r.jsonMode {
		r.checks = append(r.checks, jsonCheck{Rule: rule, OK: true})
		return
	}
	_, _ = fmt.Fprintf(r.stdout, "OK %s\n", rule)
}

func (r *reporter) fail(rule, reason, source string) {
	r.failures++
	if r.jsonMode {
		r.checks = append(r.checks, jsonCheck{Rule: rule, OK: false, Reason: reason, Source: source})
		return
	}
	_, _ = fmt.Fprintf(r.stdout, "FALHA %s: %s [%s]\n", rule, reason, source)
}

func (r *reporter) check(rule string, failed bool, reason, source string) {
	if !failed {
		r.ok(rule)
		return
	}
	r.fail(rule, reason, source)
}

// Run executes the lint-table subcommand and returns its process exit code (0, 1, or 2).
func Run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		if errors.Is(err, errHelp) {
			_, _ = io.WriteString(stdout, usageText)
			return 0
		}
		_, _ = fmt.Fprintf(stderr, "lint-table: %v\n", err)
		return 2
	}

	raw, err := os.ReadFile(opts.filePath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "lint-table: %v\n", err)
		return 2
	}

	text := normalizeNewlines(string(raw))
	rep := &reporter{stdout: stdout, jsonMode: opts.format == "json", checks: []jsonCheck{}}

	if strings.Contains(strings.ToLower(text), "<table") {
		if err := lintHTML(text, opts, rep); err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return 2
		}
	} else {
		if err := lintMarkdown(text, opts, rep); err != nil {
			_, _ = fmt.Fprintln(stderr, err.Error())
			return 2
		}
	}

	if rep.jsonMode {
		out, err := json.Marshal(jsonReport{
			OK:       rep.failures == 0,
			Path:     opts.filePath,
			Failures: rep.failures,
			Checks:   rep.checks,
		}, jsontext.WithIndent("  "))
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "lint-table: marshal JSON: %v\n", err)
			return 2
		}
		_, _ = fmt.Fprintln(stdout, string(out))
	}

	if rep.failures > 0 {
		return 1
	}
	return 0
}

func parseArgs(args []string) (options, error) {
	opts := options{
		maxCols: 7,
		locale:  "pt",
		format:  "text",
	}

	endOfFlags := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !endOfFlags && arg == "--" {
			endOfFlags = true
			continue
		}
		if !endOfFlags && (arg == "-h" || arg == "--help") {
			return options{}, errHelp
		}
		if !endOfFlags && (arg == "--max-cols" || strings.HasPrefix(arg, "--max-cols=")) {
			val, nextIdx, err := flagValue(args, i, "--max-cols")
			if err != nil {
				return options{}, err
			}
			i = nextIdx
			n, err := strconv.Atoi(val)
			if err != nil || n <= 0 {
				return options{}, fmt.Errorf("invalid --max-cols value %q: must be a positive integer", val)
			}
			opts.maxCols = n
			continue
		}
		if !endOfFlags && (arg == "--locale" || strings.HasPrefix(arg, "--locale=")) {
			val, nextIdx, err := flagValue(args, i, "--locale")
			if err != nil {
				return options{}, err
			}
			i = nextIdx
			if val != "pt" && val != "en" {
				return options{}, fmt.Errorf("invalid --locale value %q: expected pt or en", val)
			}
			opts.locale = val
			continue
		}
		if !endOfFlags && (arg == "--format" || strings.HasPrefix(arg, "--format=")) {
			val, nextIdx, err := flagValue(args, i, "--format")
			if err != nil {
				return options{}, err
			}
			i = nextIdx
			if val != "text" && val != "json" {
				return options{}, fmt.Errorf("invalid --format value %q: expected text or json", val)
			}
			opts.format = val
			continue
		}
		if !endOfFlags && strings.HasPrefix(arg, "-") && arg != "-" {
			return options{}, fmt.Errorf("unknown flag %q", arg)
		}
		if opts.filePath != "" {
			return options{}, fmt.Errorf("unexpected extra argument %q", arg)
		}
		opts.filePath = arg
	}

	if opts.filePath == "" {
		return options{}, errors.New("missing table file path (usage: vizctl lint-table <file.md|file.html> [--max-cols 7] [--locale pt|en] [--format text|json])")
	}
	return opts, nil
}

func flagValue(args []string, idx int, name string) (string, int, error) {
	if val, ok := strings.CutPrefix(args[idx], name+"="); ok {
		if val == "" {
			return "", idx, fmt.Errorf("flag %s requires a value", name)
		}
		return val, idx, nil
	}
	if idx+1 >= len(args) {
		return "", idx, fmt.Errorf("flag %s requires a value", name)
	}
	return args[idx+1], idx + 1, nil
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

func cleanCell(c string) string {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(c), "*"))
}

func isExplicitEmpty(cleaned string) bool {
	return strings.EqualFold(cleaned, "n/d") || strings.EqualFold(cleaned, "n/a")
}

func isNumericCell(c string) bool {
	return numRe.MatchString(cleanCell(c))
}

func digitsAndSep(c string) string {
	cleaned := cleanCell(c)
	var b strings.Builder
	b.Grow(len(cleaned))
	for i := range len(cleaned) {
		ch := cleaned[i]
		if (ch >= '0' && ch <= '9') || ch == '.' || ch == ',' {
			b.WriteByte(ch)
		}
	}
	return b.String()
}

func isNumericCol(rows [][]string, col int) bool {
	total := 0
	numeric := 0
	for _, row := range rows {
		if col >= len(row) {
			continue
		}
		cleaned := cleanCell(row[col])
		if cleaned == "" || isExplicitEmpty(cleaned) {
			continue
		}
		total++
		if numRe.MatchString(cleaned) {
			numeric++
		}
	}
	return total > 0 && numeric*5 >= total*4
}

func numericColumns(header []string, rows [][]string) []int {
	var cols []int
	for j := range len(header) {
		if isNumericCol(rows, j) {
			cols = append(cols, j)
		}
	}
	return cols
}

func decimalPlaces(c, locale string) int {
	m := lastSepRe.FindStringSubmatch(digitsAndSep(c))
	if m == nil {
		return 0
	}
	sep, digits := m[1], m[2]
	thousandsSep := "."
	if locale != "pt" {
		thousandsSep = ","
	}
	// Period (pt) or comma (en) followed by exactly 3 digits is a thousands separator, not decimal.
	if len(digits) == 3 && sep == thousandsSep {
		return 0
	}
	return len(digits)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_'
}

func hasUnit(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if strings.ContainsAny(s, "(%/") {
		return true
	}
	if strings.Contains(strings.ToLower(s), "r$") {
		return true
	}
	trimmed := strings.TrimSuffix(s, ".")
	for _, suf := range unitSuffixes {
		if len(trimmed) < len(suf) {
			continue
		}
		idx := len(trimmed) - len(suf)
		if !strings.EqualFold(trimmed[idx:], suf) {
			continue
		}
		if idx == 0 {
			return true
		}
		prev, _ := utf8.DecodeLastRuneInString(trimmed[:idx])
		if !isWordRune(prev) {
			return true
		}
	}
	return false
}

func isTotalCell(c string) bool {
	cleaned := cleanCell(c)
	if len(cleaned) < 5 || !strings.EqualFold(cleaned[:5], "total") {
		return false
	}
	if len(cleaned) == 5 {
		return true
	}
	next, _ := utf8.DecodeRuneInString(cleaned[5:])
	return !isWordRune(next)
}

func hasTypographyDash(s string) bool {
	return strings.ContainsRune(s, '\u2013') || strings.ContainsRune(s, '\u2014')
}

func isPercentileHeader(header string) bool {
	return percentileHeaderRe.MatchString(header)
}

func headerWords(header string) []string {
	lower := strings.ToLower(header)
	return strings.FieldsFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
}

func isAdditiveHeader(header string) bool {
	if isPercentileHeader(header) || strings.Contains(header, "%") {
		return false
	}
	for _, w := range headerWords(header) {
		if nonAdditiveTokens[w] {
			return false
		}
	}
	return true
}

func parseNumericValue(c, locale string) (float64, bool) {
	cleaned := cleanCell(c)
	if !numRe.MatchString(cleaned) {
		return 0, false
	}
	neg := false
	s := strings.TrimSpace(strings.TrimPrefix(cleaned, "R$"))
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := range len(s) {
		ch := s[i]
		if (ch >= '0' && ch <= '9') || ch == '.' || ch == ',' {
			b.WriteByte(ch)
		}
	}
	numStr := b.String()
	if numStr == "" {
		return 0, false
	}
	if locale == "pt" {
		numStr = strings.ReplaceAll(numStr, ".", "")
		numStr = strings.ReplaceAll(numStr, ",", ".")
	} else {
		numStr = strings.ReplaceAll(numStr, ",", "")
	}
	val, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, false
	}
	if neg {
		val = -val
	}
	return val, true
}

func checkContent(
	header []string,
	rows [][]string,
	caption string,
	opts options,
	rawText string,
	totalBoldOverride bool,
	rep *reporter,
) []int {
	ncols := numericColumns(header, rows)

	// T2: numeric columns carry unit in column header or caption.
	captionHasUnit := hasUnit(caption)
	var missingUnit []string
	for _, j := range ncols {
		if !hasUnit(header[j]) && !captionHasUnit {
			missingUnit = append(missingUnit, header[j])
		}
	}
	rep.check(
		"T2",
		len(missingUnit) > 0,
		fmt.Sprintf("coluna numérica sem unidade no header nem na legenda: %s", formatStringList(missingUnit)),
		"Schwabish G7",
	)

	// T3: column count <= maxCols.
	rep.check(
		"T3",
		len(header) > opts.maxCols,
		fmt.Sprintf("%d colunas, máximo %d", len(header), opts.maxCols),
		"Few cap. 9, heurística",
	)

	// T4: uniform decimal precision per numeric column.
	var varyingPrecision []string
	for _, j := range ncols {
		seen := make(map[int]struct{})
		for _, r := range rows {
			if j < len(r) && isNumericCell(r[j]) {
				seen[decimalPlaces(r[j], opts.locale)] = struct{}{}
			}
		}
		if len(seen) > 1 {
			varyingPrecision = append(varyingPrecision, header[j])
		}
	}
	rep.check(
		"T4",
		len(varyingPrecision) > 0,
		fmt.Sprintf("precisão varia dentro da coluna: %s", formatStringList(varyingPrecision)),
		"Schwabish G5; Few cap. 9",
	)

	// T5: no empty cells.
	var emptyCells [][2]int
	for i, r := range rows {
		for j, c := range r {
			if cleanCell(c) == "" {
				emptyCells = append(emptyCells, [2]int{i + 1, j + 1})
			}
		}
	}
	rep.check(
		"T5",
		len(emptyCells) > 0,
		fmt.Sprintf("células vazias (linha, coluna): %s; use n/d", formatCoordList(emptyCells)),
		"Datawrapper",
	)

	// T6: Total row (if present) is last and bold.
	var totalRows []int
	for i, r := range rows {
		if len(r) > 0 && isTotalCell(r[0]) {
			totalRows = append(totalRows, i)
		}
	}
	if len(totalRows) > 0 && totalRows[len(totalRows)-1] != len(rows)-1 {
		rep.fail("T6", "linha Total não é a última", "Few cap. 9")
	} else {
		lastBold := true
		if len(totalRows) > 0 {
			lastRow := rows[len(rows)-1]
			lastBold = totalBoldOverride || strings.HasPrefix(strings.TrimSpace(lastRow[0]), "**")
		}
		rep.check("T6", !lastBold, "linha Total sem negrito", "Few cap. 9")
	}

	// T7: no en-dash or em-dash in table or caption.
	rep.check(
		"T7",
		hasTypographyDash(rawText),
		"em-dash ou en-dash na tabela; use vírgula, dois-pontos ou hífen",
		"convenção Alex",
	)

	// T8: wrong decimal separator for locale.
	wrongSepRe := wrongPtRe
	if opts.locale != "pt" {
		wrongSepRe = wrongEnRe
	}
	var wrongLocaleVals []string
	for _, j := range ncols {
		for _, r := range rows {
			if j < len(r) && isNumericCell(r[j]) && wrongSepRe.MatchString(digitsAndSep(r[j])) {
				wrongLocaleVals = append(wrongLocaleVals, cleanCell(r[j]))
			}
		}
	}
	rep.check(
		"T8",
		len(wrongLocaleVals) > 0,
		fmt.Sprintf("separador decimal fora do locale %s: %s", opts.locale, formatStringList(wrongLocaleVals)),
		"Datawrapper",
	)

	// T13: Total row must not aggregate percentile columns with a numeric value.
	var badPercentiles []string
	if len(totalRows) > 0 {
		totalIdx := totalRows[len(totalRows)-1]
		totalRow := rows[totalIdx]
		for j, h := range header {
			if !isPercentileHeader(h) || j >= len(totalRow) {
				continue
			}
			cleaned := cleanCell(totalRow[j])
			if isExplicitEmpty(cleaned) {
				continue
			}
			if isNumericCell(totalRow[j]) {
				badPercentiles = append(badPercentiles, h)
			}
		}
	}
	rep.check(
		"T13",
		len(badPercentiles) > 0,
		"linha Total não deve agregar percentil por soma/média; use n/a ou percentil global",
		"Few cap. 9",
	)

	// T14: additive numeric columns in a Total row must match the sum of preceding rows.
	var sumMismatches []string
	if len(totalRows) > 0 {
		totalIdx := totalRows[len(totalRows)-1]
		totalRow := rows[totalIdx]
		dataRows := rows[:totalIdx]
		for _, j := range ncols {
			if j >= len(header) || j >= len(totalRow) || !isAdditiveHeader(header[j]) {
				continue
			}
			cleanedTotal := cleanCell(totalRow[j])
			if isExplicitEmpty(cleanedTotal) {
				continue
			}
			totalVal, ok := parseNumericValue(totalRow[j], opts.locale)
			if !ok {
				continue
			}
			sum := 0.0
			numericCount := 0
			skipCol := false
			for _, r := range dataRows {
				if j >= len(r) {
					skipCol = true
					break
				}
				cleaned := cleanCell(r[j])
				if strings.EqualFold(cleaned, "n/a") {
					continue
				}
				if cleaned == "" || strings.EqualFold(cleaned, "n/d") {
					skipCol = true
					break
				}
				v, ok := parseNumericValue(r[j], opts.locale)
				if !ok {
					skipCol = true
					break
				}
				sum += v
				numericCount++
			}
			if skipCol || numericCount == 0 {
				continue
			}
			absTol := math.Max(0.05*float64(len(dataRows)), 0.15)
			relTol := 0.005 * math.Max(math.Abs(sum), math.Abs(totalVal))
			tol := math.Max(absTol, relTol)
			if math.Abs(totalVal-sum) > tol {
				sumMismatches = append(sumMismatches, fmt.Sprintf("%s (soma %.2f, Total %.2f)", header[j], sum, totalVal))
			}
		}
	}
	rep.check(
		"T14",
		len(sumMismatches) > 0,
		fmt.Sprintf("soma da linha Total diverge da coluna %s", strings.Join(sumMismatches, ", ")),
		"Few cap. 9",
	)

	return ncols
}

func formatStringList(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteByte('\'')
		b.WriteString(strings.ReplaceAll(item, "'", `\'`))
		b.WriteByte('\'')
	}
	b.WriteByte(']')
	return b.String()
}

func formatCoordList(coords [][2]int) string {
	if len(coords) == 0 {
		return "[]"
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, c := range coords {
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "(%d, %d)", c[0], c[1])
	}
	b.WriteByte(']')
	return b.String()
}
