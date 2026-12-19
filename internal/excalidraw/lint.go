// Package excalidraw embeds github.com/alexrios/godraw in-process to lint,
// leak-check, and render Excalidraw JSON v2 scenes to SVG, Retina PNG, and
// 1x reader-width preview PNG in a single vizctl invocation.
package excalidraw

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/alexrios/godraw"
)

// Severity classifies a scene lint diagnostic as a hard failure or a warning.
type Severity string

const (
	SeverityFail Severity = "FAIL"
	SeverityWarn Severity = "WARN"
)

// Finding represents a single structural, semiotic, or accessibility diagnostic
// (E1..E7) discovered while linting an Excalidraw scene.
type Finding struct {
	Rule     string   `json:"rule"`
	Severity Severity `json:"severity"`
	Message  string   `json:"message"`
}

type lintOptions struct {
	paths       []string
	strict      bool
	transparent bool
	format      string
	help        bool
}

type lintFileReport struct {
	Path     string    `json:"path"`
	OK       bool      `json:"ok"`
	Failures []Finding `json:"failures"`
	Warnings []Finding `json:"warnings"`
}

type lintJSONReport struct {
	OK     bool             `json:"ok"`
	Strict bool             `json:"strict"`
	Files  []lintFileReport `json:"files"`
}

const lintUsageText = `Usage: vizctl lint-excalidraw <scene.excalidraw|-> [--strict] [--transparent] [--format text|json]

Lint an Excalidraw JSON v2 scene in-process against structural, semiotic, and accessibility rules:
  E1 (FAIL)  Empty scene (0 active elements), negative element width/height, or duplicate element id
  E2 (WARN)  Missing or transparent appState.viewBackgroundColor without --transparent
  E3 (WARN)  Arrow missing startBinding or endBinding to an existing active element id
  E4 (WARN)  WCAG contrast below 4.5:1 for normal text or 3.0:1 for shape borders (#RRGGBB)
  E5 (WARN)  Delta triple redundancy (prefix glyph on tinted shapes, border style, and legend)
  E6 (WARN)  Cold-reader placeholders (foo/bar/TODO/N items) or unglossed invented short-codes
  E7 (WARN)  Estimated text width or height overflows its enclosing container shape

Options:
  --strict           Treat E2..E7 scene warnings as failures (exit 1)
  --transparent      Allow empty/transparent viewBackgroundColor (suppresses E2)
  --format text|json Output format (default: text)
  -h, --help         Show this help message and exit

Exit codes: 0 clean (or warnings without --strict), 1 lint failure, 2 CLI/read/parse error.
`

// RunLint executes the vizctl lint-excalidraw subcommand and returns its exit code.
func RunLint(args []string, stdout, stderr io.Writer) int {
	return runLintWithStdin(args, os.Stdin, stdout, stderr)
}

func runLintWithStdin(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, err := parseLintArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "lint-excalidraw: %v\n", err)
		return 2
	}
	if opts.help {
		fmt.Fprint(stdout, lintUsageText)
		return 0
	}

	anyFailed := false
	files := make([]lintFileReport, 0, len(opts.paths))
	for _, path := range opts.paths {
		raw, err := readSceneBytes(path, stdin)
		if err != nil {
			fmt.Fprintf(stderr, "lint-excalidraw: cannot read %s: %v\n", inputLabel(path), err)
			return 2
		}

		fails, warns, err := parseAndLintBytes(raw, opts.transparent)
		if err != nil {
			fmt.Fprintf(stderr, "lint-excalidraw: invalid scene %s: %v\n", inputLabel(path), err)
			return 2
		}
		if fails == nil {
			fails = []Finding{}
		}
		if warns == nil {
			warns = []Finding{}
		}

		label := inputLabel(path)
		failed := len(fails) > 0 || (opts.strict && len(warns) > 0)
		if failed {
			anyFailed = true
		}
		if opts.format == "json" {
			files = append(files, lintFileReport{
				Path:     label,
				OK:       !failed,
				Failures: fails,
				Warnings: warns,
			})
			continue
		}
		for _, w := range warns {
			fmt.Fprintf(stdout, "  [WARN] %s: %s\n", w.Rule, w.Message)
		}
		for _, f := range fails {
			fmt.Fprintf(stdout, "  [FAIL] %s: %s\n", f.Rule, f.Message)
		}

		switch {
		case !failed:
			fmt.Fprintf(stdout, "OK %s: %d fail(s), %d warning(s)\n", label, len(fails), len(warns))
		case len(fails) == 0 && opts.strict:
			fmt.Fprintf(stdout, "FAIL %s (--strict): %d fail(s), %d warning(s)\n", label, len(fails), len(warns))
		default:
			fmt.Fprintf(stdout, "FAIL %s: %d fail(s), %d warning(s)\n", label, len(fails), len(warns))
		}
	}

	if opts.format == "json" {
		out, err := json.Marshal(lintJSONReport{
			OK:     !anyFailed,
			Strict: opts.strict,
			Files:  files,
		}, jsontext.WithIndent("  "))
		if err != nil {
			fmt.Fprintf(stderr, "lint-excalidraw: marshal JSON: %v\n", err)
			return 2
		}
		fmt.Fprintln(stdout, string(out))
	}
	if anyFailed {
		return 1
	}
	return 0
}

