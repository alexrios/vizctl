// Package palette validates chart color palettes in OKLab/OKLCH for lightness
// band, minimum chroma, color-vision deficiency separation (Machado 2009),
// normal-vision separation, WCAG surface contrast, and ordinal ramp properties.
package palette

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

const (
	chromaMin         = 0.10
	cvdTarget         = 8.0
	cvdFloor          = 6.0
	normalFloor       = 15.0
	contrastMin       = 3.0
	ordinalMinDL      = 0.06
	ordinalLightFloor = 2.0
	ordinalMaxHueDeg  = 40.0
)

type lightnessBand struct {
	lo float64
	hi float64
}

var modeBands = map[string]lightnessBand{
	"light": {lo: 0.43, hi: 0.77},
	"dark":  {lo: 0.48, hi: 0.67},
}

var defaultSurface = map[string]string{
	"light": "#FFFFFF",
	"dark":  "#0F172A",
}

type cvdModel struct {
	name   string
	matrix [3][3]float64
}

// Machado, Oliveira, and Fernandes (2009), severity 1.0, in linear RGB.
var (
	machadoProtan = cvdModel{
		name: "protan",
		matrix: [3][3]float64{
			{0.152286, 1.052583, -0.204868},
			{0.114503, 0.786281, 0.099216},
			{-0.003882, -0.048116, 1.051998},
		},
	}
	machadoDeutan = cvdModel{
		name: "deutan",
		matrix: [3][3]float64{
			{0.367322, 0.860646, -0.227968},
			{0.280085, 0.672501, 0.047413},
			{-0.011820, 0.042940, 0.968881},
		},
	}
	machadoTritan = cvdModel{
		name: "tritan",
		matrix: [3][3]float64{
			{1.255528, -0.076749, -0.178779},
			{-0.078411, 0.930809, 0.147602},
			{0.004733, 0.691367, 0.303900},
		},
	}
)

type options struct {
	paletteArg string
	mode       string
	surface    string
	pairs      string
	ordinal    bool
	tritan     bool
	format     string
	help       bool
}

type checkResult struct {
	state  string
	name   string
	detail string
}

type jsonCheck struct {
	Status string `json:"status"`
	Name   string `json:"name"`
	Detail string `json:"detail"`
}

type jsonReport struct {
	OK      bool        `json:"ok"`
	Mode    string      `json:"mode"`
	Surface string      `json:"surface"`
	Kind    string      `json:"kind"`
	Pairs   string      `json:"pairs,omitempty"`
	Colors  []string    `json:"colors"`
	Checks  []jsonCheck `json:"checks"`
}

const usageText = `Uso:
  vizctl validate-palette "<#hex,...>" [--mode light|dark] [--surface "#hex"] [--pairs adjacent|all] [--ordinal] [--tritan] [--format text|json]

Exit 0 sem FAIL (WARN passa), 1 com FAIL, 2 em erro de uso.
`

