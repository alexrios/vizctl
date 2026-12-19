// Package speclint checks Vega-Lite specifications against the chart canon (L1..L12).
package speclint

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode"
)

var forbiddenSchemes = map[string]bool{
	"rainbow":    true,
	"sinebow":    true,
	"turbo":      true,
	"spectral":   true,
	"category10": true,
	"category20": true,
	"tableau10":  true,
	"tableau20":  true,
	"accent":     true,
	"dark2":      true,
	"paired":     true,
	"pastel1":    true,
	"pastel2":    true,
	"set1":       true,
	"set2":       true,
	"set3":       true,
}

var unitTokens = map[string]bool{
	"ms":    true,
	"s":     true,
	"min":   true,
	"h":     true,
	"dia":   true,
	"dias":  true,
	"meses": true,
	"un":    true,
}

const usageText = `Uso:
  vizctl lint-chart <spec.vl.json> [--format text|json]

Exit 0 sem falha (avisos são permitidos), 1 com falha, 2 em erro de leitura/uso.
`

type jsonReport struct {
	OK       bool     `json:"ok"`
	Path     string   `json:"path"`
	Failures []string `json:"failures"`
	Warnings []string `json:"warnings"`
}

// Run executes the lint-chart CLI command and returns its process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	specPath, format, help, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if help {
		fmt.Fprint(stdout, usageText)
		return 0
	}

	raw, err := os.ReadFile(specPath)
	if err != nil {
		fmt.Fprintf(stderr, "erro lendo spec: %v\n", err)
		return 2
	}

	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		fmt.Fprintf(stderr, "erro lendo spec: %v\n", err)
		return 2
	}
	spec, ok := root.(map[string]any)
	if !ok {
		fmt.Fprintln(stderr, "erro lendo spec: raiz JSON precisa ser um objeto")
		return 2
	}

	falhas, avisos := lintSpec(spec)
	if format == "json" {
		if falhas == nil {
			falhas = []string{}
		}
		if avisos == nil {
			avisos = []string{}
		}
		out, err := json.Marshal(jsonReport{
			OK:       len(falhas) == 0,
			Path:     specPath,
			Failures: falhas,
			Warnings: avisos,
		}, jsontext.WithIndent("  "))
		if err != nil {
			fmt.Fprintf(stderr, "lint-chart: marshal JSON: %v\n", err)
			return 2
		}
		fmt.Fprintln(stdout, string(out))
		if len(falhas) == 0 {
			return 0
		}
		return 1
	}

	for _, a := range avisos {
		fmt.Fprintf(stdout, "  [AVISO] %s\n", a)
	}
	for _, f := range falhas {
		fmt.Fprintf(stdout, "  [FALHA] %s\n", f)
	}
	if len(falhas) == 0 {
		fmt.Fprintln(stdout, "OK")
		return 0
	}
	fmt.Fprintf(stdout, "FALHA: %d regra(s) violada(s)\n", len(falhas))
	return 1
}

func parseArgs(args []string) (specPath, format string, help bool, err error) {
	format = "text"
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if arg == "-h" || arg == "--help" {
			return "", "", true, nil
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			name, val, hasEq := strings.Cut(arg, "=")
			if name == "--format" {
				if !hasEq {
					if i+1 >= len(args) {
						return "", "", false, errors.New("flag --format requer um valor")
					}
					i++
					val = args[i]
				}
				if val != "text" && val != "json" {
					return "", "", false, fmt.Errorf("--format inválido %q: esperado text ou json", val)
				}
				format = val
				continue
			}
			return "", "", false, fmt.Errorf("flag desconhecida: %s", arg)
		}
		positional = append(positional, arg)
	}
	if len(positional) != 1 {
		return "", "", false, errors.New("uso: vizctl lint-chart <spec.vl.json> [--format text|json]")
	}
	return positional[0], format, false, nil
}

func collectUnits(spec map[string]any) []map[string]any {
	var out []map[string]any
	var walk func(node map[string]any)
	walk = func(node map[string]any) {
		for _, key := range []string{"layer", "concat", "hconcat", "vconcat"} {
			arr, ok := node[key].([]any)
			if !ok {
				continue
			}
			for _, item := range arr {
				if sub, ok := item.(map[string]any); ok {
					walk(sub)
				}
			}
		}
		if sub, ok := node["spec"].(map[string]any); ok {
			walk(sub)
		}
		_, hasMark := node["mark"]
		_, hasEncoding := node["encoding"]
		if hasMark || hasEncoding {
			out = append(out, node)
		}
	}
	walk(spec)
	return out
}

