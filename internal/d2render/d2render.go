// Package d2render lints, leak-checks, and renders D2 architecture diagrams to
// SVG and/or PNG (plus an optional <= 700px 1x PNG preview) in a single command.
package d2render

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/alexrios/vizctl/internal/d2lint"
	"github.com/alexrios/vizctl/internal/leakcheck"
)

const (
	defaultTimeoutMS = 30_000
	minTimeoutMS     = 1
	maxTimeoutMS     = 600_000
	previewMaxWidth  = 700
)

const usageText = `Uso:
  vizctl render-d2 <diagram.d2> [flags]

Executa lint-d2 (D1..D7), leak-check e renderização D2 em SVG/PNG (mais preview 1x opcional)
em uma única chamada.

Saídas (ao menos um -o/--out, --preview-1x ou --preview é obrigatório):
  -o, --out FILE         Arquivo de saída .svg ou .png (repetível)
      --preview-1x FILE  Gera preview PNG 1x (largura <= 700px) para inspeção VLM
      --preview          Atalho para --preview-1x <stem>-1x.png ao lado do primeiro -o (ou do .d2)

Flags do D2:
      --layout ENGINE    Motor de layout: tala, elk ou dagre (padrão: tala quando embutido no d2 ou via d2plugin-tala)
      --theme ID         ID do tema claro do D2
      --dark-theme ID    ID do tema escuro do D2
      --pad PX           Padding em pixels ao redor do diagrama
      --sketch           Renderiza em estilo rascunho à mão
      --scale FLOAT      Fator de escala (> 0) para o render D2
      --timeout MS       Tempo limite em milissegundos (padrão: 30000)

Gates de qualidade e segurança (ligados por padrão):
      --no-lint          Pula validação automática lint-d2 (D1..D7) antes do render
      --no-leak-check    Pula varredura automática leak-check no .d2 e nos SVGs gerados
      --deny-list FILE   Arquivo de termos proibidos para o leak-check (fora dos alvos)
      --allow-host HOST  Host adicional permitido no leak-check (repetível)
  -h, --help             Mostra esta ajuda

Códigos de saída: 0 sucesso, 1 falha de lint/leak/render, 2 erro de uso/leitura/d2 ausente/deny-list.
`

type options struct {
	inputPath string
	outPaths  []string

	preview1x    string
	hasPreview1x bool
	preview      bool

	layout       string
	hasLayout    bool
	theme        int
	hasTheme     bool
	darkTheme    int
	hasDarkTheme bool
	pad          int
	hasPad       bool
	sketch       bool
	scale        float64
	hasScale     bool
	timeoutMS    int

	noLint      bool
	noLeakCheck bool
	denyList    string
	hasDeny     bool
	allowHosts  []string

	help bool
}

type outputTarget struct {
	path string
	ext  string // ".svg" or ".png"
}