// Run executes the validate-palette CLI command and returns its process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if opts.help {
		fmt.Fprint(stdout, usageText)
		return 0
	}

	var colors []string
	for part := range strings.SplitSeq(opts.paletteArg, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			colors = append(colors, trimmed)
		}
	}

	surface := cmp.Or(strings.TrimSpace(opts.surface), defaultSurface[opts.mode])

	var bad []string
	for _, c := range colors {
		if !isValidHex(c) {
			bad = append(bad, c)
		}
	}
	if !isValidHex(surface) {
		bad = append(bad, surface)
	}
	if len(colors) == 0 || len(bad) > 0 {
		if len(bad) > 0 {
			fmt.Fprintf(stderr, "hex inválido: %s; esperado #rrggbb\n", formatStringList(bad))
		} else {
			fmt.Fprintln(stderr, "hex inválido: paleta vazia; esperado #rrggbb")
		}
		return 2
	}

	var (
		rep  []checkResult
		ok   bool
		kind string
	)
	if opts.ordinal {
		rep, ok = validateOrdinal(colors, opts.mode, surface)
		kind = "rampa ordinal"
	} else {
		models := []cvdModel{machadoProtan, machadoDeutan}
		if opts.tritan {
			models = append(models, machadoTritan)
		}
		rep, ok = validateCategorical(colors, opts.mode, surface, opts.pairs, models)
		kind = "categórica, pares " + opts.pairs
	}

	if opts.format == "json" {
		checks := make([]jsonCheck, 0, len(rep))
		for _, r := range rep {
			checks = append(checks, jsonCheck{
				Status: r.state,
				Name:   r.name,
				Detail: r.detail,
			})
		}
		report := jsonReport{
			OK:      ok,
			Mode:    opts.mode,
			Surface: surface,
			Kind:    "categorical",
			Pairs:   opts.pairs,
			Colors:  colors,
			Checks:  checks,
		}
		if opts.ordinal {
			report.Kind = "ordinal"
			report.Pairs = ""
		}
		out, err := json.Marshal(report, jsontext.WithIndent("  "))
		if err != nil {
			fmt.Fprintf(stderr, "validate-palette: marshal JSON: %v\n", err)
			return 2
		}
		fmt.Fprintln(stdout, string(out))
		if ok {
			return 0
		}
		return 1
	}

	fmt.Fprintf(stdout, "Paleta (%s, superfície %s, %s): %d cores\n", opts.mode, surface, kind, len(colors))
	for _, r := range rep {
		fmt.Fprintf(stdout, "  [%-4s] %-26s %s\n", r.state, r.name, r.detail)
	}
	if ok {
		fmt.Fprintln(stdout, "  -> OK")
		return 0
	}
	fmt.Fprintln(stdout, "  -> FALHA: corrija os itens marcados")
	return 1
}

func parseArgs(args []string) (options, error) {
	opts := options{
		mode:   "light",
		pairs:  "adjacent",
		format: "text",
	}
	var positional []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			positional = append(positional, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positional = append(positional, arg)
			continue
		}

		name, val, hasEq := strings.Cut(arg, "=")
		nextVal := func() (string, error) {
			if hasEq {
				return val, nil
			}
			if i+1 >= len(args) {
				return "", fmt.Errorf("flag %s requer um valor", name)
			}
			i++
			return args[i], nil
		}
		parseBool := func() (bool, error) {
			if !hasEq {
				return true, nil
			}
			b, err := strconv.ParseBool(val)
			if err != nil {
				return false, fmt.Errorf("valor inválido para %s: %q", name, val)
			}
			return b, nil
		}

		switch name {
		case "-h", "--help":
			opts.help = true
			return opts, nil
		case "--mode":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			if v != "light" && v != "dark" {
				return options{}, fmt.Errorf("--mode inválido %q: esperado light ou dark", v)
			}
			opts.mode = v
		case "--surface":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			opts.surface = v
		case "--pairs":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			if v != "adjacent" && v != "all" {
				return options{}, fmt.Errorf("--pairs inválido %q: esperado adjacent ou all", v)
			}
			opts.pairs = v
		case "--ordinal":
			b, err := parseBool()
			if err != nil {
				return options{}, err
			}
			opts.ordinal = b
		case "--tritan":
			b, err := parseBool()
			if err != nil {
				return options{}, err
			}
			opts.tritan = b
		case "--format":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			if v != "text" && v != "json" {
				return options{}, fmt.Errorf("--format inválido %q: esperado text ou json", v)
			}
			opts.format = v
		default:
			return options{}, fmt.Errorf("flag desconhecida: %s", name)
		}
	}

	if len(positional) == 0 {
		return options{}, errors.New("uso: vizctl validate-palette \"<#hex,...>\" [--mode light|dark] [--surface \"#hex\"] [--pairs adjacent|all] [--ordinal] [--tritan] [--format text|json]")
	}
	if len(positional) > 1 {
		return options{}, fmt.Errorf("argumentos posicionais extras: %v", positional[1:])
	}
	opts.paletteArg = positional[0]
	return opts, nil
}

func isValidHex(s string) bool {
	raw := strings.TrimPrefix(s, "#")
	if len(raw) != 6 {
		return false
	}
	for i := range 6 {
		ch := raw[i]
		isDigit := ch >= '0' && ch <= '9'
		isLower := ch >= 'a' && ch <= 'f'
		isUpper := ch >= 'A' && ch <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}

func linearRGB(hex string) [3]float64 {
	raw := strings.TrimPrefix(hex, "#")
	var out [3]float64
	for i := range 3 {
		v, _ := strconv.ParseUint(raw[i*2:i*2+2], 16, 8)
		c := float64(v) / 255.0
		if c <= 0.04045 {
			out[i] = c / 12.92
		} else {
			out[i] = math.Pow((c+0.055)/1.055, 2.4)
		}
	}
	return out
}

func oklab(rgb [3]float64) (L, a, b float64) {
	r, g, bl := rgb[0], rgb[1], rgb[2]
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*bl)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*bl)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*bl)
	return 0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s
}