func markType(u map[string]any) string {
	switch m := u["mark"].(type) {
	case string:
		return m
	case map[string]any:
		t, _ := m["type"].(string)
		return t
	default:
		return ""
	}
}

func countFieldValues(spec map[string]any, field string) (int, bool) {
	if field == "" {
		return 0, false
	}
	dataMap, ok := spec["data"].(map[string]any)
	if !ok {
		return 0, false
	}
	rows, ok := dataMap["values"].([]any)
	if !ok {
		return 0, false
	}
	seen := make(map[string]struct{})
	for _, item := range rows {
		row, ok := item.(map[string]any)
		if !ok {
			continue
		}
		val, exists := row[field]
		if !exists || val == nil {
			seen["None"] = struct{}{}
			continue
		}
		seen[fmt.Sprint(val)] = struct{}{}
	}
	return len(seen), true
}

func lintSpec(spec map[string]any) (falhas, avisos []string) {
	units := collectUnits(spec)

	rawTitle := spec["title"]
	if titleMap, ok := rawTitle.(map[string]any); ok {
		rawTitle = titleMap["text"]
	}
	titleText := stringifyTitle(rawTitle)

	fields := make(map[string]bool)
	for _, u := range units {
		enc, ok := u["encoding"].(map[string]any)
		if !ok {
			continue
		}
		for _, ch := range enc {
			chMap, ok := ch.(map[string]any)
			if !ok {
				continue
			}
			if f, ok := chMap["field"].(string); ok && f != "" {
				fields[f] = true
			}
		}
	}

	trimmedTitle := strings.TrimSpace(titleText)
	if trimmedTitle == "" || fields[trimmedTitle] || len(strings.Fields(titleText)) < 2 {
		falhas = append(falhas, "L1 título declarativo ausente ou igual ao nome do campo [Knaflic cap. 1 e 7]")
	}

	if dataMap, ok := spec["data"].(map[string]any); ok {
		if rawURL, hasURL := dataMap["url"]; hasURL {
			urlStr, _ := rawURL.(string)
			if !isRemoteURL(urlStr) {
				avisos = append(avisos, "L9 data.url relativo: confira o diretório de trabalho ao renderizar")
			}
		}
	}

	yFields := make(map[string]struct{})
	var hasTextLayer bool
	var hasNominalText bool
	textFields := make(map[string]bool)
	var hasRegression bool
	var hasScatter bool
	var hasMultiLineWithoutText bool
	var hasArcWithoutCategoryLabel bool
	var quantAxisTitlesAndFormats []string
	var textLayerFormats []string

	if hasTransformType(spec, "regression") {
		hasRegression = true
	}

	for _, u := range units {
		if hasTransformType(u, "regression") {
			hasRegression = true
		}
		enc, _ := u["encoding"].(map[string]any)
		m := markType(u)
		if m == "text" {
			hasTextLayer = true
			if tMap, ok := enc["text"].(map[string]any); ok {
				if f, ok := tMap["field"].(string); ok && f != "" {
					textFields[f] = true
				}
				if tType, _ := tMap["type"].(string); tType == "nominal" {
					hasNominalText = true
				}
				if fmtStr, ok := tMap["format"].(string); ok && fmtStr != "" {
					textLayerFormats = append(textLayerFormats, fmtStr)
				}
				if titleStr := stringifyTitle(tMap["title"]); titleStr != "" {
					textLayerFormats = append(textLayerFormats, titleStr)
				}
			}
		}
	}

	for _, u := range units {
		enc, _ := u["encoding"].(map[string]any)
		m := markType(u)

		if yMap, ok := enc["y"].(map[string]any); ok {
			yField, _ := yMap["field"].(string)
			yType, _ := yMap["type"].(string)
			if yField != "" && yType == "quantitative" {
				yFields[yField] = struct{}{}
			}
		}

		var xQuant, yQuant bool
		for _, canal := range []string{"x", "y"} {
			e, ok := enc[canal].(map[string]any)
			if !ok {
				continue
			}
			eType, _ := e["type"].(string)
			if eType == "quantitative" {
				if canal == "x" {
					xQuant = true
				} else {
					yQuant = true
				}
			}

			if (m == "bar" || m == "area") && eType == "quantitative" {
				if scaleMap, ok := e["scale"].(map[string]any); ok {
					if zeroVal, ok := scaleMap["zero"].(bool); ok && !zeroVal {
						falhas = append(falhas, fmt.Sprintf("L3 %s com scale.zero desligado em %s: comprimento precisa partir do zero [Tufte VDQI cap. 2; Wilke cap. 17]", m, canal))
					}
				}
			}

			if eType == "quantitative" {
				axisMap, _ := e["axis"].(map[string]any)
				if fmtStr, ok := axisMap["format"].(string); ok && fmtStr != "" {
					quantAxisTitlesAndFormats = append(quantAxisTitlesAndFormats, fmtStr)
				}
				var axisTitleRaw any
				if val, exists := axisMap["title"]; exists {
					axisTitleRaw = val
				} else if val, exists := e["title"]; exists {
					axisTitleRaw = val
				} else {
					axisTitleRaw = e["field"]
				}
				axisTitle := stringifyTitle(axisTitleRaw)
				if axisTitle != "" {
					quantAxisTitlesAndFormats = append(quantAxisTitlesAndFormats, axisTitle)
				}
				if _, hasFormat := axisMap["format"]; !hasFormat {
					if axisTitle != "" && !hasUnit(axisTitle) {
						avisos = append(avisos, fmt.Sprintf("L5 eixo %s quantitativo sem unidade no título ('%s') [Few cap. 12; Wilke cap. 22]", canal, axisTitle))
					}
				}
			}
		}

		if m == "point" && xQuant && yQuant {
			hasScatter = true
		}

		cor, _ := enc["color"].(map[string]any)
		if corField, ok := cor["field"].(string); ok && corField != "" {
			scaleMap, _ := cor["scale"].(map[string]any)
			rawScheme := scaleMap["scheme"]
			schemeStr := stringifyScheme(rawScheme)
			if schemeStr != "" && forbiddenSchemes[strings.ToLower(schemeStr)] {
				falhas = append(falhas, fmt.Sprintf("L4 scheme '%s' fora do tema: remova scale.scheme e deixe o config trazer a paleta [Munzner cap. 10]", schemeStr))
			}

			corTypeVal, hasCorType := cor["type"]
			corType, _ := corTypeVal.(string)
			isNominal := !hasCorType || corTypeVal == nil || corType == "nominal"
			if isNominal {
				if n, hasN := countFieldValues(spec, corField); hasN {
					if n > 6 {
						falhas = append(falhas, fmt.Sprintf("L4 cor nominal com %d valores; máximo 6 (heurística), agrupe em 'Outros' ou faça small multiples [Munzner cap. 10; Wilke cap. 19]", n))
					}
					if legendVal, hasLegend := cor["legend"]; n > 1 && hasLegend && legendVal == nil {
						avisos = append(avisos, "L7 legenda desligada com mais de uma série: garanta rótulo direto [Wilke cap. 20]")
					}
				}
				if m == "line" && !hasTextLayer && hasAtLeastTwoNominalSeries(spec, corField, cor, scaleMap) {
					hasMultiLineWithoutText = true
				}
			}

			if corType == "quantitative" && isTruthyJSON(rawScheme) {
				falhas = append(falhas, "L8 cor quantitativa com scheme explícito: o tema já fornece a rampa sequencial [Wilke cap. 4]")
			}

			if len(scaleMap) > 0 {
				if _, isList := scaleMap["range"].([]any); isList {
					avisos = append(avisos, "L4 cor com range inline: prefira o config; aceitável só para estado ou ênfase")
				}
			}
		}

		if m == "arc" {
			arcField, _ := cor["field"].(string)
			if arcField == "" {
				if thetaMap, ok := enc["theta"].(map[string]any); ok {
					arcField, _ = thetaMap["field"].(string)
				}
			}
			if n, hasN := countFieldValues(spec, arcField); hasN && n > 3 {
				falhas = append(falhas, fmt.Sprintf("L6 arc (pizza) com %d categorias; máximo 3 (heurística), use barras [Few cap. 14; Wilke cap. 10]", n))
			}
			arcCatField, _ := cor["field"].(string)
			if !hasNominalText && (arcCatField == "" || !textFields[arcCatField]) {
				hasArcWithoutCategoryLabel = true
			}
		}
	}

	if titleMap, ok := spec["title"].(map[string]any); ok {
		subtitleText := stringifyTitle(titleMap["subtitle"])
		if unit := missingSubtitleCurrencyUnit(subtitleText, quantAxisTitlesAndFormats, textLayerFormats); unit != "" {
			avisos = append(avisos, fmt.Sprintf("L10 subtítulo menciona '%s', mas a unidade não aparece em nenhum eixo quantitativo ou camada text [Few cap. 12; Knaflic cap. 3]", unit))
		}
	}

	if hasScatter && titleAssertsTrend(titleText) && !hasRegression && !hasTextLayer {
		avisos = append(avisos, "L11 scatter com título de tendência/correlação sem linha de regressão ou rótulos de outliers (camada text) [Munzner cap. 7; Wilke cap. 12]")
	}

	if hasMultiLineWithoutText {
		avisos = append(avisos, "L12 gráfico de linhas multi-série sem camada text para rótulos diretos: não dependa só de cor + legenda externa [Knaflic cap. 4; Wilke cap. 20]")
	}
	if hasArcWithoutCategoryLabel {
		avisos = append(avisos, "L12 gráfico arc sem camada text com rótulo de categoria: adicione rótulo direto para não depender só de cor + legenda externa [Knaflic cap. 4; Wilke cap. 20]")
	}

	if len(yFields) > 1 {
		resolveMap, _ := spec["resolve"].(map[string]any)
		scaleMap, _ := resolveMap["scale"].(map[string]any)
		if yResolve, _ := scaleMap["y"].(string); yResolve == "independent" {
			falhas = append(falhas, "L2 eixo y duplo (resolve.scale.y independent): use dois gráficos ou indexe [Few cap. 12; Wilke cap. 21]")
		}
	}

	return falhas, avisos
}

