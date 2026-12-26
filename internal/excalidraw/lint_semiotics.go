package excalidraw

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alexrios/godraw"
)

// Neutral baseline surfaces, borders, and dark inks (design-system perfil de tokens + standard grays/slates)
// that must NOT be treated as delta-tinted colors in E5.
var neutralBaselineHexes = map[string]bool{
	"#ffffff": true,
	"#fefefe": true,
	"#fafafa": true,
	"#fafaff": true, // Light tint 50
	"#f8fafc": true,
	"#f8f9fa": true,
	"#f5f5ff": true, // Card tint 100
	"#f5f5f5": true,
	"#f3f4f6": true,
	"#f2f2f2": true,
	"#f1f5f9": true,
	"#f0f0f0": true,
	"#eeeeee": true,
	"#ebebff": true, // Muted tint 150
	"#e5e7eb": true,
	"#e2e8f0": true,
	"#e0e4f0": true, // design-system Border
	"#dddddd": true,
	"#d1d5db": true,
	"#cbd5e1": true,
	"#cccccc": true,
	"#bbbbbb": true,
	"#9ca3af": true,
	"#94a3b8": true,
	"#6b7280": true,
	"#656d8a": true, // design-system SubtleForeground
	"#64748b": true,
	"#555555": true,
	"#4b5563": true,
	"#4a5169": true, // design-system MutedForeground
	"#475569": true,
	"#374151": true,
	"#334155": true,
	"#222222": true,
	"#1f2937": true,
	"#1f2233": true, // design-system Foreground
	"#1e293b": true,
	"#1e1e1e": true,
	"#111827": true,
	"#0f172a": true,
	"#000000": true,
}

// Ultra-pale semantic delta tints whose RGB channel spread is small (< 18)
// but intentionally encode state/delta tinting (e.g. design-system DestructiveBG #FEF5F5).
var explicitAccentTintHexes = map[string]bool{
	"#fef5f5": true, // design-system DestructiveBG
	"#fef2f2": true, // Red 50
	"#fffbeb": true, // Amber 50
	"#fff7ed": true, // Orange 50
	"#f0fdf4": true, // Green 50
	"#f0fdfa": true, // Teal 50
	"#eff6ff": true, // Blue 50
	"#faf5ff": true, // Purple 50
}

// Recognized technical tokens of shape [A-Z]\d or [A-Z]\d{2} that are NOT invented diagram codes.
var allowedTechShortCodes = map[string]bool{
	// Architecture / web / cloud / diagramming standards
	"C1": true, "C2": true, "C3": true, "C4": true,
	"S3": true,
	"D2": true,
	"W3": true,
	"A4": true,
	// Cache & OSI network layers
	"L1": true, "L2": true, "L3": true, "L4": true, "L7": true,
	// Versions & JS runtime
	"V1": true, "V2": true, "V3": true, "V4": true,
	"V5": true, "V6": true, "V7": true, "V8": true,
	// Calendar quarters
	"Q1": true, "Q2": true, "Q3": true, "Q4": true,
	// Incident priorities & latency percentiles
	"P0": true, "P1": true, "P2": true, "P3": true, "P4": true,
	"P50": true, "P75": true, "P90": true, "P95": true, "P99": true,
	// HTTP/HTML headings & misc platform standards
	"H1": true, "H2": true, "H3": true,
	"X11": true, "X86": true,
}

var uiBarPrefixWords = map[string]bool{
	"search": true, "nav": true, "navigation": true, "top": true,
	"bottom": true, "side": true, "status": true, "tab": true,
	"menu": true, "tool": true, "progress": true, "scroll": true,
	"title": true, "header": true, "action": true, "filter": true,
	"address": true, "app": true, "snack": true, "command": true,
}