func oklch(hex string) (L, C, hue float64) {
	L, a, b := oklab(linearRGB(hex))
	C = math.Hypot(a, b)
	hue = math.Mod(math.Atan2(b, a)*180.0/math.Pi, 360.0)
	if hue < 0 {
		hue += 360.0
	}
	return L, C, hue
}

func simulateCVD(hex string, matrix [3][3]float64) [3]float64 {
	rgb := linearRGB(hex)
	var out [3]float64
	for i := range 3 {
		sum := matrix[i][0]*rgb[0] + matrix[i][1]*rgb[1] + matrix[i][2]*rgb[2]
		out[i] = min(1.0, max(0.0, sum))
	}
	return out
}

func deltaE(rgb1, rgb2 [3]float64) float64 {
	l1, a1, b1 := oklab(rgb1)
	l2, a2, b2 := oklab(rgb2)
	dl, da, db := l1-l2, a1-a2, b1-b2
	return 100.0 * math.Sqrt(dl*dl+da*da+db*db)
}

func contrastRatio(h1, h2 string) float64 {
	lum := func(h string) float64 {
		rgb := linearRGB(h)
		return 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2]
	}
	l1, l2 := lum(h1), lum(h2)
	hi, lo := max(l1, l2), min(l1, l2)
	return (hi + 0.05) / (lo + 0.05)
}

type colorFloatPair struct {
	color    string
	val      float64
	decimals int
}

type colorTriple struct {
	c1       string
	c2       string
	val      float64
	decimals int
}