func parseLintArgs(args []string) (lintOptions, error) {
	opts := lintOptions{format: "text"}
	stdinCount := 0

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			for _, p := range args[i+1:] {
				if p == "-" {
					stdinCount++
				}
				opts.paths = append(opts.paths, p)
			}
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			if arg == "-" {
				stdinCount++
			}
			opts.paths = append(opts.paths, arg)
			continue
		}

		name, val, hasEq := strings.Cut(arg, "=")
		parseBool := func() (bool, error) {
			if !hasEq {
				return true, nil
			}
			b, err := strconv.ParseBool(val)
			if err != nil {
				return false, fmt.Errorf("invalid boolean value for %s: %q", name, val)
			}
			return b, nil
		}

		switch name {
		case "-h", "--help":
			opts.help = true
			return opts, nil
		case "--strict":
			b, err := parseBool()
			if err != nil {
				return lintOptions{}, err
			}
			opts.strict = b
		case "--transparent":
			b, err := parseBool()
			if err != nil {
				return lintOptions{}, err
			}
			opts.transparent = b
		case "--format":
			v := val
			if !hasEq {
				if i+1 >= len(args) {
					return lintOptions{}, errors.New("flag --format requires a value")
				}
				i++
				v = args[i]
			}
			if v != "text" && v != "json" {
				return lintOptions{}, fmt.Errorf("invalid --format value %q: expected text or json", v)
			}
			opts.format = v
		default:
			return lintOptions{}, fmt.Errorf("unknown flag: %s", name)
		}
	}

	if len(opts.paths) == 0 {
		return lintOptions{}, errors.New("usage: vizctl lint-excalidraw <scene.excalidraw|-> [--strict] [--transparent] [--format text|json]")
	}
	if stdinCount > 1 {
		return lintOptions{}, errors.New(`stdin "-" cannot be specified more than once`)
	}
	return opts, nil
}

func parseAndLintBytes(raw []byte, transparent bool) (fails, warns []Finding, err error) {
	scene, parseErr := godraw.ParseSceneBytes(raw)
	if parseErr != nil {
		if e1Fails, ok := probeRawE1Failures(raw); ok {
			return e1Fails, nil, nil
		}
		return nil, nil, parseErr
	}
	fails, warns = lintScene(scene, transparent)
	return fails, warns, nil
}