func isRemoteURL(u string) bool {
	return strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "//")
}

func stringifyTitle(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case []any:
		parts := make([]string, 0, len(t))
		for _, item := range t {
			if item == nil {
				continue
			}
			parts = append(parts, fmt.Sprint(item))
		}
		return strings.Join(parts, " ")
	default:
		return fmt.Sprint(t)
	}
}

func stringifyScheme(v any) string {
	switch s := v.(type) {
	case nil:
		return ""
	case string:
		return s
	default:
		return fmt.Sprint(s)
	}
}

func isTruthyJSON(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case float64:
		return t != 0
	case []any:
		return len(t) > 0
	case map[string]any:
		return len(t) > 0
	default:
		return true
	}
}

// hasUnit matches Python's UNIDADE = r"(%|R\$|\bms\b|\bs\b|\bmin\b|\bh\b|\bdias?\b|\bmeses\b|\bun\b|\(|/)"
// using Unicode word boundaries so accented Portuguese words (e.g. "Mês", "País") do not falsely match "\bs\b".
func hasUnit(s string) bool {
	if strings.Contains(s, "%") || strings.Contains(s, "R$") || strings.Contains(s, "(") || strings.Contains(s, "/") {
		return true
	}
	isWordRune := func(r rune) bool {
		return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_'
	}
	for token := range strings.FieldsFuncSeq(s, func(r rune) bool { return !isWordRune(r) }) {
		if unitTokens[token] {
			return true
		}
	}
	return false
}

