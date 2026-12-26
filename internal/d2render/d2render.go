// Package d2render lints, leak-checks, and renders D2 architecture diagrams to
// SVG and/or PNG (plus an optional <= 700px 1x PNG preview) in a single command
// using the embedded pure-Go github.com/d2lang/d2 library (tala, elk, dagre).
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
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alexrios/vizctl/internal/cli"
	"github.com/alexrios/vizctl/internal/d2lint"
	"github.com/alexrios/vizctl/internal/fileutil"
	"github.com/alexrios/vizctl/internal/leakcheck"
	"github.com/d2lang/d2/d2graph"
	"github.com/d2lang/d2/d2layouts/d2dagrelayout"
	"github.com/d2lang/d2/d2layouts/d2elklayout"
	"github.com/d2lang/d2/d2layouts/d2talalayout"
	"github.com/d2lang/d2/d2lib"
	"github.com/d2lang/d2/d2renderers/d2fonts"
	"github.com/d2lang/d2/d2renderers/d2raster"
	"github.com/d2lang/d2/d2renderers/d2scenebuild"
	"github.com/d2lang/d2/d2renderers/d2svg"
	"github.com/d2lang/d2/d2renderers/d2svgimport"
	"github.com/d2lang/d2/d2target"
	"github.com/d2lang/d2/d2themes"
	"github.com/d2lang/d2/d2themes/d2themescatalog"
	"github.com/d2lang/d2/lib/imageasset"
	"github.com/d2lang/d2/lib/imgbundler"
	d2log "github.com/d2lang/d2/lib/log"
	d2png "github.com/d2lang/d2/lib/png"
	"github.com/d2lang/d2/lib/simplelog"
	"github.com/d2lang/d2/lib/textmeasure"
	d2version "github.com/d2lang/d2/lib/version"
)

const (
	defaultTimeoutMS = 30_000
	minTimeoutMS     = 1
	maxTimeoutMS     = 600_000
	previewMaxWidth  = 700

	// Production resource ceilings mirroring d2cli/raster.go.
	rasterMaxDimension                = 32_768
	rasterMaxPixels             int64 = 64 * 1024 * 1024
	rasterMaxNodes                    = 1_000_000
	rasterMaxDepth                    = 1_024
	rasterMaxPathCommands             = 10_000_000
	rasterMaxTextRunesPerRun          = 100_000
	fontAssetReserve                  = 64
	fontAssetByteReserve        int64 = 64 * 1024 * 1024
	rasterMaxFontFacesPerText         = fontAssetReserve
	rasterMaxTextCoverageChecks int64 = 10_000_000
	rasterMaxTextShapingRuns          = 100_000
	rasterMaxAnimationTracks          = 1_000_000
	rasterMaxAnimationKeyframes       = 10_000_000
	rasterMaxOffscreenBytes     int64 = 512 * 1024 * 1024
	rasterMaxEvenOddClipWork    int64 = 250_000_000
	rasterMaxScanlineWork       int64 = 4_000_000_000

	rasterMaxAssets           = 4_096
	rasterMaxAssetBytes int64 = 512 * 1024 * 1024
	rasterMaxDecoded    int64 = 512 * 1024 * 1024

	fontMaxCoverageChecks      int64 = 50_000_000
	fontSearchDirectoryEntries       = 20_000
	fontSearchFiles                  = 4_096
	fontSearchFaces                  = 8_192
	fontSearchCoverageChecks         = 10_000_000
	fontSearchFileBytes        int64 = 32 * 1024 * 1024
	fontSearchScannedBytes     int64 = 256 * 1024 * 1024
	fontSearchResolvedBytes    int64 = 2 * fontAssetByteReserve
	fontBundledCopyBytes       int64 = 8 * 1024 * 1024
	fontBundledResolvedBytes         = fontBundledCopyBytes + fontSearchResolvedBytes

	imageAssetMaxBytes                  int64 = 32 * 1024 * 1024
	imageAssetMaxCount                        = rasterMaxAssets - fontAssetReserve
	imageAssetMaxCumulativeEncodedBytes int64 = rasterMaxAssetBytes - fontAssetByteReserve
	imageAssetMaxCumulativeDecodedBytes int64 = rasterMaxDecoded

	rasterMaxLinkRegions     = 4_096
	rasterMaxLinkStringBytes = 1 * 1024 * 1024

	svgMaxBytes                        = 64 * 1024
	svgMaxDepth                        = 32
	svgMaxElements                     = 256
	svgMaxAttributes                   = 512
	svgMaxAttributeBytes               = 64 * 1024
	svgMaxPathCommands                 = 4_096
	svgMaxTransformFunctions           = 128
	svgMaxUseDepth                     = 8
	svgMaxResources                    = 64
	svgDocumentMaxSourceBytes          = 1 * 1024 * 1024
	svgDocumentMaxElements             = 4_096
	svgDocumentMaxAttributes           = 8_192
	svgDocumentMaxAttributeBytes       = 1 * 1024 * 1024
	svgDocumentMaxPathCommands         = 65_536
	svgDocumentMaxTransformFunctions   = 2_048
	svgDocumentMaxDeclaredResources    = 1_024
	svgDocumentMaxExpandedUseInstances = 1_024
)