var (
	placeholderWordRe = regexp.MustCompile(`(?i)\b(?:foo|baz|foobar|qux)\b`)
	loremIpsumRe      = regexp.MustCompile(`(?i)\blorem\s+ipsum\b`)
	todoUpperRe       = regexp.MustCompile(`\b(?:TODO|TBD|FIXME)\b`)
	todoColonRe       = regexp.MustCompile(`(?i)\b(?:todo|tbd|fixme)\s*:`)
	nItemsRe          = regexp.MustCompile(`\b[NMX]\s+(?i:items?|itens|elementos|registros|rows|records)\b`)
	barWordRe         = regexp.MustCompile(`(?i)\bbar\b`)
	shortCodeCandRe   = regexp.MustCompile(`[A-Z]\d{1,2}|RL`)
	legendSignExplain = []string{
		"adicionad", "modificad", "alterad", "removid", "inalterad",
		"baseline", "unchanged", "added", "modified", "removed",
		"solid:", "dashed:", "dotted:", "borda sólida", "borda solida",
		"tracejad", "pontilhad",
	}
)

func isBoundedNodeShape(typ string) bool {
	switch typ {
	case "rectangle", "ellipse", "diamond":
		return true
	default:
		return false
	}
}

func isTintedDeltaColor(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "transparent" || !isHexRRGGBB(s) {
		return false
	}
	if neutralBaselineHexes[s] {
		return false
	}
	if explicitAccentTintHexes[s] {
		return true
	}
	r, _ := strconv.ParseInt(s[1:3], 16, 32)
	g, _ := strconv.ParseInt(s[3:5], 16, 32)
	b, _ := strconv.ParseInt(s[5:7], 16, 32)
	hi := max(r, g, b)
	lo := min(r, g, b)
	return hi-lo > 18
}

// detectGroupingBoundaries identifies outer node shapes that enclose at least
// one smaller bounded node shape (e.g. C4 system/VPC/cluster boundaries or legend boxes).
func detectGroupingBoundaries(activeElements []godraw.Element) map[string]bool {
	grouping := make(map[string]bool)
	for i := range activeElements {
		outer := activeElements[i]
		if !isBoundedNodeShape(outer.Type) || outer.Width <= 0 || outer.Height <= 0 {
			continue
		}
		outerArea := outer.Width * outer.Height
		for j := range activeElements {
			if i == j {
				continue
			}
			inner := activeElements[j]
			if !isBoundedNodeShape(inner.Type) || inner.Width <= 0 || inner.Height <= 0 {
				continue
			}
			innerArea := inner.Width * inner.Height
			if outerArea <= innerArea*1.25 {
				continue
			}
			if inner.X >= outer.X-2 && inner.Y >= outer.Y-2 &&
				inner.X+inner.Width <= outer.X+outer.Width+2 &&
				inner.Y+inner.Height <= outer.Y+outer.Height+2 {
				grouping[outer.ID] = true
				break
			}
		}
	}
	return grouping
}

// findImmediateNodeContainer returns the bounded node shape (rectangle, ellipse, diamond)
// that owns textEl via explicit containerId or smallest-area geometric enclosure.
// Bound arrow/line labels return nil so they are never misattributed to an enclosing box.
func findImmediateNodeContainer(
	textEl godraw.Element,
	activeElements []godraw.Element,
	activeByID map[string]godraw.Element,
	grouping map[string]bool,
	allowGrouping bool,
) *godraw.Element {
	if textEl.ContainerID != nil && *textEl.ContainerID != "" {
		cont, ok := activeByID[*textEl.ContainerID]
		if !ok || !isBoundedNodeShape(cont.Type) {
			return nil
		}
		if !allowGrouping && grouping[cont.ID] {
			return nil
		}
		return &cont
	}

	var best *godraw.Element
	bestArea := math.Inf(1)
	for i := range activeElements {
		cand := activeElements[i]
		if !isBoundedNodeShape(cand.Type) || cand.Width <= 0 || cand.Height <= 0 {
			continue
		}
		if !allowGrouping && grouping[cand.ID] {
			continue
		}
		if !elementContainsTextAnchor(cand, textEl) {
			continue
		}
		area := cand.Width * cand.Height
		if area < bestArea {
			c := cand
			best = &c
			bestArea = area
		}
	}
	return best
}

