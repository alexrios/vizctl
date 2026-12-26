package leakcheck

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/xml"
	"errors"
	"html"
	"io"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var svgTextTags = map[string]bool{
	"text":  true,
	"tspan": true,
	"title": true,
	"desc":  true,
}

var floatPrefixRe = regexp.MustCompile(`^\s*(-?\d+(?:\.\d+)?)`)

type positionedText struct {
	text string
	x    *float64
	y    *float64
}

func parseFloatString(raw string) *float64 {
	m := floatPrefixRe.FindStringSubmatch(raw)
	if m == nil {
		return nil
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return new(v)
}

func parseFloatAny(val any) *float64 {
	switch v := val.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
		return new(v)
	case string:
		return parseFloatString(v)
	default:
		return nil
	}
}

func endsWithBareAllowedURL(segment string, allowHosts map[string]bool) bool {
	urls := extractURLs(segment)
	if len(urls) == 0 {
		return false
	}
	last := urls[len(urls)-1]
	if last.end != len(segment) {
		return false
	}
	if checkURLLeak(last.url, allowHosts) != "" {
		return false
	}
	parsed, err := url.Parse(last.url)
	if err != nil {
		return false
	}
	return parsed.Path == "" &&
		parsed.RawQuery == "" &&
		!parsed.ForceQuery &&
		parsed.Fragment == "" &&
		!strings.HasSuffix(last.url, "#")
}

func endsWithAssetTag(segment string) bool {
	spans := findAllWithBoundaries(segment, emailPattern.re, emailPattern.okBound)
	if len(spans) == 0 {
		return false
	}
	last := spans[len(spans)-1]
	if last[1] != len(segment) {
		return false
	}
	_, domain, _ := strings.Cut(segment[last[0]:last[1]], "@")
	return assetDomainRe.MatchString(domain)
}

func safeAdjacentJoin(segments []positionedText, allowHosts map[string]bool) string {
	if len(segments) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(segments[0].text)
	for i := 1; i < len(segments); i++ {
		prev := segments[i-1]
		curr := segments[i]
		if curr.text == "" {
			continue
		}
		sep := ""
		if endsWithBareAllowedURL(prev.text, allowHosts) && !strings.ContainsRune(".:@/?#", rune(curr.text[0])) {
			sep = " "
		} else if endsWithAssetTag(prev.text) {
			sep = " "
		} else if prev.text == "~" &&
			strings.HasPrefix(curr.text, "/") &&
			prev.y != nil &&
			curr.y != nil &&
			math.Abs(*prev.y-*curr.y) > 4.0 {
			sep = " "
		}
		b.WriteString(sep)
		b.WriteString(curr.text)
	}
	return b.String()
}

func spaceJoinPositioned(items []positionedText) string {
	var b strings.Builder
	for i, it := range items {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(it.text)
	}
	return b.String()
}