// Run executes the render-d2 CLI subcommand and returns its process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "render-d2: %v\n", err)
		return 2
	}
	if opts.help {
		fmt.Fprint(stdout, usageText)
		return 0
	}

	targets, previewPath, err := resolveOutputs(opts)
	if err != nil {
		fmt.Fprintf(stderr, "render-d2: %v\n", err)
		return 2
	}

	absInput, err := filepath.Abs(opts.inputPath)
	if err != nil {
		fmt.Fprintf(stderr, "render-d2: erro resolvendo caminho '%s': %v\n", opts.inputPath, err)
		return 2
	}
	if info, err := os.Stat(absInput); err != nil {
		fmt.Fprintf(stderr, "render-d2: cannot read '%s': %v\n", opts.inputPath, err)
		return 2
	} else if info.IsDir() {
		fmt.Fprintf(stderr, "render-d2: input path is a directory: %s\n", opts.inputPath)
		return 2
	}
	if _, err := os.ReadFile(absInput); err != nil {
		fmt.Fprintf(stderr, "render-d2: cannot read '%s': %v\n", opts.inputPath, err)
		return 2
	}

	allOutPaths := make([]string, 0, len(targets)+1)
	for _, t := range targets {
		allOutPaths = append(allOutPaths, t.path)
	}
	if previewPath != "" {
		allOutPaths = append(allOutPaths, previewPath)
	}

	if !opts.noLeakCheck && opts.hasDeny {
		if err := validateDenyList(opts.denyList, append([]string{opts.inputPath}, allOutPaths...)); err != nil {
			fmt.Fprintf(stderr, "leak_check: error: %v\n", err)
			return 2
		}
	}

	if !opts.noLint {
		if code := runInProcessLint(absInput, opts.inputPath, stderr); code != 0 {
			return code
		}
	}

	if !opts.noLeakCheck {
		if code := runInProcessLeakCheck([]string{opts.inputPath}, opts, stdout, stderr); code != 0 {
			return code
		}
	}

	d2Bin, err := exec.LookPath("d2")
	if err != nil {
		fmt.Fprintln(stderr, "render-d2: binário 'd2' não encontrado no PATH; instale o D2 (https://d2lang.com)")
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(opts.timeoutMS)*time.Millisecond)
	defer cancel()

	layout := opts.layout
	if !opts.hasLayout {
		if hasTalaLayout(ctx, d2Bin) {
			layout = "tala"
		}
	}

	var (
		svgOutputs []string
		pngSource  string
		written    []string
	)
	for _, t := range targets {
		if err := os.MkdirAll(filepath.Dir(t.path), 0o755); err != nil {
			fmt.Fprintf(stderr, "render-d2: erro criando diretório para '%s': %v\n", t.path, err)
			return 1
		}
		if err := invokeD2(ctx, d2Bin, absInput, t.path, layout, opts, opts.hasScale, opts.scale); err != nil {
			fmt.Fprintf(stderr, "render-d2: %v\n", err)
			return 1
		}
		written = append(written, t.path)
		if t.ext == ".svg" {
			svgOutputs = append(svgOutputs, t.path)
		} else if t.ext == ".png" && pngSource == "" {
			pngSource = t.path
		}
	}

	if previewPath != "" {
		if err := os.MkdirAll(filepath.Dir(previewPath), 0o755); err != nil {
			fmt.Fprintf(stderr, "render-d2: erro criando diretório para '%s': %v\n", previewPath, err)
			return 1
		}
		if err := writePreview1x(ctx, d2Bin, absInput, previewPath, pngSource, layout, opts); err != nil {
			fmt.Fprintf(stderr, "render-d2: erro gerando preview '%s': %v\n", previewPath, err)
			return 1
		}
		if !containsCleanPath(written, previewPath) {
			written = append(written, previewPath)
		}
	}

	if !opts.noLeakCheck && len(svgOutputs) > 0 {
		if code := runInProcessLeakCheck(svgOutputs, opts, stdout, stderr); code != 0 {
			return code
		}
	}

	for _, out := range written {
		fmt.Fprintf(stdout, "%s escrito\n", filepath.Clean(out))
	}
	return 0
}