// lintScene runs rules E1..E7 against a parsed godraw.Scene.
func lintScene(scene *godraw.Scene, transparent bool) (fails, warns []Finding) {
	if scene == nil {
		fails = append(fails, Finding{
			Rule:     "E1",
			Severity: SeverityFail,
			Message:  "empty scene: 0 active non-deleted elements",
		})
		return fails, warns
	}

	activeElements := make([]godraw.Element, 0, len(scene.Elements))
	activeByID := make(map[string]godraw.Element, len(scene.Elements))
	seenActiveIDs := make(map[string]int, len(scene.Elements))

	for _, el := range scene.Elements {
		if el.Width < 0 || el.Height < 0 {
			fails = append(fails, Finding{
				Rule:     "E1",
				Severity: SeverityFail,
				Message:  fmt.Sprintf("element %q (%s) has negative dimensions (%gx%g)", el.ID, el.Type, el.Width, el.Height),
			})
		}
		if el.IsDeleted {
			continue
		}
		activeElements = append(activeElements, el)
		if seenActiveIDs[el.ID] == 1 {
			fails = append(fails, Finding{
				Rule:     "E1",
				Severity: SeverityFail,
				Message:  fmt.Sprintf("duplicate active element id %q", el.ID),
			})
		}
		if seenActiveIDs[el.ID] == 0 {
			activeByID[el.ID] = el
		}
		seenActiveIDs[el.ID]++
	}

	if len(activeElements) == 0 {
		fails = append(fails, Finding{
			Rule:     "E1",
			Severity: SeverityFail,
			Message:  "empty scene: 0 active non-deleted elements",
		})
	}

	// E2: opaque canvas background check unless --transparent is enabled.
	viewBg := strings.TrimSpace(scene.AppState.ViewBackgroundColor)
	if !transparent && (viewBg == "" || strings.EqualFold(viewBg, "transparent")) {
		warns = append(warns, Finding{
			Rule:     "E2",
			Severity: SeverityWarn,
			Message:  fmt.Sprintf("appState.viewBackgroundColor is %q without --transparent (dark-mode stroke inversion risk)", viewBg),
		})
	}

	// E3: arrow binding check.
	for _, el := range activeElements {
		if el.Type != "arrow" {
			continue
		}
		startOK := isValidArrowBinding(el.StartBinding, el.ID, activeByID)
		endOK := isValidArrowBinding(el.EndBinding, el.ID, activeByID)
		if !startOK || !endOK {
			var missing []string
			if !startOK {
				missing = append(missing, "startBinding")
			}
			if !endOK {
				missing = append(missing, "endBinding")
			}
			warns = append(warns, Finding{
				Rule:     "E3",
				Severity: SeverityWarn,
				Message:  fmt.Sprintf("arrow %q is missing valid %s to an active element", el.ID, strings.Join(missing, " and ")),
			})
		}
	}

	// E4: WCAG 2.1 contrast check when #RRGGBB colors are present.
	hasCanvasHex := isHexRRGGBB(viewBg)
	for idx, el := range activeElements {
		fg := strings.TrimSpace(el.StrokeColor)
		if !isHexRRGGBB(fg) {
			continue
		}

		if el.Type == "text" {
			bg, bgDesc := resolveTextBackgroundHex(el, activeElements[:idx], activeByID, viewBg, hasCanvasHex)
			if bg == "" {
				continue
			}
			cr := wcagContrastRatio(fg, bg)
			if cr < 4.5 {
				warns = append(warns, Finding{
					Rule:     "E4",
					Severity: SeverityWarn,
					Message:  fmt.Sprintf("text %q strokeColor %s against %s has WCAG contrast %.2f:1 (< 4.5:1)", el.ID, fg, bgDesc, cr),
				})
			}
			continue
		}

		if isBorderShapeType(el.Type) && hasCanvasHex {
			cr := wcagContrastRatio(fg, viewBg)
			if cr < 3.0 {
				warns = append(warns, Finding{
					Rule:     "E4",
					Severity: SeverityWarn,
					Message:  fmt.Sprintf("%s %q border strokeColor %s against viewBackgroundColor %s has WCAG contrast %.2f:1 (< 3.0:1)", el.Type, el.ID, fg, viewBg, cr),
				})
			}
		}
	}

	// E5: orthogonal delta/valence triple redundancy + sign-indexed legend.
	warns = append(warns, lintDeltaTripleRedundancy(activeElements, activeByID)...)

	// E6: cold-reader placeholders and unglossed invented short-codes.
	warns = append(warns, lintColdReaderLabels(activeElements)...)

	// E7: estimated text width/height overflow inside container bounds.
	warns = append(warns, lintTextContainerOverflow(activeElements, activeByID, viewBg)...)

	return fails, warns
}

func isValidArrowBinding(b *godraw.Binding, selfID string, activeByID map[string]godraw.Element) bool {
	if b == nil || b.ElementID == "" || b.ElementID == selfID {
		return false
	}
	_, ok := activeByID[b.ElementID]
	return ok
}

func resolveTextBackgroundHex(
	textEl godraw.Element,
	underneath []godraw.Element,
	activeByID map[string]godraw.Element,
	viewBg string,
	hasCanvasHex bool,
) (bgHex, bgDesc string) {
	if textEl.ContainerID != nil && *textEl.ContainerID != "" {
		if cont, ok := activeByID[*textEl.ContainerID]; ok {
			cbg := strings.TrimSpace(cont.BackgroundColor)
			if isHexRRGGBB(cbg) {
				return cbg, fmt.Sprintf("container %q fill %s", cont.ID, cbg)
			}
		}
	}

	// For unbound text (or transparent container), check enclosing shapes underneath in z-order.
	for i := len(underneath) - 1; i >= 0; i-- {
		cand := underneath[i]
		if !isEnclosingFillType(cand.Type) {
			continue
		}
		cbg := strings.TrimSpace(cand.BackgroundColor)
		if !isHexRRGGBB(cbg) {
			continue
		}
		if elementContainsCenter(cand, textEl) {
			return cbg, fmt.Sprintf("enclosing %s %q fill %s", cand.Type, cand.ID, cbg)
		}
	}

	if hasCanvasHex {
		return viewBg, fmt.Sprintf("canvas viewBackgroundColor %s", viewBg)
	}
	return "", ""
}

