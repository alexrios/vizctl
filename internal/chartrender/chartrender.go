// Package chartrender renders Vega-Lite v5 specifications offline to SVG and/or PNG
// in a single headless Chrome pass using embedded Vega/Vega-Lite bundles, a
// configurable theme (~/.config/vizctl/theme.json or neutral default), pt-BR number/date locales, and in-process spec lint + leak check.
package chartrender

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/alexrios/vizctl/internal/leakcheck"
	"github.com/alexrios/vizctl/internal/speclint"
)

const renderTimeout = 20 * time.Second

const usageText = `Uso:
  vizctl render-chart <spec.vl.json> -o <out.svg|out.png> [-o <out2.png|out2.svg> ...] [flags]

Renderiza uma spec Vega-Lite v5 offline para um ou mais arquivos SVG/PNG em uma única
passagem com tema configurável (~/.config/vizctl/theme.json ou default neutro), locale pt-BR, lint (L1..L12) e leak-check integrados.

Flags:
  -o, --out FILE         Arquivo de saída .svg ou .png (repetível para gerar SVG e PNG juntos)
      --scale FLOAT      Fator de escala para saídas PNG (padrão 2)
      --dark             Aplica superfície escura (theme-dark.json ou default #0F172A)
      --no-theme         Não injeta tema padrão
      --theme FILE       Usa arquivo JSON de tema customizado
      --no-lint          Pula validação automática speclint (L1..L9) antes do render
      --no-leak-check    Pula varredura automática leak-check na spec e nos SVGs gerados
      --deny-list FILE   Arquivo opcional de termos proibidos repassado ao leak-check
      --allow-host HOST  Host adicional permitido no leak-check (repetível)
  -h, --help             Mostra esta ajuda
`

type options struct {
	specPath    string
	outPaths    []string
	scale       float64
	dark        bool
	noTheme     bool
	themePath   string
	noLint      bool
	noLeakCheck bool
	denyList    string
	hasDeny     bool
	allowHosts  []string
	help        bool
}

type fontAsset struct {
	name   string
	path   string
	mime   string
	format string
	weight string
	style  string
}

type renderPayload struct {
	OK        bool   `json:"ok"`
	SVG       string `json:"svg"`
	PNGBase64 string `json:"pngBase64"`
	Error     string `json:"error"`
}

type renderedOutputs struct {
	svg []byte
	png []byte
}

func configThemeFile(name, envName string) string {
	if env := strings.TrimSpace(os.Getenv(envName)); env != "" {
		return env
	}
	var base string
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		base = filepath.Join(xdg, "vizctl", name)
	} else if home, err := os.UserHomeDir(); err == nil && home != "" {
		base = filepath.Join(home, ".config", "vizctl", name)
	}
	if base != "" {
		if _, err := os.Stat(base); err == nil {
			return base
		}
	}
	return ""
}

func darkThemeOverlay() map[string]any {
	raw := defaultThemeDarkJSON
	if p := configThemeFile("theme-dark.json", "VIZCTL_THEME_DARK_FILE"); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			raw = b
		}
	}
	if cfg, err := unmarshalObject(raw); err == nil {
		return cfg
	}
	cfg, _ := unmarshalObject(defaultThemeDarkJSON)
	return cfg
}

// Run executes the render-chart CLI command and returns its process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	return runWithFontsDir(args, "", stdout, stderr)
}