func validateCategorical(colors []string, mode, surface, pairs string, models []cvdModel) ([]checkResult, bool) {
	band := modeBands[mode]
	ok := true
	rep := make([]checkResult, 0, 5)

	var offBand []colorFloatPair
	var lowChroma []colorFloatPair
	for _, c := range colors {
		L, ch, _ := oklch(c)
		if L < band.lo || L > band.hi {
			offBand = append(offBand, colorFloatPair{color: c, val: L, decimals: 3})
		}
		if ch < chromaMin {
			lowChroma = append(lowChroma, colorFloatPair{color: c, val: ch, decimals: 3})
		}
	}

	if len(offBand) > 0 {
		ok = false
		rep = append(rep, checkResult{
			state:  "FAIL",
			name:   "Banda de luminosidade",
			detail: fmt.Sprintf("fora de L %s..%s: %s", formatPyFloat(band.lo), formatPyFloat(band.hi), formatColorFloatPairs(offBand)),
		})
	} else {
		rep = append(rep, checkResult{
			state:  "PASS",
			name:   "Banda de luminosidade",
			detail: fmt.Sprintf("%d dentro de L %s..%s", len(colors), formatPyFloat(band.lo), formatPyFloat(band.hi)),
		})
	}

	if len(lowChroma) > 0 {
		ok = false
		rep = append(rep, checkResult{
			state:  "FAIL",
			name:   "Croma mínimo",
			detail: fmt.Sprintf("abaixo de %s (lê como cinza): %s", formatPyFloat(chromaMin), formatColorFloatPairs(lowChroma)),
		})
	} else {
		rep = append(rep, checkResult{
			state:  "PASS",
			name:   "Croma mínimo",
			detail: fmt.Sprintf("todos >= %s", formatPyFloat(chromaMin)),
		})
	}

	var pairIdx [][2]int
	if pairs == "all" {
		for i := range len(colors) {
			for j := i + 1; j < len(colors); j++ {
				pairIdx = append(pairIdx, [2]int{i, j})
			}
		}
	} else {
		for i := range max(0, len(colors)-1) {
			pairIdx = append(pairIdx, [2]int{i, i + 1})
		}
	}

	type cvdCandidate struct {
		de   float64
		kind string
		c1   string
		c2   string
	}
	worstCVD := cvdCandidate{de: 99.0}
	hasCVD := false
	for _, m := range models {
		for _, p := range pairIdx {
			c1, c2 := colors[p[0]], colors[p[1]]
			de := deltaE(simulateCVD(c1, m.matrix), simulateCVD(c2, m.matrix))
			cand := cvdCandidate{de: de, kind: m.name, c1: c1, c2: c2}
			if !hasCVD || compareCVD(cand, worstCVD) < 0 {
				worstCVD = cand
				hasCVD = true
			}
		}
	}

	cvdState := "FAIL"
	switch {
	case worstCVD.de >= cvdTarget:
		cvdState = "PASS"
	case worstCVD.de >= cvdFloor:
		cvdState = "WARN"
	default:
		ok = false
	}
	rep = append(rep, checkResult{
		state:  cvdState,
		name:   "Separação CVD",
		detail: fmt.Sprintf("pior par %s %s x %s dE %.1f (%s); alvo >= %.1f, piso %.1f", pairs, worstCVD.c1, worstCVD.c2, worstCVD.de, worstCVD.kind, cvdTarget, cvdFloor),
	})

	type normCandidate struct {
		de float64
		c1 string
		c2 string
	}
	worstNorm := normCandidate{de: 99.0}
	hasNorm := false
	for _, p := range pairIdx {
		c1, c2 := colors[p[0]], colors[p[1]]
		de := deltaE(linearRGB(c1), linearRGB(c2))
		cand := normCandidate{de: de, c1: c1, c2: c2}
		if !hasNorm || compareNorm(cand, worstNorm) < 0 {
			worstNorm = cand
			hasNorm = true
		}
	}
	normState := "PASS"
	if worstNorm.de < normalFloor {
		normState = "FAIL"
		ok = false
	}
	rep = append(rep, checkResult{
		state:  normState,
		name:   "Piso visão normal",
		detail: fmt.Sprintf("pior par %s %s x %s dE %.1f; piso %.1f", pairs, worstNorm.c1, worstNorm.c2, worstNorm.de, normalFloor),
	})

	var lowContrast []colorFloatPair
	for _, c := range colors {
		cr := contrastRatio(c, surface)
		if cr < contrastMin {
			lowContrast = append(lowContrast, colorFloatPair{color: c, val: cr, decimals: 2})
		}
	}
	if len(lowContrast) > 0 {
		rep = append(rep, checkResult{
			state:  "WARN",
			name:   "Contraste vs superfície",
			detail: fmt.Sprintf("abaixo de %.1f:1, exige rótulo direto: %s", contrastMin, formatColorFloatPairs(lowContrast)),
		})
	} else {
		rep = append(rep, checkResult{
			state:  "PASS",
			name:   "Contraste vs superfície",
			detail: fmt.Sprintf("todos >= %.1f:1", contrastMin),
		})
	}

	return rep, ok
}