func buildReconstructedStreams(items []positionedText, allowHosts map[string]bool) []string {
	nonEmpty := make([]positionedText, 0, len(items))
	for _, it := range items {
		if it.text != "" {
			nonEmpty = append(nonEmpty, it)
		}
	}
	if len(nonEmpty) == 0 {
		return nil
	}

	var streams []string
	streams = append(streams, safeAdjacentJoin(nonEmpty, allowHosts))
	streams = append(streams, spaceJoinPositioned(nonEmpty))

	maxK := min(6, len(nonEmpty))
	for k := 2; k <= maxK; k++ {
		for i := 0; i <= len(nonEmpty)-k; i++ {
			streams = append(streams, safeAdjacentJoin(nonEmpty[i:i+k], allowHosts))
		}
	}

	type rowEntry struct {
		xKey float64
		idx  int
		item positionedText
	}
	rows := make(map[int64][]rowEntry)
	var rowOrder []int64

	for idx, it := range nonEmpty {
		if it.y == nil {
			continue
		}
		scaledY := *it.y * 10
		if math.IsNaN(scaledY) || math.IsInf(scaledY, 0) || math.Abs(scaledY) > 9e18 {
			continue
		}
		rowKey := int64(math.RoundToEven(scaledY))
		xKey := float64(idx)
		if it.x != nil {
			xKey = *it.x
		}
		if _, exists := rows[rowKey]; !exists {
			rowOrder = append(rowOrder, rowKey)
		}
		rows[rowKey] = append(rows[rowKey], rowEntry{xKey: xKey, idx: idx, item: it})
	}

	for _, key := range rowOrder {
		rowItems := rows[key]
		if len(rowItems) < 2 {
			continue
		}
		slices.SortFunc(rowItems, func(a, b rowEntry) int {
			if c := cmp.Compare(a.xKey, b.xKey); c != 0 {
				return c
			}
			return cmp.Compare(a.idx, b.idx)
		})
		ordered := make([]positionedText, len(rowItems))
		for i, entry := range rowItems {
			ordered[i] = entry.item
		}
		streams = append(streams, safeAdjacentJoin(ordered, allowHosts))
		streams = append(streams, spaceJoinPositioned(ordered))
		rowMaxK := min(6, len(ordered))
		for k := 2; k <= rowMaxK; k++ {
			for i := 0; i <= len(ordered)-k; i++ {
				streams = append(streams, safeAdjacentJoin(ordered[i:i+k], allowHosts))
			}
		}
	}

	seen := make(map[string]bool, len(streams))
	unique := make([]string, 0, len(streams))
	for _, s := range streams {
		if s != "" && !seen[s] {
			seen[s] = true
			unique = append(unique, s)
		}
	}
	return unique
}

type xmlNode struct {
	tag       string
	attrs     map[string]string
	textAttrs []string
	parent    *xmlNode
	children  []xmlChild
}

type xmlChild struct {
	elem *xmlNode
	text string
}

func (n *xmlNode) appendText(s string) {
	if s == "" {
		return
	}
	if len(n.children) > 0 && n.children[len(n.children)-1].elem == nil {
		n.children[len(n.children)-1].text += s
		return
	}
	n.children = append(n.children, xmlChild{text: s})
}

func (n *xmlNode) collectTextFrags(dst *[]string) {
	for _, ch := range n.children {
		if ch.elem != nil {
			ch.elem.collectTextFrags(dst)
		} else if trimmed := strings.TrimSpace(ch.text); trimmed != "" {
			*dst = append(*dst, trimmed)
		}
	}
}

func (n *xmlNode) hasTextAncestor() bool {
	for cur := n.parent; cur != nil; cur = cur.parent {
		if cur.tag == "text" {
			return true
		}
	}
	return false
}

func parseStrictXML(content string) (*xmlNode, error) {
	dec := xml.NewDecoder(strings.NewReader(content))
	dec.Strict = true
	dec.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) {
		return input, nil
	}

	var (
		root  *xmlNode
		stack []*xmlNode
	)

	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}

		switch t := tok.(type) {
		case xml.StartElement:
			if root != nil && len(stack) == 0 {
				return nil, errors.New("multiple XML root elements")
			}
			tag := strings.ToLower(t.Name.Local)
			if _, after, ok := strings.CutLast(tag, ":"); ok {
				tag = after
			}
			var attrs map[string]string
			var textAttrs []string
			for _, a := range t.Attr {
				k := strings.ToLower(a.Name.Local)
				if a.Name.Space == "" && (k == "x" || k == "y") {
					if attrs == nil {
						attrs = make(map[string]string, 2)
					}
					attrs[k] = a.Value
					continue
				}
				if isLeakSensitiveAttr(k) && strings.TrimSpace(a.Value) != "" {
					textAttrs = append(textAttrs, a.Value)
				}
			}
			var parent *xmlNode
			if len(stack) > 0 {
				parent = stack[len(stack)-1]
			}
			elem := &xmlNode{
				tag:       tag,
				attrs:     attrs,
				textAttrs: textAttrs,
				parent:    parent,
			}
			if parent != nil {
				parent.children = append(parent.children, xmlChild{elem: elem})
			} else {
				root = elem
			}
			stack = append(stack, elem)

		case xml.EndElement:
			if len(stack) == 0 {
				return nil, errors.New("unexpected closing tag")
			}
			stack = stack[:len(stack)-1]

		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].appendText(string(t))
			} else if strings.TrimSpace(string(t)) != "" {
				return nil, errors.New("character data outside root element")
			}
		}
	}

	if root == nil || len(stack) != 0 {
		return nil, errors.New("incomplete XML document")
	}
	return root, nil
}

