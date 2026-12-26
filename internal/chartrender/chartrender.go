// Package chartrender renders Vega-Lite v5 specifications offline to SVG and/or PNG
// in a single pure-Go pass using embedded vego (zero Chrome, zero JS), a
// configurable theme (~/.config/vizctl/theme.json or neutral default), pt-BR number/date locales, and in-process spec lint + leak check.
package chartrender

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/alexrios/vego"
	"github.com/alexrios/vizctl/internal/cli"
	"github.com/alexrios/vizctl/internal/fileutil"
	"github.com/alexrios/vizctl/internal/leakcheck"
	"github.com/alexrios/vizctl/internal/speclint"
	"github.com/alexrios/vizctl/internal/tokens"
)

const renderTimeout = 20 * time.Second

const usageText = `Uso:
  vizctl render-chart <spec.vl.json> -o <out.svg|out.png> [-o <out2.png|out2.svg> ...] [flags]

Renderiza uma spec Vega-Lite v5 offline em Go puro (via vego embutido, sem Chrome/JS) para um ou mais arquivos SVG/PNG em uma única
passagem com tema configurável (~/.config/vizctl/theme.json ou default neutro), locale pt-BR, lint (L1..L12) e leak-check integrados.

Flags:
  -o, --out FILE         Arquivo de saída .svg ou .png (repetível para gerar SVG e PNG juntos)
      --scale FLOAT      Fator de escala para saídas PNG (padrão 2)
      --dark             Aplica superfície escura (theme-dark.json ou default #0F172A)
      --no-theme         Não injeta tema padrão
      --profile NAME     Usa perfil nomeado em ~/.config/vizctl/profiles/<NAME>/ ('default' = neutro)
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
	profile     string
	themePath   string
	noLint      bool
	noLeakCheck bool
	denyList    string
	hasDeny     bool
	allowHosts  []string
	help        bool
}

func darkThemeOverlay(profile string) map[string]any {
	raw := defaultThemeDarkJSON
	if p := tokens.ResolveConfigFile("theme-dark.json", "VIZCTL_THEME_DARK_FILE", profile); p != "" {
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

	var embeddedPaths []string
	if err := embedLocalData(spec, filepath.Dir(absSpecPath), &embeddedPaths); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if !opts.noLeakCheck && len(embeddedPaths) > 0 {
		if lcCode := runInProcessLeakCheck(embeddedPaths, opts, stdout, stderr); lcCode != 0 {
			return lcCode
		}
	}

	if !opts.noTheme {
		var themeRaw []byte
		if opts.themePath != "" {
			themeRaw, err = os.ReadFile(opts.themePath)
			if err != nil {
				fmt.Fprintf(stderr, "erro lendo tema: %v\n", err)
				return 1
			}
		} else if p := tokens.ResolveConfigFile("theme.json", "VIZCTL_THEME_FILE", opts.profile); p != "" {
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
			themeCfg = deepMerge(themeCfg, darkThemeOverlay(opts.profile))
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

	specBytes, err := json.Marshal(spec)
	if err != nil {
		fmt.Fprintf(stderr, "erro serializando spec preparada: %v\n", err)
		return 1
	}

	outFmt := vego.FormatSVG
	switch {
	case needSVG && needPNG:
		outFmt = vego.FormatBoth
	case needPNG:
		outFmt = vego.FormatPNG
	}

	ctx, cancel := context.WithTimeout(context.Background(), renderTimeout)
	defer cancel()

	rendered, err := vego.RenderVegaLite(
		ctx,
		specBytes,
		vego.WithFormat(outFmt),
		vego.WithScale(opts.scale),
		vego.WithFormatLocale(vego.PtBRFormat()),
		vego.WithTimeFormatLocale(vego.PtBRTimeFormat()),
		vego.WithFontsDir(fontsDir),
	)
	if err != nil {
		fmt.Fprintf(stderr, "erro renderizando gráfico: %v\n", err)
		return 1
	}
	for _, warn := range rendered.Warnings {
		fmt.Fprintln(stderr, warn)
	}

	type stagedOutput struct {
		targetPath string
		tmpPath    string
		cleanup    func()
		isSVG      bool
	}
	staged := make([]stagedOutput, 0, len(opts.outPaths))
	defer func() {
		for _, s := range staged {
			if s.cleanup != nil {
				s.cleanup()
			}
		}
	}()

	var svgOutputs []string
	for _, outPath := range opts.outPaths {
		var data []byte
		isSVG := strings.EqualFold(filepath.Ext(outPath), ".svg")
		if isSVG {
			data = rendered.SVG
		} else {
			data = rendered.PNG
		}
		tmpPath, cleanup, err := fileutil.StageFile(outPath, data)
		if err != nil {
			fmt.Fprintf(stderr, "erro escrevendo saída: %v\n", err)
			return 1
		}
		staged = append(staged, stagedOutput{targetPath: outPath, tmpPath: tmpPath, cleanup: cleanup, isSVG: isSVG})
		if isSVG {
			svgOutputs = append(svgOutputs, tmpPath)
		}
	}

	if !opts.noLeakCheck && len(svgOutputs) > 0 {
		if lcCode := runInProcessLeakCheck(svgOutputs, opts, stdout, stderr); lcCode != 0 {
			return lcCode
		}
	}

	for i := range staged {
		if err := fileutil.CommitFile(staged[i].tmpPath, staged[i].targetPath); err != nil {
			fmt.Fprintf(stderr, "erro escrevendo saída: %v\n", err)
			return 1
		}
		staged[i].cleanup = nil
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
	opts := options{scale: 2.0}
	var positional []string
	sc := cli.NewScanner(args)
	for sc.Next() {
		if !sc.IsFlag() {
			positional = append(positional, sc.Raw())
			continue
		}
		switch sc.Name() {
		case "-h", "--help":
			opts.help = true
			return opts, nil
		case "-o", "--out":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			if strings.TrimSpace(v) == "" {
				return options{}, errors.New("flag -o / --out não pode ser vazia")
			}
			opts.outPaths = append(opts.outPaths, v)
		case "--scale":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
				return options{}, fmt.Errorf("--scale inválido %q: esperado número positivo", v)
			}
			opts.scale = f
		case "--dark":
			b, err := sc.Bool()
			if err != nil {
				return options{}, err
			}
			opts.dark = b
		case "--no-theme":
			b, err := sc.Bool()
			if err != nil {
				return options{}, err
			}
			opts.noTheme = b
		case "--profile":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			opts.profile = v
		case "--theme":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			opts.themePath = v
		case "--no-lint":
			b, err := sc.Bool()
			if err != nil {
				return options{}, err
			}
			opts.noLint = b
		case "--no-leak-check":
			b, err := sc.Bool()
			if err != nil {
				return options{}, err
			}
			opts.noLeakCheck = b
		case "--deny-list":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			opts.denyList, opts.hasDeny = v, true
		case "--allow-host":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			opts.allowHosts = append(opts.allowHosts, v)
		default:
			return options{}, fmt.Errorf("flag desconhecida: %s", sc.Name())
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

func embedLocalData(node map[string]any, baseDir string, embeddedPaths *[]string) error {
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
			if err := embedLocalData(sub, baseDir, embeddedPaths); err != nil {
				return err
			}
		}
	}
	if sub, ok := node["spec"].(map[string]any); ok {
		if err := embedLocalData(sub, baseDir, embeddedPaths); err != nil {
			return err
		}
	}

	dataMap, ok := node["data"].(map[string]any)
	if !ok {
		return nil
	}
	rawURL, _ := dataMap["url"].(string)
	if rawURL == "" || strings.Contains(rawURL, "://") || strings.HasPrefix(rawURL, "//") {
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
	if embeddedPaths != nil {
		*embeddedPaths = append(*embeddedPaths, resolved)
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