func init() {
	if v := D2Version(); v != "" && v != "embedded" {
		d2version.Version = v
	}
}

// D2Version returns the module version of github.com/d2lang/d2 from
// runtime/debug.ReadBuildInfo(), falling back to "embedded" when build info is
// unavailable.
func D2Version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info == nil {
		return "embedded"
	}
	for _, dep := range info.Deps {
		if dep == nil || dep.Path != "github.com/d2lang/d2" {
			continue
		}
		v := dep.Version
		if dep.Replace != nil && dep.Replace.Version != "" {
			v = dep.Replace.Version
		}
		if v != "" && v != "(devel)" {
			return v
		}
	}
	return "embedded"
}

const usageText = `Uso:
  vizctl render-d2 <diagram.d2> [flags]

Executa lint-d2 (D1, D2, D4..D7, D9), leak-check e renderização D2 offline (em Go puro,
sem binário externo d2) em SVG/PNG (mais preview 1x opcional) em uma única chamada.

Saídas (ao menos um -o/--out, --preview-1x ou --preview é obrigatório):
  -o, --out FILE         Arquivo de saída .svg ou .png (repetível)
      --preview-1x FILE  Gera preview PNG 1x (largura <= 700px) para inspeção VLM
      --preview          Atalho para --preview-1x <stem>-1x.png ao lado do primeiro -o (ou do .d2)

Flags do D2:
      --layout ENGINE    Motor de layout: tala, elk ou dagre (padrão: tala)
      --theme ID         ID do tema claro do D2
      --dark-theme ID    ID do tema escuro do D2
      --pad PX           Padding em pixels ao redor do diagrama
      --sketch           Renderiza em estilo rascunho à mão
      --scale FLOAT      Fator de escala (> 0) para o render D2
      --timeout MS       Tempo limite em milissegundos (padrão: 30000)

Gates de qualidade e segurança (ligados por padrão):
      --no-lint          Pula validação automática lint-d2 (D1, D2, D4..D7, D9) antes do render
      --no-leak-check    Pula varredura automática leak-check no .d2 e nos SVGs gerados
      --deny-list FILE   Arquivo de termos proibidos para o leak-check (fora dos alvos)
      --allow-host HOST  Host adicional permitido no leak-check (repetível)
  -h, --help             Mostra esta ajuda

Códigos de saída: 0 sucesso, 1 falha de lint/leak/render, 2 erro de uso/leitura/deny-list.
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
	hasSketch    bool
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

type offlineRoundTripper struct{}

func (offlineRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return nil, fmt.Errorf("offline mode: remote image fetch blocked (%s)", req.URL.Redacted())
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
	srcBytes, err := os.ReadFile(absInput)
	if err != nil {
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

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(opts.timeoutMS)*time.Millisecond)
	defer cancel()
	ctx = d2log.With(ctx, slog.New(slog.DiscardHandler))

	layout := opts.layout
	if !opts.hasLayout {
		layout = "tala"
	}

	diagram, baseRenderOpts, err := compileDiagram(ctx, absInput, srcBytes, layout, opts)
	if err != nil {
		fmt.Fprintf(stderr, "render-d2: %v\n", err)
		return 1
	}

	type stagedOutput struct {
		targetPath string
		tmpPath    string
		cleanup    func()
	}
	var (
		staged     []stagedOutput
		svgOutputs []string
		written    []string
		cachedSVG  []byte
		cachedPNG  []byte
		primaryImg *image.NRGBA
	)
	defer func() {
		for _, s := range staged {
			if s.cleanup != nil {
				s.cleanup()
			}
		}
	}()

	stage := func(targetPath string, data []byte) (string, error) {
		tmpPath, cleanup, err := fileutil.StageFile(targetPath, data)
		if err != nil {
			return "", err
		}
		staged = append(staged, stagedOutput{targetPath: targetPath, tmpPath: tmpPath, cleanup: cleanup})
		return tmpPath, nil
	}

	for _, t := range targets {
		switch t.ext {
		case ".svg":
			if cachedSVG == nil {
				cachedSVG, err = renderSVGBytes(ctx, absInput, diagram, baseRenderOpts, opts)
				if err != nil {
					fmt.Fprintf(stderr, "render-d2: %v\n", formatD2Error(ctx, err, absInput, opts.timeoutMS))
					return 1
				}
			}
			tmpPath, err := stage(t.path, cachedSVG)
			if err != nil {
				fmt.Fprintf(stderr, "render-d2: %v\n", err)
				return 1
			}
			svgOutputs = append(svgOutputs, tmpPath)
		case ".png":
			if cachedPNG == nil {
				scale := 1.0
				if opts.hasScale {
					scale = opts.scale
				}
				primaryImg, err = renderPNGFrame(ctx, absInput, diagram, baseRenderOpts, scale)
				if err != nil {
					fmt.Fprintf(stderr, "render-d2: %v\n", formatD2Error(ctx, err, absInput, opts.timeoutMS))
					return 1
				}
				cachedPNG, err = encodePNGWithExif(primaryImg)
				if err != nil {
					fmt.Fprintf(stderr, "render-d2: %v\n", err)
					return 1
				}
			}
			if _, err := stage(t.path, cachedPNG); err != nil {
				fmt.Fprintf(stderr, "render-d2: %v\n", err)
				return 1
			}
		}
		written = append(written, t.path)
	}

	if previewPath != "" {
		previewBytes, err := renderPreview1xBytes(ctx, absInput, diagram, baseRenderOpts, primaryImg, cachedPNG, opts.timeoutMS)
		if err != nil {
			fmt.Fprintf(stderr, "render-d2: erro gerando preview '%s': %v\n", previewPath, err)
			return 1
		}
		if _, err := stage(previewPath, previewBytes); err != nil {
			fmt.Fprintf(stderr, "render-d2: erro gerando preview '%s': %v\n", previewPath, err)
			return 1
		}
		if !containsCleanPath(written, previewPath) {
			written = append(written, previewPath)
		}
	}

	if !opts.noLeakCheck {
		if len(svgOutputs) == 0 {
			if cachedSVG == nil {
				cachedSVG, err = renderSVGBytes(ctx, absInput, diagram, baseRenderOpts, opts)
				if err != nil {
					fmt.Fprintf(stderr, "render-d2: %v\n", formatD2Error(ctx, err, absInput, opts.timeoutMS))
					return 1
				}
			}
			tmpFile, err := os.CreateTemp("", "vizctl-d2-scan-*.svg")
			if err != nil {
				fmt.Fprintf(stderr, "render-d2: %v\n", err)
				return 1
			}
			tmpSVG := tmpFile.Name()
			defer func() { _ = os.Remove(tmpSVG) }()
			if _, err := tmpFile.Write(cachedSVG); err != nil {
				_ = tmpFile.Close()
				fmt.Fprintf(stderr, "render-d2: %v\n", err)
				return 1
			}
			if err := tmpFile.Close(); err != nil {
				fmt.Fprintf(stderr, "render-d2: %v\n", err)
				return 1
			}
			svgOutputs = append(svgOutputs, tmpSVG)
		}
		if code := runInProcessLeakCheck(svgOutputs, opts, stdout, stderr); code != 0 {
			return code
		}
	}

	for i := range staged {
		if err := fileutil.CommitFile(staged[i].tmpPath, staged[i].targetPath); err != nil {
			fmt.Fprintf(stderr, "render-d2: %v\n", err)
			return 1
		}
		staged[i].cleanup = nil
	}

	for _, out := range written {
		fmt.Fprintf(stdout, "%s escrito\n", filepath.Clean(out))
	}
	return 0
}

func compileDiagram(ctx context.Context, absInput string, srcBytes []byte, layout string, opts options) (*d2target.Diagram, d2svg.RenderOpts, error) {
	var renderOpts d2svg.RenderOpts
	if opts.hasTheme {
		id := int64(opts.theme)
		if d2themescatalog.Find(id) == (d2themes.Theme{}) {
			return nil, renderOpts, fmt.Errorf("d2 falhou: tema %d não encontrado", id)
		}
		renderOpts.ThemeID = &id
	}
	if opts.hasDarkTheme {
		id := int64(opts.darkTheme)
		if d2themescatalog.Find(id) == (d2themes.Theme{}) {
			return nil, renderOpts, fmt.Errorf("d2 falhou: tema escuro %d não encontrado", id)
		}
		renderOpts.DarkThemeID = &id
	}
	if opts.hasPad {
		pad := int64(opts.pad)
		renderOpts.Pad = &pad
	}
	if opts.hasSketch {
		sketch := opts.sketch
		renderOpts.Sketch = &sketch
	}

	ruler, err := textmeasure.NewRuler()
	if err != nil {
		return nil, renderOpts, fmt.Errorf("d2 falhou: inicializando medidor de texto: %w", err)
	}

	layoutCopy := layout
	compileOpts := &d2lib.CompileOptions{
		Ruler:          ruler,
		InputPath:      absInput,
		Layout:         &layoutCopy,
		LayoutResolver: buildLayoutResolver(),
		RouterResolver: buildRouterResolver(),
		LayoutReuse:    true,
		// FS is nil so d2ir resolves relative imports (including ../shared.d2)
		// against filepath.Dir(absInput) on disk, matching d2 CLI semantics.
	}

	diagram, _, err := d2lib.Compile(ctx, string(srcBytes), compileOpts, &renderOpts)
	if err != nil {
		return nil, renderOpts, formatD2Error(ctx, err, absInput, opts.timeoutMS)
	}
	return diagram, renderOpts, nil
}

func buildLayoutResolver() func(engine string) (d2graph.LayoutGraph, error) {
	return func(engine string) (d2graph.LayoutGraph, error) {
		switch engine {
		case "tala":
			return func(ctx context.Context, g *d2graph.Graph) error {
				opts := d2talalayout.DefaultOptions()
				opts.Seeds = slices.Clone(opts.Seeds)
				return d2talalayout.Layout(ctx, g, &opts)
			}, nil
		case "elk":
			return func(ctx context.Context, g *d2graph.Graph) error {
				return d2elklayout.Layout(ctx, g, nil)
			}, nil
		case "dagre":
			return func(ctx context.Context, g *d2graph.Graph) error {
				return d2dagrelayout.Layout(ctx, g, nil)
			}, nil
		default:
			return nil, fmt.Errorf("layout engine desconhecido %q: esperado tala, elk ou dagre", engine)
		}
	}
}

func buildRouterResolver() func(engine string) (d2graph.RouteEdges, error) {
	return func(engine string) (d2graph.RouteEdges, error) {
		if engine == "tala" {
			return d2talalayout.RouteEdges, nil
		}
		return nil, nil
	}
}

func renderSVGBytes(ctx context.Context, absInput string, diagram *d2target.Diagram, baseOpts d2svg.RenderOpts, opts options) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	svgOpts := baseOpts
	if opts.hasScale {
		s := opts.scale
		svgOpts.Scale = &s
	} else {
		svgOpts.Scale = nil
	}
	svgBytes, err := d2svg.Render(diagram, &svgOpts)
	if err != nil {
		return nil, err
	}
	svgBytes, err = imgbundler.BundleLocal(ctx, simplelog.Make(nil, nil, nil), absInput, svgBytes, false)
	if err != nil {
		return nil, err
	}
	if len(svgBytes) > 0 && svgBytes[len(svgBytes)-1] != '\n' {
		svgBytes = append(svgBytes, '\n')
	}
	return svgBytes, nil
}

func renderPNGFrame(ctx context.Context, absInput string, diagram *d2target.Diagram, baseOpts d2svg.RenderOpts, scale float64) (*image.NRGBA, error) {
	if diagram == nil {
		return nil, errors.New("diagrama nulo")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	assetOpts, err := newOfflineAssetOptions(absInput)
	if err != nil {
		return nil, err
	}
	fontOpts, err := newFontFallbackOptions()
	if err != nil {
		return nil, err
	}

	// Render root board cleanly even if the source declares layers/scenarios/steps.
	board := *diagram
	board.Layers = nil
	board.Scenarios = nil
	board.Steps = nil

	sketch := baseOpts.Sketch != nil && *baseOpts.Sketch
	scaleCopy := scale
	doc, err := d2scenebuild.Build(ctx, &board, d2scenebuild.Options{
		Pad:             baseOpts.Pad,
		Scale:           &scaleCopy,
		Center:          baseOpts.Center,
		ThemeID:         baseOpts.ThemeID,
		ThemeOverrides:  baseOpts.ThemeOverrides,
		MaxNodes:        rasterMaxNodes,
		MaxPathCommands: rasterMaxPathCommands,
		Sketch:          sketch,
		SketchBudget: d2scenebuild.SketchBudget{
			MaxOperationSets: rasterMaxNodes,
			MaxOperations:    rasterMaxPathCommands,
			MaxPathCommands:  rasterMaxPathCommands,
		},
		Assets: assetOpts,
		Fonts:  fontOpts,
		LinkBudget: d2scenebuild.LinkBudget{
			MaxRegions:     rasterMaxLinkRegions,
			MaxStringBytes: rasterMaxLinkStringBytes,
		},
		Appendix: true,
	})
	if err != nil {
		return nil, err
	}

	frameOpts := d2raster.FrameOptions{
		Scale:                 d2png.SCALE,
		Background:            color.White,
		MaxWidth:              rasterMaxDimension,
		MaxHeight:             rasterMaxDimension,
		MaxPixels:             rasterMaxPixels,
		MaxNodes:              rasterMaxNodes,
		MaxDepth:              rasterMaxDepth,
		MaxPathCommands:       rasterMaxPathCommands,
		MaxTextRunesPerRun:    rasterMaxTextRunesPerRun,
		MaxFontFacesPerText:   rasterMaxFontFacesPerText,
		MaxTextCoverageChecks: rasterMaxTextCoverageChecks,
		MaxTextShapingRuns:    rasterMaxTextShapingRuns,
		MaxAnimationTracks:    rasterMaxAnimationTracks,
		MaxAnimationKeyframes: rasterMaxAnimationKeyframes,
		MaxAssets:             rasterMaxAssets,
		MaxAssetBytes:         rasterMaxAssetBytes,
		MaxDecodedAssetBytes:  rasterMaxDecoded,
		MaxImportDepth:        rasterMaxDepth,
		MaxOffscreenBytes:     rasterMaxOffscreenBytes,
		MaxEvenOddClipWork:    rasterMaxEvenOddClipWork,
		MaxScanlineWork:       rasterMaxScanlineWork,
	}
	return d2raster.Render(ctx, doc, frameOpts)
}

func newOfflineAssetOptions(absInput string) (*d2scenebuild.AssetOptions, error) {
	baseDir := ""
	if absInput != "" {
		baseDir = filepath.Dir(absInput)
	}
	resolver, err := imageasset.New(imageasset.Options{
		BaseDir: baseDir,
		HTTPClient: &http.Client{
			Transport: offlineRoundTripper{},
		},
		Limits: imageasset.Limits{
			MaxFetchedBytes:           min(imageAssetMaxBytes, imageAssetMaxCumulativeEncodedBytes),
			MaxEncodedBytes:           min(imageAssetMaxBytes, imageAssetMaxCumulativeEncodedBytes),
			MaxDecompressedBytes:      min(imageAssetMaxBytes, imageAssetMaxCumulativeEncodedBytes),
			MaxSVGBytes:               svgMaxBytes,
			MaxDecodedWidth:           rasterMaxDimension,
			MaxDecodedHeight:          rasterMaxDimension,
			MaxDecodedPixels:          rasterMaxPixels,
			MaxAssets:                 imageAssetMaxCount,
			MaxCumulativeEncodedBytes: imageAssetMaxCumulativeEncodedBytes,
			MaxCumulativeDecodedBytes: imageAssetMaxCumulativeDecodedBytes,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("inicializando resolver de imagens: %w", err)
	}
	return &d2scenebuild.AssetOptions{
		Resolver: resolver,
		SVGImportLimits: d2svgimport.Limits{
			MaxBytes:              svgMaxBytes,
			MaxDepth:              svgMaxDepth,
			MaxElements:           svgMaxElements,
			MaxAttributes:         svgMaxAttributes,
			MaxAttributeBytes:     svgMaxAttributeBytes,
			MaxPathCommands:       svgMaxPathCommands,
			MaxTransformFunctions: svgMaxTransformFunctions,
			MaxUseDepth:           svgMaxUseDepth,
			MaxResources:          svgMaxResources,
		},
		SVGImportBudget: d2scenebuild.SVGImportBudget{
			MaxSourceBytes:          svgDocumentMaxSourceBytes,
			MaxElements:             svgDocumentMaxElements,
			MaxAttributes:           svgDocumentMaxAttributes,
			MaxAttributeBytes:       svgDocumentMaxAttributeBytes,
			MaxPathCommands:         svgDocumentMaxPathCommands,
			MaxTransformFunctions:   svgDocumentMaxTransformFunctions,
			MaxDeclaredResources:    svgDocumentMaxDeclaredResources,
			MaxExpandedUseInstances: svgDocumentMaxExpandedUseInstances,
		},
	}, nil
}

func newFontFallbackOptions() (*d2scenebuild.FontFallbackOptions, error) {
	systemFontResolver, err := d2fonts.NewSystemFallbackResolver(d2fonts.SystemFallbackLimits{
		MaxDirectoryEntries: fontSearchDirectoryEntries,
		MaxFiles:            fontSearchFiles,
		MaxFaces:            fontSearchFaces,
		MaxRequestedRunes:   rasterMaxTextRunesPerRun,
		MaxCoverageChecks:   fontSearchCoverageChecks,
		MaxFileBytes:        fontSearchFileBytes,
		MaxScannedBytes:     fontSearchScannedBytes,
		MaxResolvedBytes:    fontSearchResolvedBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("inicializando resolver de fontes do sistema: %w", err)
	}
	fontResolver, err := d2fonts.NewBundledFallbackResolver(systemFontResolver, d2fonts.BundledFallbackLimits{
		MaxRequestedRunes: rasterMaxTextRunesPerRun,
		MaxBundledBytes:   fontBundledCopyBytes,
		MaxResolvedBytes:  fontBundledResolvedBytes,
	})
	if err != nil {
		return nil, fmt.Errorf("inicializando resolver de fontes embutidas: %w", err)
	}
	return &d2scenebuild.FontFallbackOptions{
		Resolver:            fontResolver,
		MaxAssets:           fontAssetReserve,
		MaxBytes:            fontAssetByteReserve,
		MaxRunesPerText:     rasterMaxTextRunesPerRun,
		MaxTotalRunes:       rasterMaxPathCommands,
		MaxCoverageChecks:   fontMaxCoverageChecks,
		MaxFontFacesPerText: rasterMaxFontFacesPerText,
		MaxShapingRuns:      rasterMaxTextShapingRuns,
		MaxShapedGlyphs:     rasterMaxPathCommands,
	}, nil
}

func encodePNGWithExif(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("codificando PNG: %w", err)
	}
	out, err := d2png.AddExifInPlace(buf.Bytes())
	if err != nil {
		return buf.Bytes(), nil
	}
	return out, nil
}

func formatD2Error(ctx context.Context, err error, inputPath string, timeoutMS int) error {
	if errors.Is(err, context.DeadlineExceeded) || ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("d2 excedeu o timeout de %dms", timeoutMS)
	}
	msg := strings.TrimSpace(err.Error())
	if msg != "" {
		msg = cleanD2ErrorPaths(msg, inputPath)
		return fmt.Errorf("d2 falhou: %s", msg)
	}
	return fmt.Errorf("d2 falhou: %w", err)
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

func cleanD2ErrorPaths(msg, inputPath string) string {
	base := filepath.Base(inputPath)
	clean := filepath.Clean(inputPath)
	// Collapse absolute or deeply traversed relative input paths in compiler
	// diagnostics to the clean filename.
	msg = strings.ReplaceAll(msg, clean, base)
	for _, token := range strings.Fields(msg) {
		if strings.HasPrefix(token, "../") && strings.HasSuffix(strings.TrimRight(token, ":"), base) {
			trimmed := strings.TrimRight(token, ":")
			msg = strings.ReplaceAll(msg, trimmed, base)
		}
	}
	return msg
}

func renderPreview1xBytes(
	ctx context.Context,
	absInput string,
	diagram *d2target.Diagram,
	baseOpts d2svg.RenderOpts,
	primaryImg *image.NRGBA,
	primaryPNGBytes []byte,
	timeoutMS int,
) ([]byte, error) {
	img := primaryImg
	if img == nil {
		var err error
		img, err = renderPNGFrame(ctx, absInput, diagram, baseOpts, 1.0)
		if err != nil {
			return nil, formatD2Error(ctx, err, absInput, timeoutMS)
		}
	}

	if img.Bounds().Dx() <= previewMaxWidth {
		if primaryImg != nil && len(primaryPNGBytes) > 0 {
			return primaryPNGBytes, nil
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, fmt.Errorf("codificando preview PNG: %w", err)
		}
		return buf.Bytes(), nil
	}

	scaled := downscaleWidth(img, previewMaxWidth)
	var buf bytes.Buffer
	if err := png.Encode(&buf, scaled); err != nil {
		return nil, fmt.Errorf("codificando preview PNG: %w", err)
	}
	return buf.Bytes(), nil
}

func downscaleWidth(src image.Image, targetWidth int) *image.NRGBA {
	return fileutil.DownscaleWidth(src, targetWidth)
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
		case "--preview-1x":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			if strings.TrimSpace(v) == "" {
				return options{}, errors.New("flag --preview-1x não pode ser vazia")
			}
			opts.preview1x, opts.hasPreview1x = v, true
		case "--preview":
			b, err := sc.Bool()
			if err != nil {
				return options{}, err
			}
			opts.preview = b
		case "--layout":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			switch v {
			case "tala", "elk", "dagre":
				opts.layout, opts.hasLayout = v, true
			default:
				return options{}, fmt.Errorf("--layout inválido %q: esperado tala, elk ou dagre", v)
			}
		case "--theme":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			id, err := strconv.Atoi(v)
			if err != nil {
				return options{}, fmt.Errorf("--theme inválido %q: esperado inteiro", v)
			}
			opts.theme, opts.hasTheme = id, true
		case "--dark-theme":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			id, err := strconv.Atoi(v)
			if err != nil {
				return options{}, fmt.Errorf("--dark-theme inválido %q: esperado inteiro", v)
			}
			opts.darkTheme, opts.hasDarkTheme = id, true
		case "--pad":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			p, err := strconv.Atoi(v)
			if err != nil || p < 0 {
				return options{}, fmt.Errorf("--pad inválido %q: esperado inteiro >= 0", v)
			}
			opts.pad, opts.hasPad = p, true
		case "--sketch":
			b, err := sc.Bool()
			if err != nil {
				return options{}, err
			}
			opts.sketch, opts.hasSketch = b, true
		case "--scale":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
				return options{}, fmt.Errorf("--scale inválido %q: esperado número positivo", v)
			}
			opts.scale, opts.hasScale = f, true
		case "--timeout":
			v, err := sc.Value()
			if err != nil {
				return options{}, err
			}
			ms, err := strconv.Atoi(v)
			if err != nil || ms < minTimeoutMS || ms > maxTimeoutMS {
				return options{}, fmt.Errorf("--timeout inválido %q: esperado %d..%d ms", v, minTimeoutMS, maxTimeoutMS)
			}
			opts.timeoutMS = ms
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
		return options{}, errors.New("uso: vizctl render-d2 <diagram.d2> [-o <out.svg|out.png> ...] [--preview-1x <file.png>|--preview] [flags]")
	}
	if len(positional) > 1 {
		return options{}, fmt.Errorf("argumentos posicionais extras: %v", positional[1:])
	}
	opts.inputPath = positional[0]
	return opts, nil
}