func runWithFontsDir(args []string, fontsDirOverride string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if opts.help {
		fmt.Fprint(stdout, usageText)
		return 0
	}

	var needSVG, needPNG bool
	for _, outPath := range opts.outPaths {
		switch strings.ToLower(filepath.Ext(outPath)) {
		case ".svg":
			needSVG = true
		case ".png":
			needPNG = true
		default:
			fmt.Fprintln(stderr, "saída precisa terminar em .svg ou .png")
			return 2
		}
	}

	absSpecPath, err := filepath.Abs(opts.specPath)
	if err != nil {
		fmt.Fprintf(stderr, "erro resolvendo caminho da spec: %v\n", err)
		return 1
	}

	specRaw, err := os.ReadFile(absSpecPath)
	if err != nil {
		fmt.Fprintf(stderr, "erro lendo spec: %v\n", err)
		return 1
	}
	spec, err := unmarshalObject(specRaw)
	if err != nil {
		fmt.Fprintf(stderr, "erro lendo spec: %v\n", err)
		return 1
	}

	if !opts.noLint {
		var lintOut, lintErr bytes.Buffer
		lintCode := speclint.Run([]string{absSpecPath}, &lintOut, &lintErr)
		if lintErr.Len() > 0 {
			_, _ = stderr.Write(lintErr.Bytes())
		}
		if lintCode != 0 {
			if lintOut.Len() > 0 {
				_, _ = stderr.Write(lintOut.Bytes())
			}
			if lintCode == 2 {
				return 2
			}
			return 1
		}
		for line := range strings.SplitSeq(lintOut.String(), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || trimmed == "OK" {
				continue
			}
			fmt.Fprintln(stderr, line)
		}
	}

	if !opts.noLeakCheck {
		if opts.hasDeny {
			if err := guardDenyListAgainstOutputs(opts.denyList, opts.outPaths); err != nil {
				fmt.Fprintf(stderr, "leak_check: error: %v\n", err)
				return 2
			}
		}
		if lcCode := runInProcessLeakCheck([]string{opts.specPath}, opts, stdout, stderr); lcCode != 0 {
			return lcCode
		}
	}

	if err := embedLocalData(spec, filepath.Dir(absSpecPath)); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}

	if !opts.noTheme {
		var themeRaw []byte
		if opts.themePath != "" {
			themeRaw, err = os.ReadFile(opts.themePath)
			if err != nil {
				fmt.Fprintf(stderr, "erro lendo tema: %v\n", err)
				return 1
			}
		} else if p := configThemeFile("theme.json", "VIZCTL_THEME_FILE"); p != "" {
			themeRaw, err = os.ReadFile(p)
			if err != nil {
				fmt.Fprintf(stderr, "erro lendo tema: %v\n", err)
				return 1
			}
		} else {
			themeRaw = defaultThemeJSON
		}
		themeCfg, err := unmarshalObject(themeRaw)
		if err != nil {
			fmt.Fprintf(stderr, "erro lendo tema: %v\n", err)
			return 1
		}
		if opts.dark {
			themeCfg = deepMerge(themeCfg, darkThemeOverlay())
		}
		specCfg, _ := spec["config"].(map[string]any)
		spec["config"] = deepMerge(themeCfg, specCfg)
	}

	fontsDir := fontsDirOverride
	if fontsDir == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			fontsDir = filepath.Join(home, "Library", "Fonts")
		}
	}
	var activeFont string
	if cfg, ok := spec["config"].(map[string]any); ok {
		if f, ok := cfg["font"].(string); ok {
			activeFont = f
		}
	}
	fonts, hasOutfit := discoverOutfitFonts(fontsDir)
	if !hasOutfit && strings.Contains(strings.ToLower(activeFont), "outfit") {
		fmt.Fprintln(stderr, "aviso: Outfit não encontrada em ~/Library/Fonts; o render cai para Helvetica/Arial")
	}

	specBytes, err := json.Marshal(spec)
	if err != nil {
		fmt.Fprintf(stderr, "erro serializando spec preparada: %v\n", err)
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), renderTimeout)
	defer cancel()

	rendered, err := renderInHeadlessChrome(ctx, specBytes, needSVG, needPNG, opts.scale, fonts)
	if err != nil {
		fmt.Fprintf(stderr, "erro renderizando gráfico: %v\n", err)
		return 1
	}

	var svgOutputs []string
	for _, outPath := range opts.outPaths {
		var data []byte
		if strings.EqualFold(filepath.Ext(outPath), ".svg") {
			data = rendered.svg
			svgOutputs = append(svgOutputs, outPath)
		} else {
			data = rendered.png
		}
		if err := os.WriteFile(outPath, data, 0o644); err != nil {
			fmt.Fprintf(stderr, "erro escrevendo saída: %v\n", err)
			return 1
		}
	}

	if !opts.noLeakCheck && len(svgOutputs) > 0 {
		if lcCode := runInProcessLeakCheck(svgOutputs, opts, stdout, stderr); lcCode != 0 {
			return lcCode
		}
	}

	for _, outPath := range opts.outPaths {
		fmt.Fprintf(stdout, "%s escrito\n", filepath.Clean(outPath))
	}
	return 0
}