func extractXMLReconstructions(content string, allowHosts map[string]bool, isHTML bool) []string {
	var (
		standalone []string
		positioned []positionedText
	)

	var root *xmlNode
	var err error
	if isHTML {
		err = errors.New("html uses fallback extractor")
	} else {
		root, err = parseStrictXML(content)
	}
	if err == nil {
		var walk func(n *xmlNode)
		walk = func(n *xmlNode) {
			if len(n.textAttrs) > 0 {
				standalone = append(standalone, n.textAttrs...)
			}
			if svgTextTags[n.tag] && !(n.tag == "tspan" && n.hasTextAncestor()) {
				var frags []string
				n.collectTextFrags(&frags)
				if len(frags) > 0 {
					fragItems := make([]positionedText, len(frags))
					for i, f := range frags {
						fragItems[i] = positionedText{text: f}
					}
					adj := safeAdjacentJoin(fragItems, allowHosts)
					spc := strings.Join(frags, " ")
					standalone = append(standalone, adj, spc)
					if len(fragItems) >= 2 {
						standalone = append(standalone, buildReconstructedStreams(fragItems, allowHosts)...)
					}
					if n.tag == "text" || n.tag == "tspan" {
						positioned = append(positioned, positionedText{
							text: adj,
							x:    parseFloatString(n.attrs["x"]),
							y:    parseFloatString(n.attrs["y"]),
						})
					}
				}
			}
			for _, ch := range n.children {
				if ch.elem != nil {
					walk(ch.elem)
				}
			}
		}
		walk(root)
	} else {
		fbStandalone, fbPositioned := extractFallbackHTML(content, allowHosts)
		standalone = append(standalone, fbStandalone...)
		positioned = append(positioned, fbPositioned...)
	}

	return append(standalone, buildReconstructedStreams(positioned, allowHosts)...)
}

type htmlFrame struct {
	tag    string
	x      *float64
	y      *float64
	chunks []string
}