func detectLegendBoxesAndTexts(activeElements []godraw.Element) (legendBoxIDs map[string]bool, legendTextIDs map[string]bool, hasLegend bool) {
	legendBoxIDs = make(map[string]bool)
	legendTextIDs = make(map[string]bool)

	// 1. Frames named Legenda/Legend or shapes containing Legenda/Legend text.
	var legendRegions []godraw.Element
	for _, el := range activeElements {
		if el.IsFrame() && el.Name != nil {
			lowName := strings.ToLower(*el.Name)
			if strings.Contains(lowName, "legenda") || strings.Contains(lowName, "legend") {
				hasLegend = true
				legendBoxIDs[el.ID] = true
				legendRegions = append(legendRegions, el)
			}
		}
		if el.Type == "text" {
			low := strings.ToLower(el.Text)
			if strings.Contains(low, "legenda") || strings.Contains(low, "legend") {
				hasLegend = true
				legendTextIDs[el.ID] = true
			}
		}
	}

	// Mark any shape enclosing a "Legenda"/"Legend" heading text as a legend box.
	for _, el := range activeElements {
		if el.Type != "text" || !legendTextIDs[el.ID] {
			continue
		}
		for _, cand := range activeElements {
			if (isBoundedNodeShape(cand.Type) || cand.IsFrame()) && elementContainsCenter(cand, el) {
				legendBoxIDs[cand.ID] = true
				legendRegions = append(legendRegions, cand)
			}
		}
	}

	// Mark shapes & texts positioned inside a detected legend region.
	for _, reg := range legendRegions {
		for _, el := range activeElements {
			if el.ID == reg.ID {
				continue
			}
			if elementContainsCenter(reg, el) {
				if isBoundedNodeShape(el.Type) {
					legendBoxIDs[el.ID] = true
				}
				if el.Type == "text" {
					legendTextIDs[el.ID] = true
				}
			}
		}
	}

	// 2. Also recognize a bottom sign-indexed legend strip without an explicit "Legenda" heading
	// (e.g. "+ solid: added   ~ dashed: modified   baseline: unchanged" near the bottom of the scene).
	maxY := 0.0
	for _, el := range activeElements {
		maxY = max(maxY, el.Y+max(0, el.Height))
	}
	bottomThreshold := maxY - 120
	bottomExplainCount := 0
	for _, el := range activeElements {
		if el.Type != "text" {
			continue
		}
		low := strings.ToLower(el.Text)
		if countDeltaTokensInLegendLine(el.Text) >= 2 && containsAnySubstring(low, legendSignExplain) {
			hasLegend = true
			legendTextIDs[el.ID] = true
			continue
		}
		if el.Y >= bottomThreshold && (hasStrictDeltaPrefix(el.Text) != "" || containsAnySubstring(low, []string{"baseline", "inalterad", "unchanged"})) &&
			containsAnySubstring(low, legendSignExplain) {
			bottomExplainCount++
			legendTextIDs[el.ID] = true
		}
	}
	if bottomExplainCount >= 2 {
		hasLegend = true
	}

	return legendBoxIDs, legendTextIDs, hasLegend
}

func containsAnySubstring(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func countDeltaTokensInLegendLine(text string) int {
	count := 0
	for _, tok := range []string{"+ ", "~ ", "- ", "✓", "✗", "? "} {
		if strings.Contains(text, tok) {
			count++
		}
	}
	return count
}

// hasRecognizedPrefixGlyph reports whether any line of text begins with one of
// the delta/valence prefix glyphs (+, ~, -, ✓, ✗, ?), used to verify that tinted
// shapes carry a non-color glyph cue.
func hasRecognizedPrefixGlyph(text string) bool {
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if p := hasStrictDeltaPrefix(trimmed); p != "" {
			return true
		}
		switch {
		case strings.HasPrefix(trimmed, "+"),
			strings.HasPrefix(trimmed, "~"),
			strings.HasPrefix(trimmed, "-"),
			strings.HasPrefix(trimmed, "?"):
			return true
		}
	}
	return false
}