func runInProcessLeakCheck(targets []string, opts options, stdout, stderr io.Writer) int {
	lcArgs := make([]string, 0, len(targets)+2+len(opts.allowHosts)*2)
	lcArgs = append(lcArgs, targets...)
	if opts.hasDeny {
		lcArgs = append(lcArgs, "--deny-list", opts.denyList)
	}
	for _, h := range opts.allowHosts {
		lcArgs = append(lcArgs, "--allow-host", h)
	}
	var lcOut, lcErr bytes.Buffer
	code := leakcheck.Run(lcArgs, &lcOut, &lcErr)
	if code != 0 {
		if lcOut.Len() > 0 {
			_, _ = stdout.Write(lcOut.Bytes())
		}
		if lcErr.Len() > 0 {
			_, _ = stderr.Write(lcErr.Bytes())
		}
	}
	return code
}

func guardDenyListAgainstOutputs(denyPath string, outPaths []string) error {
	if strings.TrimSpace(denyPath) == "" {
		return nil
	}
	denyInfo, err := os.Stat(denyPath)
	if err != nil {
		return nil
	}
	denyAbs, err := filepath.Abs(denyPath)
	if err != nil {
		return err
	}
	denyReal := denyAbs
	if resolved, err := filepath.EvalSymlinks(denyAbs); err == nil {
		denyReal = filepath.Clean(resolved)
	}

	for _, outPath := range outPaths {
		outAbs, err := filepath.Abs(outPath)
		if err != nil {
			continue
		}
		if filepath.Clean(outAbs) == filepath.Clean(denyAbs) {
			return fmt.Errorf("deny-list '%s' matches scanned file '%s'; keep the deny-list outside scanned paths so it never ships", denyPath, outPath)
		}
		if outInfo, err := os.Stat(outPath); err == nil && os.SameFile(denyInfo, outInfo) {
			return fmt.Errorf("deny-list '%s' matches scanned file '%s'; keep the deny-list outside scanned paths so it never ships", denyPath, outPath)
		}
		if resolvedOut, err := filepath.EvalSymlinks(outAbs); err == nil && filepath.Clean(resolvedOut) == denyReal {
			return fmt.Errorf("deny-list '%s' matches scanned file '%s'; keep the deny-list outside scanned paths so it never ships", denyPath, outPath)
		}
	}
	return nil
}