func extractFallbackHTML(content string, allowHosts map[string]bool) ([]string, []positionedText) {
	var (
		stack      []htmlFrame
		standalone []string
		positioned []positionedText
	)

	emitPopped := func(f htmlFrame, hasTextAncestor bool) {
		var frags []string
		for _, c := range f.chunks {
			if trimmed := strings.TrimSpace(c); trimmed != "" {
				frags = append(frags, trimmed)
			}
		}
		if len(frags) == 0 {
			return
		}
		fragItems := make([]positionedText, len(frags))
		for i, fr := range frags {
			fragItems[i] = positionedText{text: fr}
		}
		adj := safeAdjacentJoin(fragItems, allowHosts)
		spc := strings.Join(frags, " ")
		switch {
		case f.tag == "title" || f.tag == "desc":
			standalone = append(standalone, adj, spc)
			if len(fragItems) >= 2 {
				standalone = append(standalone, buildReconstructedStreams(fragItems, allowHosts)...)
			}
		case f.tag == "text" || (f.tag == "tspan" && !hasTextAncestor):
			standalone = append(standalone, adj, spc)
			if len(fragItems) >= 2 {
				standalone = append(standalone, buildReconstructedStreams(fragItems, allowHosts)...)
			}
			positioned = append(positioned, positionedText{text: adj, x: f.x, y: f.y})
		}
	}

	addData := func(data string) {
		if data == "" {
			return
		}
		if len(stack) == 0 {
			if strings.TrimSpace(data) != "" {
				standalone = append(standalone, data)
			}
			return
		}
		for i := len(stack) - 1; i >= 0; i-- {
			t := stack[i].tag
			if t == "text" || t == "title" || t == "desc" {
				stack[i].chunks = append(stack[i].chunks, data)
				return
			}
		}
		stack[len(stack)-1].chunks = append(stack[len(stack)-1].chunks, data)
	}

	popMatching := func(lowTag string) {
		for idx := len(stack) - 1; idx >= 0; idx-- {
			if stack[idx].tag == lowTag {
				popped := stack[idx]
				stack = slices.Delete(stack, idx, idx+1)
				hasTextAncestor := slices.ContainsFunc(stack, func(f htmlFrame) bool {
					return f.tag == "text"
				})
				emitPopped(popped, hasTextAncestor)
				return
			}
		}
	}

	i := 0
	n := len(content)
	for i < n {
		lt := strings.IndexByte(content[i:], '<')
		if lt == -1 {
			addData(html.UnescapeString(content[i:]))
			break
		}
		if lt > 0 {
			addData(html.UnescapeString(content[i : i+lt]))
			i += lt
		}

		rem := content[i:]
		// HTML comment: <!-- ... -->
		if strings.HasPrefix(rem, "<!--") {
			if end := strings.Index(rem[4:], "-->"); end != -1 {
				i += 4 + end + 3
			} else {
				i = n
			}
			continue
		}
		// CDATA section: <![CDATA[ ... ]]>
		if len(rem) >= 9 && strings.EqualFold(rem[:9], "<![CDATA[") {
			if end := strings.Index(rem[9:], "]]>"); end != -1 {
				addData(rem[9 : 9+end])
				i += 9 + end + 3
			} else {
				addData(rem[9:])
				i = n
			}
			continue
		}
		// Declaration or processing instruction: <!...> or <?...>
		if strings.HasPrefix(rem, "<!") || strings.HasPrefix(rem, "<?") {
			if end := strings.IndexByte(rem[2:], '>'); end != -1 {
				i += 2 + end + 1
			} else {
				i = n
			}
			continue
		}
		// End tag: </tag...>
		if strings.HasPrefix(rem, "</") {
			if len(rem) > 2 && isASCIILetter(rem[2]) {
				end := findTagEnd(rem, 2)
				if end == -1 {
					addData(html.UnescapeString(rem))
					break
				}
				tagName := parseTagName(rem[2:end])
				popMatching(tagName)
				i += end + 1
				continue
			}
			addData("<")
			i++
			continue
		}
		// Start tag: <tag ...>
		if len(rem) > 1 && isASCIILetter(rem[1]) {
			end := findTagEnd(rem, 1)
			if end == -1 {
				addData(html.UnescapeString(rem))
				break
			}
			inner := rem[1:end]
			selfClosing := strings.HasSuffix(strings.TrimSpace(inner), "/")
			tagName, xAttr, yAttr, textAttrs := parseStartTag(inner)
			i += end + 1

			if len(textAttrs) > 0 {
				standalone = append(standalone, textAttrs...)
			}

			if (tagName == "script" || tagName == "style") && !selfClosing {
				i = skipRawTextElement(content, i, tagName)
				continue
			}

			if svgTextTags[tagName] {
				frame := htmlFrame{
					tag: tagName,
					x:   xAttr,
					y:   yAttr,
				}
				stack = append(stack, frame)
				if selfClosing {
					popMatching(tagName)
				}
			}
			continue
		}

		// Bare '<' in text content (e.g. "x < 5").
		addData("<")
		i++
	}

	for len(stack) > 0 {
		last := len(stack) - 1
		popped := stack[last]
		stack = stack[:last]
		hasTextAncestor := slices.ContainsFunc(stack, func(f htmlFrame) bool {
			return f.tag == "text"
		})
		emitPopped(popped, hasTextAncestor)
	}

	return standalone, positioned
}

func isASCIILetter(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func findTagEnd(s string, start int) int {
	var quote byte
	for i := start; i < len(s); i++ {
		ch := s[i]
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			quote = ch
		} else if ch == '>' {
			return i
		}
	}
	return -1
}

func parseTagName(inner string) string {
	end := 0
	for end < len(inner) && !isHTMLSpace(inner[end]) && inner[end] != '/' {
		end++
	}
	low := strings.ToLower(inner[:end])
	if _, after, ok := strings.CutLast(low, ":"); ok {
		return after
	}
	return low
}