// hasStrictDeltaPrefix extracts a deliberate delta/valence prefix ("+", "~", "-", "✓", "✗", "?")
// while avoiding numeric/query false positives like "-42%", "~120ms", or "?due=2026".
func hasStrictDeltaPrefix(text string) string {
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		switch {
		case trimmed == "+" || strings.HasPrefix(trimmed, "+ ") || strings.HasPrefix(trimmed, "+\t"):
			return "+"
		case trimmed == "~" || strings.HasPrefix(trimmed, "~ ") || strings.HasPrefix(trimmed, "~\t"):
			return "~"
		case trimmed == "-" || strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "-\t"):
			return "-"
		case trimmed == "?" || strings.HasPrefix(trimmed, "? ") || strings.HasPrefix(trimmed, "?\t"):
			return "?"
		case strings.HasPrefix(trimmed, "✓") || strings.HasPrefix(trimmed, "✔"):
			return "✓"
		case strings.HasPrefix(trimmed, "✗") || strings.HasPrefix(trimmed, "✘"):
			return "✗"
		}
	}
	return ""
}

// lintDeltaTripleRedundancy implements rule E5:
//   - tinted node shapes must include a prefix glyph (+, ~, -, ✓, ✗, ?) in bound/contained text;
//   - ~ requires "dashed" strokeStyle, - requires "dashed"/"dotted" (not "solid"), and
//     ✗ requires non-thin-"solid" ("dotted"/"dashed" or solid strokeWidth >= 2.5);
//   - delta/valence glyphs in the scene require a legend indicator.
func lintDeltaTripleRedundancy(activeElements []godraw.Element, activeByID map[string]godraw.Element) []Finding {
	var warns []Finding
	grouping := detectGroupingBoundaries(activeElements)
	legendBoxIDs, legendTextIDs, hasLegend := detectLegendBoxesAndTexts(activeElements)

	textsByShape := make(map[string][]godraw.Element)
	var activeSceneGlyphs []string

	for _, el := range activeElements {
		if el.Type != "text" || strings.TrimSpace(el.Text) == "" {
			continue
		}
		cont := findImmediateNodeContainer(el, activeElements, activeByID, grouping, false)
		if cont != nil && !legendBoxIDs[cont.ID] {
			textsByShape[cont.ID] = append(textsByShape[cont.ID], el)
		}

		if legendTextIDs[el.ID] || (cont != nil && legendBoxIDs[cont.ID]) {
			continue
		}
		if glyph := hasStrictDeltaPrefix(el.Text); glyph != "" {
			if !slices.Contains(activeSceneGlyphs, glyph) {
				activeSceneGlyphs = append(activeSceneGlyphs, glyph)
			}
		}
	}

	for _, shape := range activeElements {
		if !isBoundedNodeShape(shape.Type) || grouping[shape.ID] || legendBoxIDs[shape.ID] {
			continue
		}
		shapeTexts := textsByShape[shape.ID]
		if len(shapeTexts) == 0 {
			continue
		}
		slices.SortStableFunc(shapeTexts, func(a, b godraw.Element) int {
			if c := cmp.Compare(a.Y, b.Y); c != 0 {
				return c
			}
			return cmp.Compare(a.X, b.X)
		})

		hasGlyph := false
		var primaryPrefix string
		for _, t := range shapeTexts {
			if hasRecognizedPrefixGlyph(t.Text) {
				hasGlyph = true
			}
			if primaryPrefix == "" {
				primaryPrefix = hasStrictDeltaPrefix(t.Text)
			}
		}

		if vecGlyph := detectVectorPrefixGlyph(shape, activeElements); vecGlyph != "" {
			hasGlyph = true
			if primaryPrefix == "" && vecGlyph != "vector" {
				primaryPrefix = vecGlyph
			}
			if !slices.Contains(activeSceneGlyphs, vecGlyph) && vecGlyph != "vector" {
				activeSceneGlyphs = append(activeSceneGlyphs, vecGlyph)
			}
		}

		tintedBg := isTintedDeltaColor(shape.BackgroundColor)
		tintedStroke := isTintedDeltaColor(shape.StrokeColor)
		if (tintedBg || tintedStroke) && !hasGlyph {
			sample := firstLinePreview(shapeTexts[0].Text)
			warns = append(warns, Finding{
				Rule:     "E5",
				Severity: SeverityWarn,
				Message:  fmt.Sprintf("%s %q (%q) uses accent/delta tint without a prefix glyph (+, ~, -, ✓, ✗, ?)", shape.Type, shape.ID, sample),
			})
		}

		// Borderless label-mask pills behind arrow/lifeline text (e.g.
		// strokeColor: "transparent") do not carry a visible border, so skip
		// stroke-style delta enforcement on them.
		rawStroke := strings.ToLower(strings.TrimSpace(shape.StrokeColor))
		if rawStroke == "" || rawStroke == "transparent" {
			continue
		}

		strokeStyle := strings.ToLower(cmp.Or(strings.TrimSpace(shape.StrokeStyle), "solid"))
		strokeWidth := shape.StrokeWidth
		if strokeWidth <= 0 {
			strokeWidth = 1.0
		}

		switch primaryPrefix {
		case "~":
			if strokeStyle != "dashed" {
				warns = append(warns, Finding{
					Rule:     "E5",
					Severity: SeverityWarn,
					Message:  fmt.Sprintf("modified (~) %s %q uses strokeStyle %q (expected \"dashed\" for delta triple redundancy)", shape.Type, shape.ID, strokeStyle),
				})
			}
		case "-":
			if strokeStyle == "solid" {
				warns = append(warns, Finding{
					Rule:     "E5",
					Severity: SeverityWarn,
					Message:  fmt.Sprintf("removed (-) %s %q uses strokeStyle \"solid\" (expected \"dashed\" or \"dotted\" for delta triple redundancy)", shape.Type, shape.ID),
				})
			}
		case "✗":
			if strokeStyle == "solid" && strokeWidth < 2.5 {
				warns = append(warns, Finding{
					Rule:     "E5",
					Severity: SeverityWarn,
					Message:  fmt.Sprintf("fault/rejected (✗) %s %q uses thin \"solid\" stroke (strokeWidth %g < 2.5; expected \"dotted\" or thick solid >= 2.5)", shape.Type, shape.ID, strokeWidth),
				})
			}
		}
	}

	if len(activeSceneGlyphs) > 0 && !hasLegend {
		warns = append(warns, Finding{
			Rule:     "E5",
			Severity: SeverityWarn,
			Message:  fmt.Sprintf("scene uses delta/valence prefix glyphs (%s) without a legend indicator (add a bottom Legenda/Legend)", strings.Join(activeSceneGlyphs, ", ")),
		})
	}

	return warns
}