var subtitleCurrencyUnits = []string{"R$ mi", "R$", "US$", "BRL"}

var trendKeywords = []string{
	"cresce",
	"correlacion",
	"correlação",
	"tendência",
	"tendencia",
	"tendem",
	"sobe",
	"aumenta",
	"quanto maior",
}

func missingSubtitleCurrencyUnit(subtitle string, quantAxisTitlesAndFormats, textLayerFormats []string) string {
	lowerSub := strings.ToLower(subtitle)
	if lowerSub == "" {
		return ""
	}
	candidates := make([]string, 0, len(quantAxisTitlesAndFormats)+len(textLayerFormats))
	for _, s := range quantAxisTitlesAndFormats {
		candidates = append(candidates, strings.ToLower(s))
	}
	for _, s := range textLayerFormats {
		candidates = append(candidates, strings.ToLower(s))
	}
	for _, unit := range subtitleCurrencyUnits {
		lowerUnit := strings.ToLower(unit)
		if !strings.Contains(lowerSub, lowerUnit) {
			continue
		}
		found := false
		for _, c := range candidates {
			if strings.Contains(c, lowerUnit) {
				found = true
				break
			}
			if (unit == "R$" || unit == "US$") && strings.Contains(c, "$") {
				found = true
				break
			}
		}
		if !found {
			return unit
		}
	}
	return ""
}

func titleAssertsTrend(title string) bool {
	lower := strings.ToLower(title)
	for _, kw := range trendKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func hasTransformType(node map[string]any, kind string) bool {
	transforms, ok := node["transform"].([]any)
	if !ok {
		return false
	}
	for _, item := range transforms {
		tMap, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if _, exists := tMap[kind]; exists {
			return true
		}
	}
	return false
}

func hasAtLeastTwoNominalSeries(spec map[string]any, corField string, cor, scaleMap map[string]any) bool {
	if n, hasN := countFieldValues(spec, corField); hasN {
		return n >= 2
	}
	if dom, ok := scaleMap["domain"].([]any); ok && len(dom) >= 2 {
		return true
	}
	if sortList, ok := cor["sort"].([]any); ok && len(sortList) >= 2 {
		return true
	}
	return false
}