func validateOrdinal(colors []string, mode, surface string) ([]checkResult, bool) {
	ok := true
	rep := make([]checkResult, 0, 4)

	ls := make([]float64, len(colors))
	hues := make([]float64, len(colors))
	for i, c := range colors {
		L, _, h := oklch(c)
		ls[i] = L
		hues[i] = h
	}

	asc, desc := true, true
	for i := range max(0, len(ls)-1) {
		if ls[i] > ls[i+1] {
			asc = false
		}
		if ls[i] < ls[i+1] {
			desc = false
		}
	}
	mono := asc || desc
	if !mono {
		ok = false
		rep = append(rep, checkResult{
			state:  "FAIL",
			name:   "L monótona",
			detail: fmt.Sprintf("fora de ordem: %s", formatRoundedFloatList(ls, 3)),
		})
	} else {
		rep = append(rep, checkResult{
			state:  "PASS",
			name:   "L monótona",
			detail: "degraus em ordem",
		})
	}

	var thin []colorTriple
	for i := range max(0, len(ls)-1) {
		dl := math.Abs(ls[i+1] - ls[i])
		if dl < ordinalMinDL {
			thin = append(thin, colorTriple{c1: colors[i], c2: colors[i+1], val: dl, decimals: 3})
		}
	}
	if len(thin) > 0 {
		ok = false
		rep = append(rep, checkResult{
			state:  "FAIL",
			name:   "Delta L adjacente",
			detail: fmt.Sprintf("degraus colados: %s", formatColorTriples(thin)),
		})
	} else {
		rep = append(rep, checkResult{
			state:  "PASS",
			name:   "Delta L adjacente",
			detail: fmt.Sprintf("todos >= %s", formatPyFloat(ordinalMinDL)),
		})
	}

	type colorL struct {
		color string
		L     float64
	}
	byL := make([]colorL, len(colors))
	for i, c := range colors {
		byL[i] = colorL{color: c, L: ls[i]}
	}
	slices.SortStableFunc(byL, func(a, b colorL) int {
		return cmp.Compare(a.L, b.L)
	})
	lightest := byL[0].color
	if mode == "light" {
		lightest = byL[len(byL)-1].color
	}
	cr := contrastRatio(lightest, surface)
	crState := "PASS"
	if cr < ordinalLightFloor {
		crState = "FAIL"
		ok = false
	}
	rep = append(rep, checkResult{
		state:  crState,
		name:   "Contraste do extremo claro",
		detail: fmt.Sprintf("%s a %.2f:1 vs superfície; piso %.1f:1", lightest, cr, ordinalLightFloor),
	})

	spread := circularHueSpread(hues)
	hueState := "PASS"
	if spread > ordinalMaxHueDeg {
		hueState = "FAIL"
		ok = false
	}
	rep = append(rep, checkResult{
		state:  hueState,
		name:   "Matiz único",
		detail: fmt.Sprintf("amplitude de matiz %.0f graus; limite %.0f", spread, ordinalMaxHueDeg),
	})

	return rep, ok
}

// circularHueSpread returns the minimum circular arc (in degrees) enclosing all hues.
func circularHueSpread(hues []float64) float64 {
	if len(hues) <= 1 {
		return 0
	}
	sorted := slices.Clone(hues)
	slices.Sort(sorted)
	maxGap := 360.0 - sorted[len(sorted)-1] + sorted[0]
	for i := range len(sorted) - 1 {
		gap := sorted[i+1] - sorted[i]
		if gap > maxGap {
			maxGap = gap
		}
	}
	return max(0.0, 360.0-maxGap)
}

func compareCVD(a, b struct {
	de   float64
	kind string
	c1   string
	c2   string
}) int {
	if c := cmp.Compare(a.de, b.de); c != 0 {
		return c
	}
	if c := cmp.Compare(a.kind, b.kind); c != 0 {
		return c
	}
	if c := cmp.Compare(a.c1, b.c1); c != 0 {
		return c
	}
	return cmp.Compare(a.c2, b.c2)
}

func compareNorm(a, b struct {
	de float64
	c1 string
	c2 string
}) int {
	if c := cmp.Compare(a.de, b.de); c != 0 {
		return c
	}
	if c := cmp.Compare(a.c1, b.c1); c != 0 {
		return c
	}
	return cmp.Compare(a.c2, b.c2)
}

func formatPyFloat(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func roundTo(v float64, decimals int) float64 {
	pow := math.Pow10(decimals)
	return math.Round(v*pow) / pow
}

func formatStringList(items []string) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, s := range items {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteByte('\'')
		sb.WriteString(s)
		sb.WriteByte('\'')
	}
	sb.WriteByte(']')
	return sb.String()
}

func formatColorFloatPairs(items []colorFloatPair) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, it := range items {
		if i > 0 {
			sb.WriteString(", ")
		}
		fmt.Fprintf(&sb, "('%s', %s)", it.color, formatPyFloat(roundTo(it.val, it.decimals)))
	}
	sb.WriteByte(']')
	return sb.String()
}

func formatColorTriples(items []colorTriple) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, it := range items {
		if i > 0 {
			sb.WriteString(", ")
		}
		fmt.Fprintf(&sb, "('%s', '%s', %s)", it.c1, it.c2, formatPyFloat(roundTo(it.val, it.decimals)))
	}
	sb.WriteByte(']')
	return sb.String()
}

func formatRoundedFloatList(vals []float64, decimals int) string {
	var sb strings.Builder
	sb.WriteByte('[')
	for i, v := range vals {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(formatPyFloat(roundTo(v, decimals)))
	}
	sb.WriteByte(']')
	return sb.String()
}