// lintColdReaderLabels implements rule E6, flagging obvious placeholders and
// unglossed invented short-codes while keeping patterns tight for PT-BR and EN labels.
func lintColdReaderLabels(activeElements []godraw.Element) []Finding {
	var warns []Finding
	for _, el := range activeElements {
		if el.Type != "text" || strings.TrimSpace(el.Text) == "" {
			continue
		}
		if reason := detectPlaceholderOrShortCode(el.Text); reason != "" {
			warns = append(warns, Finding{
				Rule:     "E6",
				Severity: SeverityWarn,
				Message:  fmt.Sprintf("text %q (%q) contains %s; use concrete domain values and plain glossed terms", el.ID, firstLinePreview(el.Text), reason),
			})
		}
	}
	return warns
}

func detectPlaceholderOrShortCode(text string) string {
	if m := placeholderWordRe.FindString(text); m != "" {
		return fmt.Sprintf("placeholder %q", m)
	}
	if m := loremIpsumRe.FindString(text); m != "" {
		return fmt.Sprintf("placeholder %q", m)
	}
	if m := todoUpperRe.FindString(text); m != "" {
		return fmt.Sprintf("placeholder %q", m)
	}
	if m := todoColonRe.FindString(text); m != "" {
		return fmt.Sprintf("placeholder %q", strings.TrimSpace(m))
	}
	if m := nItemsRe.FindString(text); m != "" {
		return fmt.Sprintf("abstract placeholder %q", m)
	}
	for _, loc := range barWordRe.FindAllStringIndex(text, -1) {
		prev := precedingWordLower(text, loc[0])
		if !uiBarPrefixWords[prev] {
			return fmt.Sprintf("placeholder %q", text[loc[0]:loc[1]])
		}
	}

	for _, loc := range shortCodeCandRe.FindAllStringIndex(text, -1) {
		start, end := loc[0], loc[1]
		cand := text[start:end]
		if !hasStrictCodeTokenBoundaries(text, start, end) {
			continue
		}
		if allowedTechShortCodes[cand] {
			continue
		}
		if isParenthesizedGloss(text, start, end, cand) {
			continue
		}
		return fmt.Sprintf("unglossed invented short-code %q", cand)
	}

	return ""
}