func parseArgs(args []string) (options, error) {
	opts := options{
		scale: 2.0,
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
		case "-o", "--out":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			if strings.TrimSpace(v) == "" {
				return options{}, errors.New("flag -o / --out não pode ser vazia")
			}
			opts.outPaths = append(opts.outPaths, v)
		case "--scale":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
				return options{}, fmt.Errorf("--scale inválido %q: esperado número positivo", v)
			}
			opts.scale = f
		case "--dark":
			b, err := parseBool()
			if err != nil {
				return options{}, err
			}
			opts.dark = b
		case "--no-theme":
			b, err := parseBool()
			if err != nil {
				return options{}, err
			}
			opts.noTheme = b
		case "--theme":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			opts.themePath = v
		case "--no-lint":
			b, err := parseBool()
			if err != nil {
				return options{}, err
			}
			opts.noLint = b
		case "--no-leak-check":
			b, err := parseBool()
			if err != nil {
				return options{}, err
			}
			opts.noLeakCheck = b
		case "--deny-list":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			opts.denyList = v
			opts.hasDeny = true
		case "--allow-host":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			opts.allowHosts = append(opts.allowHosts, v)
		default:
			return options{}, fmt.Errorf("flag desconhecida: %s", name)
		}
	}

	if len(positional) == 0 {
		return options{}, errors.New("uso: vizctl render-chart <spec.vl.json> -o <out.svg|out.png> [-o <out2.png> ...] [--scale 2] [--dark] [--no-theme] [--theme FILE] [--no-lint] [--no-leak-check] [--deny-list FILE] [--allow-host HOST ...]")
	}
	if len(positional) > 1 {
		return options{}, fmt.Errorf("argumentos posicionais extras: %v", positional[1:])
	}
	if len(opts.outPaths) == 0 {
		return options{}, errors.New("flag obrigatória ausente: -o / --out")
	}
	opts.specPath = positional[0]
	return opts, nil
}

func unmarshalObject(raw []byte) (map[string]any, error) {
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	obj, ok := root.(map[string]any)
	if !ok {
		return nil, errors.New("raiz JSON precisa ser um objeto")
	}
	return obj, nil
}

func deepMerge(base, extra map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(extra))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range extra {
		extraMap, extraIsMap := v.(map[string]any)
		baseMap, baseIsMap := out[k].(map[string]any)
		if extraIsMap && baseIsMap {
			out[k] = deepMerge(baseMap, extraMap)
		} else {
			out[k] = v
		}
	}
	return out
}

func embedLocalData(node map[string]any, baseDir string) error {
	for _, key := range []string{"layer", "concat", "hconcat", "vconcat"} {
		arr, ok := node[key].([]any)
		if !ok {
			continue
		}
		for _, item := range arr {
			sub, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if err := embedLocalData(sub, baseDir); err != nil {
				return err
			}
		}
	}
	if sub, ok := node["spec"].(map[string]any); ok {
		if err := embedLocalData(sub, baseDir); err != nil {
			return err
		}
	}

	dataMap, ok := node["data"].(map[string]any)
	if !ok {
		return nil
	}
	rawURL, _ := dataMap["url"].(string)
	if rawURL == "" || strings.Contains(rawURL, "://") {
		return nil
	}

	resolved := rawURL
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(baseDir, resolved)
	}
	resolved = filepath.Clean(resolved)
	if abs, err := filepath.Abs(resolved); err == nil {
		resolved = abs
	}

	if _, err := os.Stat(resolved); err != nil {
		return fmt.Errorf("data.url não encontrado: %s", resolved)
	}

	isCSV := strings.EqualFold(filepath.Ext(resolved), ".csv")
	var values any
	if isCSV {
		rows, err := readCSVAsMaps(resolved)
		if err != nil {
			return fmt.Errorf("erro lendo CSV %s: %w", resolved, err)
		}
		values = rows
	} else {
		raw, err := os.ReadFile(resolved)
		if err != nil {
			return fmt.Errorf("erro lendo %s: %w", resolved, err)
		}
		if err := json.Unmarshal(raw, &values); err != nil {
			return fmt.Errorf("erro lendo JSON %s: %w", resolved, err)
		}
	}

	newData := map[string]any{
		"values": values,
	}
	if rawFmt, hasFmt := dataMap["format"]; hasFmt {
		if isCSV {
			if fmtMap, ok := rawFmt.(map[string]any); ok {
				cleaned := make(map[string]any, len(fmtMap))
				for k, v := range fmtMap {
					if k == "type" {
						if tStr, _ := v.(string); strings.EqualFold(tStr, "csv") {
							continue
						}
					}
					cleaned[k] = v
				}
				if len(cleaned) > 0 {
					newData["format"] = cleaned
				}
			} else if rawFmt != nil {
				newData["format"] = rawFmt
			}
		} else {
			newData["format"] = rawFmt
		}
	}
	node["data"] = newData
	return nil
}