func parseStartTag(inner string) (tag string, xVal, yVal *float64, textAttrs []string) {
	i := 0
	for i < len(inner) && !isHTMLSpace(inner[i]) && inner[i] != '/' {
		i++
	}
	tag = strings.ToLower(inner[:i])
	if _, after, ok := strings.CutLast(tag, ":"); ok {
		tag = after
	}
	isTextTag := svgTextTags[tag]

	for i < len(inner) {
		for i < len(inner) && (isHTMLSpace(inner[i]) || inner[i] == '/') {
			i++
		}
		if i >= len(inner) {
			break
		}
		nameStart := i
		for i < len(inner) && !isHTMLSpace(inner[i]) && inner[i] != '=' && inner[i] != '/' {
			i++
		}
		attrName := strings.ToLower(inner[nameStart:i])
		for i < len(inner) && isHTMLSpace(inner[i]) {
			i++
		}
		if i >= len(inner) || inner[i] != '=' {
			continue
		}
		i++ // skip '='
		for i < len(inner) && isHTMLSpace(inner[i]) {
			i++
		}
		if i >= len(inner) {
			break
		}

		var rawVal string
		if inner[i] == '"' || inner[i] == '\'' {
			q := inner[i]
			i++
			valStart := i
			for i < len(inner) && inner[i] != q {
				i++
			}
			rawVal = inner[valStart:i]
			if i < len(inner) {
				i++
			}
		} else {
			valStart := i
			for i < len(inner) && !isHTMLSpace(inner[i]) {
				i++
			}
			rawVal = inner[valStart:i]
		}

		local := attrName
		hasNS := false
		if _, after, ok := strings.CutLast(attrName, ":"); ok {
			local = after
			hasNS = true
		}
		if isTextTag && !hasNS && local == "x" {
			xVal = parseFloatString(html.UnescapeString(rawVal))
			continue
		}
		if isTextTag && !hasNS && local == "y" {
			yVal = parseFloatString(html.UnescapeString(rawVal))
			continue
		}
		if isLeakSensitiveAttr(local) {
			if decoded := html.UnescapeString(rawVal); strings.TrimSpace(decoded) != "" {
				textAttrs = append(textAttrs, decoded)
			}
		}
	}
	return tag, xVal, yVal, textAttrs
}

func skipRawTextElement(content string, start int, tagName string) int {
	needle := "</" + tagName
	for i := start; i <= len(content)-len(needle); i++ {
		if content[i] == '<' && content[i+1] == '/' && strings.EqualFold(content[i:i+len(needle)], needle) {
			after := i + len(needle)
			if after < len(content) && (content[after] == '>' || isHTMLSpace(content[after]) || content[after] == '/') {
				if end := findTagEnd(content[i:], 2); end != -1 {
					return i + end + 1
				}
				return len(content)
			}
		}
	}
	return len(content)
}

func isHTMLSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\f'
}

func isLeakSensitiveAttr(name string) bool {
	if strings.HasPrefix(name, "data-") || strings.HasPrefix(name, "aria-") {
		return true
	}
	switch name {
	case "href", "src", "action", "formaction", "title", "alt", "label", "summary", "content", "placeholder", "value", "desc":
		return true
	}
	return false
}

type jsonKV struct {
	key string
	val any
}

type jsonObject struct {
	entries []jsonKV
	vals    map[string]any
}

func (o *jsonObject) set(k string, v any) {
	o.entries = append(o.entries, jsonKV{key: k, val: v})
	o.vals[k] = v
}

func (o *jsonObject) get(k string) any {
	return o.vals[k]
}

func parseOrderedJSON(content string) (any, error) {
	dec := jsontext.NewDecoder(
		strings.NewReader(content),
		jsontext.AllowDuplicateNames(true),
		jsontext.AllowInvalidUTF8(true),
	)
	root, err := readOrderedJSONValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing JSON data")
	}
	return root, nil
}

func readOrderedJSONValue(dec *jsontext.Decoder) (any, error) {
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	return readOrderedJSONFromToken(dec, tok)
}

