package tablelint

import (
	"errors"
	"fmt"
	"html"
	"slices"
	"strings"
)

type htmlCellMeta struct {
	tag        string
	attrs      map[string]string
	hasBoldTag bool
}

type parsedHTML struct {
	rows       [][]string
	attrs      [][]htmlCellMeta
	rowInTfoot []bool
	cssChunks  []string
	tags       map[string]bool
	captions   []string
	attrBorder bool
}

func lintHTML(text string, opts options, rep *reporter) error {
	parsed := scanHTML(text)
	if len(parsed.rows) == 0 {
		return errors.New("nenhuma <table> encontrada")
	}

	header := parsed.rows[0]
	rows := parsed.rows[1:]
	rowMeta := parsed.attrs[1:]
	rowsInTfoot := parsed.rowInTfoot[1:]

	hasTotal := false
	for _, r := range rows {
		if len(r) > 0 && isTotalCell(r[0]) {
			hasTotal = true
			break
		}
	}

	totalBoldOverride := false
	if hasTotal && len(rows) > 0 {
		lastIdx := len(rows) - 1
		if rowsInTfoot[lastIdx] {
			totalBoldOverride = true
		} else if lastMeta := rowMeta[lastIdx]; len(lastMeta) > 0 {
			first := lastMeta[0]
			if first.tag == "th" || first.hasBoldTag {
				totalBoldOverride = true
			}
		}
	}

	caption := strings.TrimSpace(strings.Join(parsed.captions, " "))
	unescapedText := html.UnescapeString(text)
	ncols := checkContent(header, rows, caption, opts, unescapedText, totalBoldOverride, rep)

	css := strings.Join(parsed.cssChunks, "\n")
	cleanCSS := stripCSSComments(css)

	// T9: no vertical borders or border attribute.
	verticalBorder := parsed.attrBorder || hasVerticalBorderCSS(cleanCSS)
	rep.check(
		"T9",
		verticalBorder,
		"borda vertical ou atributo border; só regras horizontais",
		"Schwabish G2; Tufte Envisioning cap. 3",
	)

	// T10: tabular-nums in CSS.
	rep.check(
		"T10",
		!strings.Contains(strings.ToLower(cleanCSS), "tabular-nums"),
		"falta font-variant-numeric: tabular-nums",
		"Butterick",
	)

	// T11: numeric <td> cells have class token "num" or inline text-align:right.
	var unalignedCells [][2]int
	for i := range len(rows) {
		metaRow := rowMeta[i]
		for _, j := range ncols {
			if j >= len(metaRow) {
				continue
			}
			cell := metaRow[j]
			hasNumClass := slices.Contains(strings.Fields(cell.attrs["class"]), "num")
			inlineStyle := removeAllWhitespace(strings.ToLower(cell.attrs["style"]))
			hasRightAlignStyle := strings.Contains(inlineStyle, "text-align:right")
			if !hasNumClass && !hasRightAlignStyle {
				unalignedCells = append(unalignedCells, [2]int{i + 1, j + 1})
			}
		}
	}
	rep.check(
		"T11",
		len(unalignedCells) > 0,
		fmt.Sprintf(`<td> numérico sem class="num" (linha, coluna): %s`, formatCoordList(unalignedCells)),
		"Schwabish G3",
	)

	// T12: thead required; tfoot required when Total row exists.
	var missingTags []string
	if !parsed.tags["thead"] {
		missingTags = append(missingTags, "thead")
	}
	if hasTotal && !parsed.tags["tfoot"] {
		missingTags = append(missingTags, "tfoot")
	}
	rep.check(
		"T12",
		len(missingTags) > 0,
		fmt.Sprintf("falta %s", formatStringList(missingTags)),
		"Schwabish G1",
	)

	return nil
}