func readCSVAsMaps(path string) ([]any, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	// Strip optional UTF-8 BOM so the first header column matches clean field names.
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))

	reader := csv.NewReader(bytes.NewReader(raw))
	reader.FieldsPerRecord = -1

	headers, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return []any{}, nil
	}
	if err != nil {
		return nil, err
	}

	rows := make([]any, 0)
	for {
		rec, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		row := make(map[string]any, len(headers))
		for i, h := range headers {
			if i < len(rec) {
				row[h] = rec[i]
			} else {
				row[h] = nil
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func discoverOutfitFonts(fontsDir string) ([]fontAsset, bool) {
	if fontsDir == "" {
		return nil, false
	}
	entries, err := os.ReadDir(fontsDir)
	if err != nil {
		return nil, false
	}

	hasAnyOutfit := false
	var assets []fontAsset
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)
		if !strings.HasPrefix(lower, "outfit") {
			continue
		}
		hasAnyOutfit = true

		mime, format := fontMimeAndFormat(lower)
		if mime == "" {
			continue
		}
		weight, style := inferFontWeightAndStyle(lower)
		assets = append(assets, fontAsset{
			name:   name,
			path:   filepath.Join(fontsDir, name),
			mime:   mime,
			format: format,
			weight: weight,
			style:  style,
		})
	}
	return assets, hasAnyOutfit
}

func fontMimeAndFormat(lowerName string) (mime, format string) {
	switch filepath.Ext(lowerName) {
	case ".ttf":
		return "font/ttf", "truetype"
	case ".otf":
		return "font/otf", "opentype"
	case ".woff2":
		return "font/woff2", "woff2"
	case ".woff":
		return "font/woff", "woff"
	default:
		return "", ""
	}
}

func inferFontWeightAndStyle(lowerName string) (weight, style string) {
	style = "normal"
	if strings.Contains(lowerName, "italic") {
		style = "italic"
	}
	switch {
	case strings.Contains(lowerName, "[wght]") || strings.Contains(lowerName, "variable"):
		return "100 900", style
	case strings.Contains(lowerName, "thin"):
		return "100", style
	case strings.Contains(lowerName, "extralight"):
		return "200", style
	case strings.Contains(lowerName, "light"):
		return "300", style
	case strings.Contains(lowerName, "medium"):
		return "500", style
	case strings.Contains(lowerName, "semibold"):
		return "600", style
	case strings.Contains(lowerName, "extrabold"):
		return "800", style
	case strings.Contains(lowerName, "black"):
		return "900", style
	case strings.Contains(lowerName, "bold"):
		return "700", style
	default:
		return "400", style
	}
}

func findChromeBinary() (string, error) {
	if envPath := strings.TrimSpace(os.Getenv("CHROME_PATH")); envPath != "" {
		if info, err := os.Stat(envPath); err == nil && !info.IsDir() {
			return envPath, nil
		}
		if lp, err := exec.LookPath(envPath); err == nil {
			return lp, nil
		}
		return "", fmt.Errorf("CHROME_PATH não encontrado: %s", envPath)
	}

	const macChrome = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
	if info, err := os.Stat(macChrome); err == nil && !info.IsDir() {
		return macChrome, nil
	}

	for _, candidate := range []string{
		"google-chrome",
		"google-chrome-stable",
		"chromium",
		"chromium-browser",
		"/Applications/Chromium.app/Contents/MacOS/Chromium",
	} {
		if strings.Contains(candidate, "/") {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate, nil
			}
			continue
		}
		if lp, err := exec.LookPath(candidate); err == nil {
			return lp, nil
		}
	}
	return "", errors.New("Chrome/Chromium não encontrado; defina CHROME_PATH ou instale Google Chrome")
}