func precedingWordLower(text string, idx int) string {
	i := min(idx, len(text))
	for i > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:i])
		if !unicode.IsSpace(r) {
			break
		}
		i -= size
	}
	end := i
	for i > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:i])
		if !unicode.IsLetter(r) {
			break
		}
		i -= size
	}
	if i == end {
		return ""
	}
	return strings.ToLower(text[i:end])
}

func hasStrictCodeTokenBoundaries(text string, start, end int) bool {
	if start > 0 {
		prev := text[start-1]
		if isASCIIAlphaNum(prev) || prev == '#' || prev == '-' || prev == '_' || prev == '/' || prev == '.' || prev == '@' {
			return false
		}
	}
	if end < len(text) {
		next := text[end]
		if isASCIIAlphaNum(next) || next == '-' || next == '_' || next == '/' || next == '.' {
			return false
		}
	}
	return true
}

func isParenthesizedGloss(text string, start, end int, code string) bool {
	// e.g. "Retry Loop (RL)" -> code is inside parentheses preceded by explanatory words.
	if start > 2 && end < len(text) && text[start-1] == '(' && text[end] == ')' {
		before := strings.TrimSpace(text[:start-1])
		if strings.Contains(before, " ") && len(before) >= len(code)+3 {
			return true
		}
	}
	return false
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// lintTextContainerOverflow implements rule E7, warning when estimated rendered
// text width (including ~5% font-metric slack) or height exceeds its container's
// usable inner dimensions.
func lintTextContainerOverflow(activeElements []godraw.Element, activeByID map[string]godraw.Element, viewBg string) []Finding {
	var warns []Finding
	grouping := detectGroupingBoundaries(activeElements)

	for _, el := range activeElements {
		if el.Type != "text" || strings.TrimSpace(el.Text) == "" {
			continue
		}
		cont := findImmediateNodeContainer(el, activeElements, activeByID, grouping, el.ContainerID != nil)
		if cont == nil {
			continue
		}

		estW, estH, fontSize := estimateTextBounds(el)
		innerW, innerH := containerInnerBounds(*cont)

		// Small borderless/canvas-matched rectangles behind single-line text are
		// arrow/lifeline label masks, not framed node boxes. Skip vertical padding
		// overflow for them as long as the text visually fits horizontally.
		if isLabelMaskRect(*cont, el, viewBg) {
			if estW <= cont.Width {
				continue
			}
			warns = append(warns, Finding{
				Rule:     "E7",
				Severity: SeverityWarn,
				Message:  fmt.Sprintf("text %q (%q, est. %.0fx%.0f px at fontSize %g) overflows %s %q inner width (%.0fx%.0f px)", el.ID, firstLinePreview(el.Text), estW, estH, fontSize, cont.Type, cont.ID, cont.Width, cont.Height),
			})
			continue
		}

		if estW > innerW || estH > innerH {
			var axis string
			switch {
			case estW > innerW && estH > innerH:
				axis = "width and height"
			case estW > innerW:
				axis = "width"
			default:
				axis = "height"
			}
			warns = append(warns, Finding{
				Rule:     "E7",
				Severity: SeverityWarn,
				Message:  fmt.Sprintf("text %q (%q, est. %.0fx%.0f px at fontSize %g) overflows %s %q inner %s (%.0fx%.0f px)", el.ID, firstLinePreview(el.Text), estW, estH, fontSize, cont.Type, cont.ID, axis, innerW, innerH),
			})
		}
	}
	return warns
}

func isLabelMaskRect(cont, textEl godraw.Element, viewBg string) bool {
	if cont.Type != "rectangle" || cont.Height <= 0 || cont.Height > 28 {
		return false
	}
	trimmed := strings.TrimSpace(strings.ReplaceAll(textEl.Text, "\r\n", "\n"))
	if strings.Contains(trimmed, "\n") {
		return false
	}
	stroke := strings.ToLower(strings.TrimSpace(cont.StrokeColor))
	if stroke == "" || stroke == "transparent" {
		return true
	}
	if bg := strings.ToLower(strings.TrimSpace(viewBg)); bg != "" && stroke == bg {
		return true
	}
	return false
}

// detectVectorPrefixGlyph detects 1-3 short line/freedraw elements positioned
// inside or tightly at the left edge of a bounded shape (used as vector ✓/✗/~
// icons when embedded fonts lack Unicode glyphs). Returns "✗", "✓", "vector",
// or "" if none are found.
func detectVectorPrefixGlyph(shape godraw.Element, activeElements []godraw.Element) string {
	var hits []godraw.Element
	for _, el := range activeElements {
		if el.Type != "line" && el.Type != "freedraw" {
			continue
		}
		if el.StartBinding != nil || el.EndBinding != nil {
			continue
		}
		minX, minY, maxX, maxY := elementVisualBounds(el)
		w := maxX - minX
		h := maxY - minY
		if w > 24 || h > 24 || max(w, h) < 4 {
			continue
		}
		// Must sit vertically within the shape (with small tolerance) and
		// horizontally inside the left margin or tightly at the left edge.
		if minY < shape.Y-4 || maxY > shape.Y+shape.Height+4 {
			continue
		}
		if minX < shape.X-20 || minX > shape.X+36 || maxX > shape.X+min(shape.Width+2, 60) {
			continue
		}
		hits = append(hits, el)
	}
	if len(hits) == 0 || len(hits) > 3 {
		return ""
	}
	if len(hits) == 2 && areCrossedDiagonals(hits[0], hits[1]) {
		return "✗"
	}
	if len(hits) == 1 && isCheckmarkPolyline(hits[0]) {
		return "✓"
	}
	return "vector"
}

func elementVisualBounds(el godraw.Element) (minX, minY, maxX, maxY float64) {
	if len(el.Points) > 0 {
		minX, minY = math.Inf(1), math.Inf(1)
		maxX, maxY = math.Inf(-1), math.Inf(-1)
		for _, p := range el.Points {
			px := el.X + p.X()
			py := el.Y + p.Y()
			minX = min(minX, px)
			minY = min(minY, py)
			maxX = max(maxX, px)
			maxY = max(maxY, py)
		}
		return minX, minY, maxX, maxY
	}
	return el.X, el.Y, el.X + max(0, el.Width), el.Y + max(0, el.Height)
}

func isCheckmarkPolyline(el godraw.Element) bool {
	if len(el.Points) != 3 {
		return false
	}
	dx1 := el.Points[1].X() - el.Points[0].X()
	dy1 := el.Points[1].Y() - el.Points[0].Y()
	dx2 := el.Points[2].X() - el.Points[1].X()
	dy2 := el.Points[2].Y() - el.Points[1].Y()
	return dx1 > 0 && dy1 > 0 && dx2 > 0 && dy2 < 0
}

func areCrossedDiagonals(a, b godraw.Element) bool {
	if len(a.Points) != 2 || len(b.Points) != 2 {
		return false
	}
	ax1, ay1 := a.X+a.Points[0].X(), a.Y+a.Points[0].Y()
	ax2, ay2 := a.X+a.Points[1].X(), a.Y+a.Points[1].Y()
	bx1, by1 := b.X+b.Points[0].X(), b.Y+b.Points[0].Y()
	bx2, by2 := b.X+b.Points[1].X(), b.Y+b.Points[1].Y()
	slopeA := (ay2 - ay1) * (ax2 - ax1)
	slopeB := (by2 - by1) * (bx2 - bx1)
	if !((slopeA > 0 && slopeB < 0) || (slopeA < 0 && slopeB > 0)) {
		return false
	}
	cross := func(ox, oy, px, py, qx, qy float64) float64 {
		return (px-ox)*(qy-oy) - (py-oy)*(qx-ox)
	}
	d1 := cross(ax1, ay1, ax2, ay2, bx1, by1)
	d2 := cross(ax1, ay1, ax2, ay2, bx2, by2)
	d3 := cross(bx1, by1, bx2, by2, ax1, ay1)
	d4 := cross(bx1, by1, bx2, by2, ax2, ay2)
	return (d1*d2) <= 0 && (d3*d4) <= 0
}

func estimateTextBounds(el godraw.Element) (estWidth, estHeight, fontSize float64) {
	fontSize = el.FontSize
	if fontSize <= 0 {
		fontSize = 20.0
	}
	lineHeight := el.LineHeight
	if lineHeight <= 0 {
		lineHeight = 1.25
	}
	isMono := el.FontFamily == 3

	lines := strings.Split(strings.ReplaceAll(el.Text, "\r\n", "\n"), "\n")
	maxLineW := 0.0
	for _, line := range lines {
		maxLineW = max(maxLineW, estimateSingleLineWidth(line, fontSize, isMono))
	}

	// Add ~5% horizontal slack for cross-platform / embedded font metrics.
	estWidth = maxLineW * 1.05
	if len(lines) <= 1 {
		estHeight = fontSize * 1.15
	} else {
		estHeight = float64(len(lines)) * fontSize * lineHeight
	}
	return estWidth, estHeight, fontSize
}

func estimateSingleLineWidth(line string, fontSize float64, isMono bool) float64 {
	if isMono {
		runes := 0
		for _, r := range line {
			if r == '\t' {
				runes += 4
			} else {
				runes++
			}
		}
		return float64(runes) * fontSize * 0.60
	}

	units := 0.0
	for _, r := range line {
		switch {
		case r == '\t':
			units += 1.20
		case strings.ContainsRune(" ilIjtfr!.,:;'|()[]{}", r):
			units += 0.30
		case r == '-' || r == '/' || r == '\\':
			units += 0.36
		case strings.ContainsRune("WMmw@%&—", r):
			units += 0.78
		case r > 0x2E80: // CJK / full-width symbols
			units += 1.00
		case unicode.IsUpper(r) || strings.ContainsRune("+~✓✗✔✘?=", r):
			units += 0.60
		default:
			units += 0.52
		}
	}
	return units * fontSize
}

func containerInnerBounds(cont godraw.Element) (innerW, innerH float64) {
	switch cont.Type {
	case "ellipse":
		return max(1, cont.Width*0.85-8), max(1, cont.Height*0.85-6)
	case "diamond":
		return max(1, cont.Width*0.68-6), max(1, cont.Height*0.68-6)
	default: // rectangle
		return max(1, cont.Width-10), max(1, cont.Height-8)
	}
}

func elementContainsTextAnchor(container, textEl godraw.Element) bool {
	if elementContainsCenter(container, textEl) {
		return true
	}
	if container.Width <= 4 || container.Height <= 4 {
		return false
	}
	ax := textEl.X + 2
	ay := textEl.Y + 2
	return ax >= container.X && ax <= container.X+container.Width-2 &&
		ay >= container.Y && ay <= container.Y+container.Height-2
}

func firstLinePreview(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n")), "\n")
	runes := []rune(line)
	if len(runes) > 36 {
		return string(runes[:36]) + "..."
	}
	return line
}