func scanHTML(src string) parsedHTML {
	out := parsedHTML{
		tags: make(map[string]bool),
	}

	inCell := false
	var cellBuf strings.Builder
	inCaption := false
	var captionBuf strings.Builder
	inTfoot := false

	flushCell := func() {
		if !inCell {
			return
		}
		last := len(out.rows) - 1
		out.rows[last] = append(out.rows[last], cellBuf.String())
		cellBuf.Reset()
		inCell = false
	}

	appendText := func(raw string) {
		if raw == "" {
			return
		}
		unescaped := html.UnescapeString(raw)
		if inCaption {
			captionBuf.WriteString(unescaped)
		}
		if inCell {
			cellBuf.WriteString(unescaped)
		}
	}

	i := 0
	n := len(src)
	for i < n {
		lt := strings.IndexByte(src[i:], '<')
		if lt == -1 {
			appendText(src[i:])
			break
		}
		if lt > 0 {
			appendText(src[i : i+lt])
			i += lt
		}

		// HTML comment <!-- ... -->
		if strings.HasPrefix(src[i:], "<!--") {
			if end := strings.Index(src[i+4:], "-->"); end != -1 {
				i += 4 + end + 3
			} else {
				break
			}
			continue
		}

		// Declaration / processing instruction <!DOCTYPE ...> or <?...?>
		if i+1 < n && (src[i+1] == '!' || src[i+1] == '?') {
			if gt := strings.IndexByte(src[i+2:], '>'); gt != -1 {
				i += 2 + gt + 1
			} else {
				break
			}
			continue
		}

		// End tag </tag...>
		if i+1 < n && src[i+1] == '/' {
			gt := strings.IndexByte(src[i+2:], '>')
			if gt == -1 {
				break
			}
			tagName := strings.ToLower(strings.TrimSpace(src[i+2 : i+2+gt]))
			if idx := strings.IndexAny(tagName, " \t\n\r/"); idx != -1 {
				tagName = tagName[:idx]
			}
			switch tagName {
			case "td", "th", "tr":
				flushCell()
			case "tfoot":
				flushCell()
				inTfoot = false
			case "caption":
				if inCaption {
					out.captions = append(out.captions, captionBuf.String())
					captionBuf.Reset()
					inCaption = false
				}
			}
			i += 2 + gt + 1
			continue
		}

		// Check if `<` is followed by an ASCII letter starting a tag name; otherwise treat `<` as literal text.
		if i+1 >= n || !isASCIIAlpha(src[i+1]) {
			appendText("<")
			i++
			continue
		}

		tagEnd := findTagEnd(src, i+1)
		if tagEnd == -1 {
			appendText(src[i:])
			break
		}

		tagName, attrs := parseStartTag(src[i+1 : tagEnd])
		i = tagEnd + 1
		if tagName == "" {
			continue
		}

		out.tags[tagName] = true
		if (tagName == "table" || tagName == "td" || tagName == "th") && hasAttr(attrs, "border") {
			out.attrBorder = true
		}
		if styleVal, ok := attrs["style"]; ok {
			out.cssChunks = append(out.cssChunks, styleVal)
		}

		// Raw-text elements: <style> and <script>
		if tagName == "style" || tagName == "script" {
			rawContent, nextPos := readRawElement(src, i, tagName)
			if tagName == "style" {
				out.cssChunks = append(out.cssChunks, rawContent)
			}
			i = nextPos
			continue
		}

		switch tagName {
		case "tfoot":
			inTfoot = true
		case "caption":
			captionBuf.Reset()
			inCaption = true
		case "tr":
			flushCell()
			out.rows = append(out.rows, nil)
			out.attrs = append(out.attrs, nil)
			out.rowInTfoot = append(out.rowInTfoot, inTfoot)
		case "td", "th":
			if len(out.rows) > 0 {
				flushCell()
				inCell = true
				cellBuf.Reset()
				last := len(out.attrs) - 1
				out.attrs[last] = append(out.attrs[last], htmlCellMeta{
					tag:   tagName,
					attrs: attrs,
				})
			}
		case "strong", "b":
			if inCell && len(out.attrs) > 0 {
				lastRow := len(out.attrs) - 1
				if lastCell := len(out.attrs[lastRow]) - 1; lastCell >= 0 {
					out.attrs[lastRow][lastCell].hasBoldTag = true
				}
			}
		}
	}

	flushCell()
	if inCaption {
		out.captions = append(out.captions, captionBuf.String())
	}
	return out
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isHTMLSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

// findTagEnd finds the closing '>' of a start tag, respecting quoted attribute values.
func findTagEnd(src string, start int) int {
	var quote byte
	for i := start; i < len(src); i++ {
		ch := src[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
			continue
		}
		if ch == '>' {
			return i
		}
	}
	return -1
}

func parseStartTag(raw string) (string, map[string]string) {
	i := 0
	n := len(raw)
	for i < n && !isHTMLSpace(raw[i]) && raw[i] != '/' {
		i++
	}
	tagName := strings.ToLower(raw[:i])
	attrs := make(map[string]string)

	for i < n {
		for i < n && (isHTMLSpace(raw[i]) || raw[i] == '/') {
			i++
		}
		if i >= n {
			break
		}

		nameStart := i
		for i < n && !isHTMLSpace(raw[i]) && raw[i] != '=' && raw[i] != '/' {
			i++
		}
		attrName := strings.ToLower(raw[nameStart:i])
		if attrName == "" {
			i++
			continue
		}

		for i < n && isHTMLSpace(raw[i]) {
			i++
		}
		if i >= n || raw[i] != '=' {
			attrs[attrName] = ""
			continue
		}

		i++ // skip '='
		for i < n && isHTMLSpace(raw[i]) {
			i++
		}
		if i >= n {
			attrs[attrName] = ""
			break
		}

		if raw[i] == '"' || raw[i] == '\'' {
			q := raw[i]
			i++
			valStart := i
			for i < n && raw[i] != q {
				i++
			}
			attrs[attrName] = html.UnescapeString(raw[valStart:i])
			if i < n && raw[i] == q {
				i++
			}
			continue
		}

		valStart := i
		for i < n && !isHTMLSpace(raw[i]) {
			i++
		}
		attrs[attrName] = html.UnescapeString(raw[valStart:i])
	}

	return tagName, attrs
}

func hasAttr(attrs map[string]string, key string) bool {
	_, ok := attrs[key]
	return ok
}

// readRawElement reads raw content inside <style> or <script> up to its matching closing tag.
func readRawElement(src string, start int, tagName string) (string, int) {
	needle := "</" + tagName
	lower := strings.ToLower(src[start:])
	offset := 0
	for offset < len(lower) {
		idx := strings.Index(lower[offset:], needle)
		if idx == -1 {
			return src[start:], len(src)
		}
		endTagStart := start + offset + idx
		afterName := endTagStart + len(needle)
		if afterName < len(src) && (src[afterName] == '>' || isHTMLSpace(src[afterName]) || src[afterName] == '/') {
			content := src[start:endTagStart]
			if gt := strings.IndexByte(src[afterName:], '>'); gt != -1 {
				return content, afterName + gt + 1
			}
			return content, len(src)
		}
		offset += idx + len(needle)
	}
	return src[start:], len(src)
}

func stripCSSComments(css string) string {
	var b strings.Builder
	b.Grow(len(css))
	i := 0
	for i < len(css) {
		if strings.HasPrefix(css[i:], "/*") {
			if end := strings.Index(css[i+2:], "*/"); end != -1 {
				b.WriteByte(' ')
				i += 2 + end + 2
				continue
			}
			break
		}
		b.WriteByte(css[i])
		i++
	}
	return b.String()
}

func isCSSIdentByte(b byte) bool {
	return isASCIIAlpha(b) || (b >= '0' && b <= '9') || b == '_' || b == '-'
}

// hasVerticalBorderCSS detects CSS `border`, `border-left`, and `border-right` properties
// without RE2 lookarounds, ignoring custom properties like `--tbl-border:` and zero/none values.
func hasVerticalBorderCSS(css string) bool {
	lower := strings.ToLower(css)
	offset := 0
	for offset < len(lower) {
		idx := strings.Index(lower[offset:], "border")
		if idx == -1 {
			return false
		}
		pos := offset + idx
		offset = pos + len("border")

		// Preceding character must NOT be [A-Za-z0-9_-] so `--tbl-border:` is spared.
		if pos > 0 && isCSSIdentByte(lower[pos-1]) {
			continue
		}

		after := pos + len("border")
		if strings.HasPrefix(lower[after:], "-left") {
			after += len("-left")
		} else if strings.HasPrefix(lower[after:], "-right") {
			after += len("-right")
		}

		for after < len(lower) && isHTMLSpace(lower[after]) {
			after++
		}
		if after >= len(lower) || lower[after] != ':' {
			continue
		}
		after++ // skip ':'
		if after < len(lower) && lower[after] == ':' {
			continue
		}

		for after < len(lower) && isHTMLSpace(lower[after]) {
			after++
		}
		val := lower[after:]
		if isNoneCSSValue(val) || isZeroCSSValue(val) {
			continue
		}
		return true
	}
	return false
}

func isNoneCSSValue(val string) bool {
	if !strings.HasPrefix(val, "none") {
		return false
	}
	return len(val) == 4 || !isCSSIdentByte(val[4])
}

func isZeroCSSValue(val string) bool {
	if len(val) == 0 || val[0] != '0' {
		return false
	}
	if len(val) == 1 {
		return true
	}
	next := val[1]
	return (next < '0' || next > '9') && next != '.'
}

func removeAllWhitespace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := range len(s) {
		if !isHTMLSpace(s[i]) {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}