func buildRunnerHTML(needSVG, needPNG bool, scale float64, fonts []fontAsset) []byte {
	var css strings.Builder
	for i, f := range fonts {
		fmt.Fprintf(&css, "@font-face { font-family: 'Outfit'; src: url('/fonts/%d') format('%s'); font-weight: %s; font-style: %s; }\n", i, f.format, f.weight, f.style)
	}

	scaleLit := strconv.FormatFloat(scale, 'f', -1, 64)
	needSVGLit := strconv.FormatBool(needSVG)
	needPNGLit := strconv.FormatBool(needPNG)
	page := `<!doctype html>
<html lang="pt-BR">
<head>
<meta charset="utf-8">
<style>
` + css.String() + `
</style>
<script src="/vega.js"></script>
<script src="/vega-lite.js"></script>
</head>
<body>
<script>
(async () => {
  let reported = false;
  async function postResult(payload) {
    if (reported) return;
    reported = true;
    try {
      await fetch('/result', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify(payload)
      });
    } catch (_) {}
  }

  window.addEventListener('error', (ev) => {
    postResult({ok: false, error: ev.message || String(ev.error || ev)});
  });
  window.addEventListener('unhandledrejection', (ev) => {
    postResult({ok: false, error: String(ev.reason)});
  });

  try {
    const FORMATO_PTBR = {
      decimal: ",",
      thousands: ".",
      grouping: [3],
      currency: ["R$ ", ""]
    };
    const TEMPO_PTBR = {
      dateTime: "%A, %e de %B de %Y. %X",
      date: "%d/%m/%Y",
      time: "%H:%M:%S",
      periods: ["AM", "PM"],
      days: ["domingo", "segunda", "terça", "quarta", "quinta", "sexta", "sábado"],
      shortDays: ["dom", "seg", "ter", "qua", "qui", "sex", "sáb"],
      months: ["janeiro", "fevereiro", "março", "abril", "maio", "junho", "julho", "agosto", "setembro", "outubro", "novembro", "dezembro"],
      shortMonths: ["jan", "fev", "mar", "abr", "mai", "jun", "jul", "ago", "set", "out", "nov", "dez"]
    };

    vega.formatLocale(FORMATO_PTBR);
    vega.timeFormatLocale(TEMPO_PTBR);

    if (document.fonts) {
      await Promise.allSettled([
        document.fonts.load("400 12px 'Outfit'"),
        document.fonts.load("500 12px 'Outfit'"),
        document.fonts.load("600 16px 'Outfit'"),
        document.fonts.load("700 16px 'Outfit'")
      ]);
      await document.fonts.ready;
    }

    const resp = await fetch('/spec.json');
    if (!resp.ok) {
      throw new Error('HTTP ' + resp.status + ' lendo /spec.json');
    }
    const spec = await resp.json();
    const vgSpec = vegaLite.compile(spec, {config: spec.config}).spec;
    const view = new vega.View(vega.parse(vgSpec), {renderer: 'none'});
    await view.runAsync();

    const result = {ok: true};
    if (` + needSVGLit + `) {
      result.svg = await view.toSVG();
    }
    if (` + needPNGLit + `) {
      const canvas = await view.toCanvas(` + scaleLit + `);
      const dataURL = canvas.toDataURL('image/png');
      const prefix = 'data:image/png;base64,';
      result.pngBase64 = dataURL.startsWith(prefix) ? dataURL.slice(prefix.length) : dataURL;
    }
    await postResult(result);
  } catch (err) {
    await postResult({ok: false, error: err && err.stack ? err.stack : String(err)});
  }
})();
</script>
</body>
</html>`
	return []byte(page)
}