func runInProcessLint(absInput, displayPath string, stderr io.Writer) int {
	var lintOut, lintErr bytes.Buffer
	code := d2lint.Run([]string{absInput}, &lintOut, &lintErr)
	if lintErr.Len() > 0 {
		_, _ = stderr.Write(lintErr.Bytes())
	}
	for line := range strings.SplitSeq(lintOut.String(), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if absInput != displayPath {
			trimmed = strings.ReplaceAll(trimmed, absInput, displayPath)
		}
		switch {
		case strings.HasPrefix(trimmed, "FALHA "):
			if code != 0 {
				fmt.Fprintf(stderr, "[FALHA] %s\n", strings.TrimPrefix(trimmed, "FALHA "))
			}
		case strings.HasPrefix(trimmed, "AVISO "):
			fmt.Fprintf(stderr, "[AVISO] %s\n", strings.TrimPrefix(trimmed, "AVISO "))
		case code != 0 && !strings.HasPrefix(trimmed, "OK "):
			fmt.Fprintln(stderr, trimmed)
		}
	}
	if code == 2 {
		return 2
	}
	if code != 0 {
		return 1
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

func validateDenyList(denyPath string, targets []string) error {
	if strings.TrimSpace(denyPath) == "" {
		return errors.New("--deny-list path cannot be empty")
	}
	denyInfo, err := os.Stat(denyPath)
	if err != nil {
		return fmt.Errorf("deny-list file not found: %s", denyPath)
	}
	if denyInfo.IsDir() {
		return fmt.Errorf("deny-list path is a directory: %s", denyPath)
	}
	denyAbs, err := filepath.Abs(denyPath)
	if err != nil {
		return err
	}
	denyReal := evalRealPath(denyAbs)

	for _, target := range targets {
		targetAbs, err := filepath.Abs(target)
		if err != nil {
			continue
		}
		targetReal := evalRealPath(targetAbs)
		targetInfo, statErr := os.Stat(target)
		if statErr == nil && targetInfo.IsDir() {
			if isWithinOrEqual(denyReal, targetReal) ||
				isWithinOrEqual(denyAbs, targetAbs) ||
				os.SameFile(denyInfo, targetInfo) {
				return fmt.Errorf(
					"deny-list '%s' resolves inside scanned target '%s'; keep the deny-list outside scanned paths so it never ships",
					denyPath, target,
				)
			}
			continue
		}
		if denyReal == targetReal ||
			filepath.Clean(denyAbs) == filepath.Clean(targetAbs) ||
			(statErr == nil && os.SameFile(denyInfo, targetInfo)) {
			return fmt.Errorf(
				"deny-list '%s' matches scanned file '%s'; keep the deny-list outside scanned paths so it never ships",
				denyPath, target,
			)
		}
	}
	return nil
}

func evalRealPath(absPath string) string {
	if resolved, err := filepath.EvalSymlinks(absPath); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(absPath)
}

func isWithinOrEqual(child, dir string) bool {
	child = filepath.Clean(child)
	dir = filepath.Clean(dir)
	if child == dir {
		return true
	}
	rel, err := filepath.Rel(dir, child)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func hasTalaLayout(ctx context.Context, d2Bin string) bool {
	if _, err := exec.LookPath("d2plugin-tala"); err == nil {
		return true
	}
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(probeCtx, d2Bin, "layout").Output()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(out)), "tala")
}

func invokeD2(ctx context.Context, d2Bin, inputPath, outPath, layout string, opts options, hasScale bool, scale float64) error {
	args := make([]string, 0, 14)
	if layout != "" {
		args = append(args, "--layout", layout)
	}
	if opts.hasTheme {
		args = append(args, "--theme", strconv.Itoa(opts.theme))
	}
	if opts.hasDarkTheme {
		args = append(args, "--dark-theme", strconv.Itoa(opts.darkTheme))
	}
	if opts.hasPad {
		args = append(args, "--pad", strconv.Itoa(opts.pad))
	}
	if opts.sketch {
		args = append(args, "--sketch")
	}
	if hasScale {
		args = append(args, "--scale", strconv.FormatFloat(scale, 'f', -1, 64))
	}
	timeoutSecs := max(1, (opts.timeoutMS+999)/1000)
	args = append(args, "--timeout", strconv.Itoa(timeoutSecs))
	args = append(args, inputPath, outPath)

	cmd := exec.CommandContext(ctx, d2Bin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("d2 excedeu o timeout de %dms", opts.timeoutMS)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			msg = cleanD2ErrorPaths(msg, inputPath)
			return fmt.Errorf("d2 falhou: %s", msg)
		}
		return fmt.Errorf("d2 falhou: %w", err)
	}
	if err := os.Chmod(outPath, 0o644); err != nil {
		return fmt.Errorf("ajustando permissões de '%s': %w", outPath, err)
	}
	return nil
}