func elementContainsCenter(container, inner godraw.Element) bool {
	if container.Width <= 0 || container.Height <= 0 {
		return false
	}
	cx := inner.X + max(0, inner.Width)/2
	cy := inner.Y + max(0, inner.Height)/2
	return cx >= container.X && cx <= container.X+container.Width &&
		cy >= container.Y && cy <= container.Y+container.Height
}

func isEnclosingFillType(t string) bool {
	switch t {
	case "rectangle", "ellipse", "diamond", "frame", "magicframe":
		return true
	default:
		return false
	}
}

func isBorderShapeType(t string) bool {
	switch t {
	case "rectangle", "ellipse", "diamond", "arrow", "line", "freedraw":
		return true
	default:
		return false
	}
}

func isHexRRGGBB(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for i := 1; i < 7; i++ {
		ch := s[i]
		isDigit := ch >= '0' && ch <= '9'
		isLower := ch >= 'a' && ch <= 'f'
		isUpper := ch >= 'A' && ch <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}

func wcagContrastRatio(hex1, hex2 string) float64 {
	l1 := wcagRelativeLuminance(hex1)
	l2 := wcagRelativeLuminance(hex2)
	hi, lo := max(l1, l2), min(l1, l2)
	return (hi + 0.05) / (lo + 0.05)
}

func wcagRelativeLuminance(hex string) float64 {
	raw := strings.TrimPrefix(hex, "#")
	var lin [3]float64
	for i := range 3 {
		v, _ := strconv.ParseUint(raw[i*2:i*2+2], 16, 8)
		c := float64(v) / 255.0
		if c <= 0.04045 {
			lin[i] = c / 12.92
		} else {
			lin[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*lin[0] + 0.7152*lin[1] + 0.0722*lin[2]
}

// probeRawE1Failures handles the edge case where godraw.ParseSceneBytes rejects
// an otherwise schema-valid Excalidraw JSON solely because an element has a
// negative width or height, allowing E1 to report FAIL (exit 1) rather than a
// parse error (exit 2).
func probeRawE1Failures(raw []byte) ([]Finding, bool) {
	trimmed := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var root map[string]any
	if err := json.Unmarshal(trimmed, &root); err != nil || root == nil {
		return nil, false
	}
	rawEls, ok := root["elements"].([]any)
	if !ok {
		return nil, false
	}

	var fails []Finding
	hasNegative := false
	activeCount := 0
	seenActive := make(map[string]int, len(rawEls))

	for _, item := range rawEls {
		obj, ok := item.(map[string]any)
		if !ok || obj == nil {
			return nil, false
		}
		id, okID := obj["id"].(string)
		typ, okType := obj["type"].(string)
		_, okX := finiteFloat(obj["x"])
		_, okY := finiteFloat(obj["y"])
		w, okW := finiteFloat(obj["width"])
		h, okH := finiteFloat(obj["height"])
		if !okID || id == "" || !okType || typ == "" || !okX || !okY || !okW || !okH {
			return nil, false
		}
		isDeleted := false
		if delVal, exists := obj["isDeleted"]; exists && delVal != nil {
			b, okBool := delVal.(bool)
			if !okBool {
				return nil, false
			}
			isDeleted = b
		}

		if w < 0 || h < 0 {
			hasNegative = true
			fails = append(fails, Finding{
				Rule:     "E1",
				Severity: SeverityFail,
				Message:  fmt.Sprintf("element %q (%s) has negative dimensions (%gx%g)", id, typ, w, h),
			})
		}
		if !isDeleted {
			activeCount++
			if seenActive[id] == 1 {
				fails = append(fails, Finding{
					Rule:     "E1",
					Severity: SeverityFail,
					Message:  fmt.Sprintf("duplicate active element id %q", id),
				})
			}
			seenActive[id]++
		}
	}

	if !hasNegative {
		return nil, false
	}
	if activeCount == 0 {
		fails = append(fails, Finding{
			Rule:     "E1",
			Severity: SeverityFail,
			Message:  "empty scene: 0 active non-deleted elements",
		})
	}
	return fails, true
}

func finiteFloat(v any) (float64, bool) {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}