func readOrderedJSONFromToken(dec *jsontext.Decoder, tok jsontext.Token) (any, error) {
	switch tok.Kind() {
	case '{':
		obj := &jsonObject{vals: make(map[string]any)}
		for {
			next, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			if next.Kind() == '}' {
				return obj, nil
			}
			key := strings.Clone(next.String())
			val, err := readOrderedJSONValue(dec)
			if err != nil {
				return nil, err
			}
			obj.set(key, val)
		}

	case '[':
		var arr []any
		for {
			next, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			if next.Kind() == ']' {
				return arr, nil
			}
			val, err := readOrderedJSONFromToken(dec, next)
			if err != nil {
				return nil, err
			}
			arr = append(arr, val)
		}

	case '"':
		return strings.Clone(tok.String()), nil

	case '0':
		f, err := tok.Float()
		if err != nil {
			return nil, nil
		}
		return f, nil

	case 't', 'f':
		return tok.Bool(), nil

	case 'n':
		return nil, nil

	default:
		return nil, errors.New("unexpected JSON token")
	}
}

func extractJSONReconstructions(content string, allowHosts map[string]bool) ([]string, []string) {
	data, err := parseOrderedJSON(content)
	if err != nil {
		return nil, nil
	}

	var (
		textUnits     []string
		linkUnits     []string
		positionedAdj []positionedText
		positionedSpc []positionedText
	)

	var walk func(node any)
	walk = func(node any) {
		switch n := node.(type) {
		case *jsonObject:
			xVal := parseFloatAny(n.get("x"))
			yVal := parseFloatAny(n.get("y"))
			for _, kv := range n.entries {
				switch kv.key {
				case "text":
					if rawText, ok := kv.val.(string); ok && strings.TrimSpace(rawText) != "" {
						textUnits = append(textUnits, rawText)
						var lines []string
						for _, ln := range splitLines(rawText) {
							if trimmed := strings.TrimSpace(ln); trimmed != "" {
								lines = append(lines, trimmed)
							}
						}
						collapsedAdj := strings.Join(lines, "")
						collapsedSpc := strings.Join(lines, " ")
						if collapsedAdj != rawText {
							textUnits = append(textUnits, collapsedAdj)
						}
						if collapsedSpc != rawText {
							textUnits = append(textUnits, collapsedSpc)
						}
						positionedAdj = append(positionedAdj, positionedText{text: collapsedAdj, x: xVal, y: yVal})
						positionedSpc = append(positionedSpc, positionedText{text: collapsedSpc, x: xVal, y: yVal})
					} else {
						walk(kv.val)
					}
				case "link":
					if rawLink, ok := kv.val.(string); ok && strings.TrimSpace(rawLink) != "" {
						linkUnits = append(linkUnits, rawLink)
					} else {
						walk(kv.val)
					}
				default:
					if strings.TrimSpace(kv.key) != "" {
						textUnits = append(textUnits, kv.key)
					}
					walk(kv.val)
				}
			}

		case string:
			if strings.TrimSpace(n) != "" {
				textUnits = append(textUnits, n)
				if strings.ContainsAny(n, "\r\n") {
					var lines []string
					for _, ln := range splitLines(n) {
						if trimmed := strings.TrimSpace(ln); trimmed != "" {
							lines = append(lines, trimmed)
						}
					}
					if len(lines) > 0 {
						adj := strings.Join(lines, "")
						spc := strings.Join(lines, " ")
						if adj != n {
							textUnits = append(textUnits, adj)
						}
						if spc != n {
							textUnits = append(textUnits, spc)
						}
					}
				}
			}

		case []any:
			for _, item := range n {
				walk(item)
			}
		}
	}

	walk(data)
	reconstructed := make([]string, 0, len(textUnits))
	reconstructed = append(reconstructed, textUnits...)
	reconstructed = append(reconstructed, buildReconstructedStreams(positionedAdj, allowHosts)...)
	reconstructed = append(reconstructed, buildReconstructedStreams(positionedSpc, allowHosts)...)
	return reconstructed, linkUnits
}