func cleanD2ErrorPaths(msg, inputPath string) string {
	base := filepath.Base(inputPath)
	clean := filepath.Clean(inputPath)
	// d2 sometimes prints deeply traversed relative paths (e.g. ../../../../../tmp/.../a.d2)
	// in compiler errors; collapse them to the clean filename.
	msg = strings.ReplaceAll(msg, clean, base)
	for _, token := range strings.Fields(msg) {
		if strings.HasPrefix(token, "../") && strings.HasSuffix(strings.TrimRight(token, ":"), base) {
			trimmed := strings.TrimRight(token, ":")
			msg = strings.ReplaceAll(msg, trimmed, base)
		}
	}
	return msg
}

func writePreview1x(ctx context.Context, d2Bin, inputPath, previewPath, pngSource, layout string, opts options) error {
	srcPath := pngSource
	if srcPath == "" {
		// No primary PNG was produced; render directly at scale 1 into previewPath
		// and downscale in-place if wider than previewMaxWidth.
		if err := invokeD2(ctx, d2Bin, inputPath, previewPath, layout, opts, true, 1); err != nil {
			return err
		}
		srcPath = previewPath
	}

	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("decodificando dimensões PNG de '%s': %w", srcPath, err)
	}
	if cfg.Width <= previewMaxWidth {
		if filepath.Clean(srcPath) != filepath.Clean(previewPath) {
			if err := os.WriteFile(previewPath, raw, 0o644); err != nil {
				return err
			}
		}
		return os.Chmod(previewPath, 0o644)
	}

	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("decodificando PNG de '%s': %w", srcPath, err)
	}
	scaled := downscaleWidth(img, previewMaxWidth)

	var buf bytes.Buffer
	if err := png.Encode(&buf, scaled); err != nil {
		return fmt.Errorf("codificando preview PNG: %w", err)
	}
	if err := os.WriteFile(previewPath, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Chmod(previewPath, 0o644)
}

// downscaleWidth resamples img to targetWidth using box/area averaging so diagram
// lines and labels stay legible without external dependencies.
func downscaleWidth(src image.Image, targetWidth int) *image.NRGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= targetWidth || sw <= 0 || sh <= 0 {
		out := image.NewNRGBA(image.Rect(0, 0, sw, sh))
		for y := range sh {
			for x := range sw {
				out.Set(x, y, src.At(sb.Min.X+x, sb.Min.Y+y))
			}
		}
		return out
	}

	targetHeight := max(1, int(math.Round(float64(sh)*float64(targetWidth)/float64(sw))))
	dst := image.NewNRGBA(image.Rect(0, 0, targetWidth, targetHeight))

	xScale := float64(sw) / float64(targetWidth)
	yScale := float64(sh) / float64(targetHeight)

	for dy := range targetHeight {
		sy0 := float64(dy) * yScale
		sy1 := float64(dy+1) * yScale
		iy0 := int(math.Floor(sy0))
		iy1 := min(sh, int(math.Ceil(sy1)))

		for dx := range targetWidth {
			sx0 := float64(dx) * xScale
			sx1 := float64(dx+1) * xScale
			ix0 := int(math.Floor(sx0))
			ix1 := min(sw, int(math.Ceil(sx1)))

			var sumR, sumG, sumB, sumA, totalW float64
			for sy := iy0; sy < iy1; sy++ {
				wy := min(float64(sy+1), sy1) - max(float64(sy), sy0)
				if wy <= 0 {
					continue
				}
				for sx := ix0; sx < ix1; sx++ {
					wx := min(float64(sx+1), sx1) - max(float64(sx), sx0)
					if wx <= 0 {
						continue
					}
					w := wx * wy
					r, g, b, a := src.At(sb.Min.X+sx, sb.Min.Y+sy).RGBA()
					// RGBA() returns alpha-premultiplied 16-bit values.
					sumR += float64(r) * w
					sumG += float64(g) * w
					sumB += float64(b) * w
					sumA += float64(a) * w
					totalW += w
				}
			}

			if totalW <= 0 || sumA <= 0 {
				dst.SetNRGBA(dx, dy, color.NRGBA{})
				continue
			}
			avgA := sumA / totalW
			dst.SetNRGBA(dx, dy, color.NRGBA{
				R: clampByte((sumR / totalW) * 65535.0 / avgA / 257.0),
				G: clampByte((sumG / totalW) * 65535.0 / avgA / 257.0),
				B: clampByte((sumB / totalW) * 65535.0 / avgA / 257.0),
				A: clampByte(avgA / 257.0),
			})
		}
	}
	return dst
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func containsCleanPath(paths []string, target string) bool {
	ct := filepath.Clean(target)
	for _, p := range paths {
		if filepath.Clean(p) == ct {
			return true
		}
	}
	return false
}