func renderInHeadlessChrome(ctx context.Context, specBytes []byte, needSVG, needPNG bool, scale float64, fonts []fontAsset) (renderedOutputs, error) {
	chromeBin, err := findChromeBinary()
	if err != nil {
		return renderedOutputs{}, err
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return renderedOutputs{}, fmt.Errorf("listen loopback: %w", err)
	}
	defer ln.Close()

	htmlPage := buildRunnerHTML(needSVG, needPNG, scale, fonts)
	resultCh := make(chan renderPayload, 1)
	var gotResult atomic.Bool

	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(htmlPage)
	})
	mux.HandleFunc("GET /vega.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		_, _ = w.Write(vegaJS)
	})
	mux.HandleFunc("GET /vega-lite.js", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		_, _ = w.Write(vegaLiteJS)
	})
	mux.HandleFunc("GET /spec.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(specBytes)
	})
	mux.HandleFunc("GET /fonts/{id}", func(w http.ResponseWriter, r *http.Request) {
		idx, err := strconv.Atoi(r.PathValue("id"))
		if err != nil || idx < 0 || idx >= len(fonts) {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(fonts[idx].path)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", fonts[idx].mime)
		_, _ = w.Write(data)
	})
	mux.HandleFunc("POST /result", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<20))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var payload renderPayload
		if err := json.Unmarshal(body, &payload); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
		if gotResult.CompareAndSwap(false, true) {
			resultCh <- payload
		}
	})

	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		_ = srv.Serve(ln)
	}()
	defer srv.Close()

	userDataDir, err := os.MkdirTemp("", "vizctl-chrome-*")
	if err != nil {
		return renderedOutputs{}, fmt.Errorf("criar user-data-dir temporário: %w", err)
	}
	defer os.RemoveAll(userDataDir)

	targetURL := "http://" + ln.Addr().String() + "/"
	chromeCtx, cancelChrome := context.WithCancel(ctx)
	defer cancelChrome()

	cmd := exec.CommandContext(
		chromeCtx,
		chromeBin,
		"--headless=new",
		"--disable-gpu",
		"--no-first-run",
		"--no-default-browser-check",
		"--user-data-dir="+userDataDir,
		targetURL,
	)
	var chromeStderr bytes.Buffer
	cmd.Stderr = &chromeStderr

	if err := cmd.Start(); err != nil {
		return renderedOutputs{}, fmt.Errorf("iniciar Chrome headless: %w", err)
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var payload renderPayload
	select {
	case payload = <-resultCh:
		cancelChrome()
		<-waitCh
	case waitErr := <-waitCh:
		select {
		case payload = <-resultCh:
		default:
			if ctx.Err() != nil {
				return renderedOutputs{}, fmt.Errorf("timeout renderizando no Chrome (%s): %w", renderTimeout, ctx.Err())
			}
			errMsg := strings.TrimSpace(chromeStderr.String())
			if errMsg != "" {
				return renderedOutputs{}, fmt.Errorf("Chrome encerrou sem resultado (%v): %s", waitErr, errMsg)
			}
			return renderedOutputs{}, fmt.Errorf("Chrome encerrou sem resultado: %w", waitErr)
		}
	case <-ctx.Done():
		cancelChrome()
		<-waitCh
		return renderedOutputs{}, fmt.Errorf("timeout renderizando no Chrome (%s): %w", renderTimeout, ctx.Err())
	}

	if !payload.OK {
		return renderedOutputs{}, errors.New(payload.Error)
	}

	var out renderedOutputs
	if needSVG {
		if strings.TrimSpace(payload.SVG) == "" {
			return renderedOutputs{}, errors.New("SVG vazio retornado pelo Vega")
		}
		out.svg = []byte(payload.SVG)
	}
	if needPNG {
		pngBytes, err := base64.StdEncoding.DecodeString(payload.PNGBase64)
		if err != nil {
			return renderedOutputs{}, fmt.Errorf("decodificar PNG base64: %w", err)
		}
		if len(pngBytes) < 8 {
			return renderedOutputs{}, errors.New("PNG inválido retornado pelo Vega")
		}
		out.png = pngBytes
	}
	return out, nil
}