func resolveOutputs(opts options) ([]outputTarget, string, error) {
	targets := make([]outputTarget, 0, len(opts.outPaths))
	for _, p := range opts.outPaths {
		ext := strings.ToLower(filepath.Ext(p))
		if ext != ".svg" && ext != ".png" {
			return nil, "", fmt.Errorf("saída %q precisa terminar em .svg ou .png", p)
		}
		targets = append(targets, outputTarget{path: p, ext: ext})
	}

	var previewPath string
	switch {
	case opts.hasPreview1x:
		if strings.ToLower(filepath.Ext(opts.preview1x)) != ".png" {
			return nil, "", fmt.Errorf("--preview-1x %q precisa terminar em .png", opts.preview1x)
		}
		previewPath = opts.preview1x
	case opts.preview:
		base := opts.inputPath
		if len(targets) > 0 {
			base = targets[0].path
		}
		ext := filepath.Ext(base)
		stem := strings.TrimSuffix(base, ext)
		previewPath = stem + "-1x.png"
	}

	if len(targets) == 0 && previewPath == "" {
		return nil, "", errors.New("informe ao menos um -o/--out, --preview-1x ou --preview")
	}
	return targets, previewPath, nil
}

func parseArgs(args []string) (options, error) {
	opts := options{
		timeoutMS: defaultTimeoutMS,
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
		case "--preview-1x":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			if strings.TrimSpace(v) == "" {
				return options{}, errors.New("flag --preview-1x não pode ser vazia")
			}
			opts.preview1x = v
			opts.hasPreview1x = true
		case "--preview":
			b, err := parseBool()
			if err != nil {
				return options{}, err
			}
			opts.preview = b
		case "--layout":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			switch v {
			case "tala", "elk", "dagre":
				opts.layout = v
				opts.hasLayout = true
			default:
				return options{}, fmt.Errorf("--layout inválido %q: esperado tala, elk ou dagre", v)
			}
		case "--theme":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			id, err := strconv.Atoi(v)
			if err != nil {
				return options{}, fmt.Errorf("--theme inválido %q: esperado inteiro", v)
			}
			opts.theme = id
			opts.hasTheme = true
		case "--dark-theme":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			id, err := strconv.Atoi(v)
			if err != nil {
				return options{}, fmt.Errorf("--dark-theme inválido %q: esperado inteiro", v)
			}
			opts.darkTheme = id
			opts.hasDarkTheme = true
		case "--pad":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			p, err := strconv.Atoi(v)
			if err != nil || p < 0 {
				return options{}, fmt.Errorf("--pad inválido %q: esperado inteiro >= 0", v)
			}
			opts.pad = p
			opts.hasPad = true
		case "--sketch":
			b, err := parseBool()
			if err != nil {
				return options{}, err
			}
			opts.sketch = b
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
			opts.hasScale = true
		case "--timeout":
			v, err := nextVal()
			if err != nil {
				return options{}, err
			}
			ms, err := strconv.Atoi(v)
			if err != nil || ms < minTimeoutMS || ms > maxTimeoutMS {
				return options{}, fmt.Errorf("--timeout inválido %q: esperado %d..%d ms", v, minTimeoutMS, maxTimeoutMS)
			}
			opts.timeoutMS = ms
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
		return options{}, errors.New("uso: vizctl render-d2 <diagram.d2> [-o <out.svg|out.png> ...] [--preview-1x <file.png>|--preview] [flags]")
	}
	if len(positional) > 1 {
		return options{}, fmt.Errorf("argumentos posicionais extras: %v", positional[1:])
	}
	opts.inputPath = positional[0]
	return opts, nil
}
