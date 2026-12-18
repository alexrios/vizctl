package excalidraw

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/alexrios/godraw"
	"github.com/alexrios/vizctl/internal/leakcheck"
)

const (
	defaultTimeoutMS = 30_000
	minTimeoutMS     = 1
	maxTimeoutMS     = 600_000
	previewMaxWidth  = 700
)

const renderUsageText = `Usage: vizctl render-excalidraw <scene.excalidraw|-> [flags]

Lint, leak-check, and render an Excalidraw JSON v2 scene offline in a single call
using the embedded godraw Go library (21 core fonts embedded, zero external CLIs).

Output flags (at least one -o/--out or --preview/--preview-1x is required):
  -o, --out <file|-|dir/>     Output target (repeatable; infers .svg or .png from
                              extension, '-' for stdout, or directory with --all-frames)
  --preview-1x <file.png>     Also render a 1x reader-width PNG (scale=1, max-width=700)
                              in the same call for VLM readability verification
  --preview                   Shorthand for --preview-1x <stem>-1x.png beside the first
                              file -o target (or beside <scene.excalidraw>)

Render options:
  --format <png|svg>          Explicit format override (for '-' stdout or --all-frames)
  --scale <float>             Scale multiplier (0, 16] for primary PNG outputs (default: 1)
  --max-width <px>            Max PNG width in pixels, 1..16384 (default: 16384)
  --max-height <px>           Max PNG height in pixels, 1..16384 (default: 16384)
  --padding <px>              Scene padding in pixels, 0..1000 (default: 20)
  --theme <light|dark>        Override scene export theme
  --transparent               Export with transparent background
  --frame-id <id>             Render only the specified frame or magicframe
  --all-frames                Render every frame into the -o directory
  --fonts-url <url|dir|none>  Optional CJK font mirror/folder (env: EXCALIDRAW_FONTS_URL)
  --timeout <ms>              Render deadline in milliseconds (default: 30000)

In-process quality & security gates (enabled by default):
  --no-lint                   Skip built-in scene lint (E1..E7)
  --strict                    Treat E2..E7 scene warnings as failures (exit 1)
  --no-leak-check             Skip built-in leak-check on input scene and .svg outputs
  --deny-list <FILE>          Forbidden-term list for leak-check (must live outside targets)
  --allow-host <HOST>         Extend safe URL host allow-list for leak-check (repeatable)
  -h, --help                  Show this help message and exit

Exit codes: 0 success, 1 render/lint/strict-warn/leak failure, 2 CLI/read/parse error.
`

type renderOptions struct {
	scenePath    string
	outs         []string
	preview1x    string
	hasPreview1x bool
	preview      bool

	format      string
	scale       float64
	maxWidth    int
	maxHeight   int
	padding     int
	theme       string
	hasTheme    bool
	transparent bool
	frameID     string
	hasFrameID  bool
	allFrames   bool
	fontsURL    string
	hasFontsURL bool
	timeoutMS   int

	noLint      bool
	strict      bool
	noLeakCheck bool
	denyList    string
	hasDenyList bool
	allowHosts  []string

	help bool
}

type outputTarget struct {
	path      string
	format    godraw.Format
	isPreview bool
}

type renderedArtifact struct {
	path      string
	format    godraw.Format
	data      []byte
	width     float64
	height    float64
	isPreview bool
}

// GodrawVersion returns the module version of github.com/alexrios/godraw from
// runtime/debug.ReadBuildInfo(), falling back to "embedded" when build info is
// unavailable.
func GodrawVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info == nil {
		return "embedded"
	}
	for _, dep := range info.Deps {
		if dep == nil || dep.Path != "github.com/alexrios/godraw" {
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

// Run executes the vizctl render-excalidraw subcommand and returns its exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	return runWithStdin(args, os.Stdin, stdout, stderr)
}

func runWithStdin(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, err := parseRenderArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "render-excalidraw: %v\n", err)
		return 2
	}
	if opts.help {
		fmt.Fprint(stdout, renderUsageText)
		return 0
	}

	targets, previewPath, hasStdoutOut, err := resolveTargets(opts)
	if err != nil {
		fmt.Fprintf(stderr, "render-excalidraw: %v\n", err)
		return 2
	}

	fontsURL := opts.fontsURL
	if !opts.hasFontsURL {
		fontsURL = os.Getenv("EXCALIDRAW_FONTS_URL")
	}
	baseGodrawOpts := godraw.Options{
		Padding:     opts.padding,
		Scale:       opts.scale,
		MaxWidth:    opts.maxWidth,
		MaxHeight:   opts.maxHeight,
		Theme:       godraw.Theme(opts.theme),
		Transparent: opts.transparent,
		FrameID:     opts.frameID,
		FontsURL:    fontsURL,
	}
	if err := baseGodrawOpts.Validate(); err != nil {
		fmt.Fprintf(stderr, "render-excalidraw: %v\n", err)
		return 2
	}

	// Pre-validate --deny-list existence and containment against real input/output paths
	// before reading or rendering so usage errors always exit 2 cleanly.
	if !opts.noLeakCheck && opts.hasDenyList {
		if err := validateDenyListContainment(opts, previewPath); err != nil {
			fmt.Fprintf(stderr, "leak_check: error: %v\n", err)
			return 2
		}
	}

	raw, err := readSceneBytes(opts.scenePath, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "render-excalidraw: cannot read %s: %v\n", inputLabel(opts.scenePath), err)
		return 2
	}

	// Parse the scene ONCE in memory via godraw.ParseSceneBytes.
	scene, parseErr := godraw.ParseSceneBytes(raw)
	if parseErr != nil {
		if e1Fails, ok := probeRawE1Failures(raw); ok {
			if !opts.noLint {
				for _, f := range e1Fails {
					fmt.Fprintf(stderr, "  [FAIL] %s: %s\n", f.Rule, f.Message)
				}
				fmt.Fprintf(stderr, "render-excalidraw: scene lint failed (%d fail(s), 0 warning(s))\n", len(e1Fails))
				return 1
			}
			fmt.Fprintf(stderr, "render-excalidraw: %v\n", parseErr)
			return 1
		}
		fmt.Fprintf(stderr, "render-excalidraw: invalid scene %s: %v\n", inputLabel(opts.scenePath), parseErr)
		return 2
	}

	// 1. In-process Scene Lint (E1..E4).
	if !opts.noLint {
		fails, warns := lintScene(scene, opts.transparent)
		for _, w := range warns {
			fmt.Fprintf(stderr, "  [WARN] %s: %s\n", w.Rule, w.Message)
		}
		for _, f := range fails {
			fmt.Fprintf(stderr, "  [FAIL] %s: %s\n", f.Rule, f.Message)
		}
		if len(fails) > 0 {
			fmt.Fprintf(stderr, "render-excalidraw: scene lint failed (%d fail(s), %d warning(s))\n", len(fails), len(warns))
			return 1
		}
		if opts.strict && len(warns) > 0 {
			fmt.Fprintf(stderr, "render-excalidraw: scene lint failed (--strict: %d warning(s))\n", len(warns))
			return 1
		}
	}

	// Prepare input path for in-process leakcheck.Run (temp .excalidraw when reading stdin '-').
	leakHitOut := stdout
	if hasStdoutOut {
		leakHitOut = stderr
	}
	var (
		leakInputPath = opts.scenePath
		tempInputPath string
	)
	if !opts.noLeakCheck {
		if opts.scenePath == "-" {
			tmpFile, err := os.CreateTemp("", "vizctl-stdin-*.excalidraw")
			if err != nil {
				fmt.Fprintf(stderr, "render-excalidraw: cannot create temp file for leak-check: %v\n", err)
				return 1
			}
			tempInputPath = tmpFile.Name()
			defer func() { _ = os.Remove(tempInputPath) }()
			if _, err := tmpFile.Write(raw); err != nil {
				_ = tmpFile.Close()
				fmt.Fprintf(stderr, "render-excalidraw: cannot stage stdin for leak-check: %v\n", err)
				return 1
			}
			if err := tmpFile.Close(); err != nil {
				fmt.Fprintf(stderr, "render-excalidraw: cannot stage stdin for leak-check: %v\n", err)
				return 1
			}
			leakInputPath = tempInputPath
		}

		// Pre-render input leak check so leaked scenes never write dirty artifacts to disk.
		if code := runLeakCheckGate([]string{leakInputPath}, tempInputPath, "", opts, leakHitOut, stderr); code != 0 {
			return code
		}
	}

	// 2. Render all requested targets and optional 1x preview in-process via godraw.
	timeout := time.Duration(opts.timeoutMS) * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	artifacts, warnings, err := renderAllTargets(ctx, scene, baseGodrawOpts, opts.allFrames, targets, timeout)
	if err != nil {
		fmt.Fprintf(stderr, "render-excalidraw: %v\n", err)
		return 1
	}
	for _, w := range warnings {
		fmt.Fprintln(stderr, stripControlChars(w))
	}

	// 3. Write file artifacts (holding '-' stdout bytes until SVG leak-check passes).
	var (
		writtenFiles []string
		writtenSVGs  []string
		stdoutData   []byte
		tempSVGPath  string
	)
	for _, art := range artifacts {
		if art.path == "-" {
			stdoutData = art.data
			if !opts.noLeakCheck && art.format == godraw.FormatSVG {
				tmpSVG, err := os.CreateTemp("", "vizctl-stdout-*.svg")
				if err != nil {
					cleanupFiles(writtenFiles)
					fmt.Fprintf(stderr, "render-excalidraw: cannot stage stdout SVG for leak-check: %v\n", err)
					return 1
				}
				tempSVGPath = tmpSVG.Name()
				defer func() { _ = os.Remove(tempSVGPath) }()
				if _, err := tmpSVG.Write(art.data); err != nil {
					_ = tmpSVG.Close()
					cleanupFiles(writtenFiles)
					fmt.Fprintf(stderr, "render-excalidraw: cannot stage stdout SVG for leak-check: %v\n", err)
					return 1
				}
				_ = tmpSVG.Close()
				writtenSVGs = append(writtenSVGs, tempSVGPath)
			}
			continue
		}

		if err := writeFileAtomic(art.path, art.data); err != nil {
			cleanupFiles(writtenFiles)
			fmt.Fprintf(stderr, "render-excalidraw: cannot write %s: %v\n", art.path, err)
			return 1
		}
		writtenFiles = append(writtenFiles, art.path)
		if art.format == godraw.FormatSVG {
			writtenSVGs = append(writtenSVGs, art.path)
		}
	}

	// 4. Post-render in-process leak check across input scene AND all written .svg outputs.
	if !opts.noLeakCheck && len(writtenSVGs) > 0 {
		scanPaths := make([]string, 0, 1+len(writtenSVGs))
		scanPaths = append(scanPaths, leakInputPath)
		scanPaths = append(scanPaths, writtenSVGs...)
		if code := runLeakCheckGate(scanPaths, tempInputPath, tempSVGPath, opts, leakHitOut, stderr); code != 0 {
			cleanupFiles(writtenFiles)
			return code
		}
	}

	// 5. Commit stdout stream or print clean status lines for every written output file.
	if hasStdoutOut {
		if _, err := stdout.Write(stdoutData); err != nil {
			fmt.Fprintf(stderr, "render-excalidraw: cannot write to stdout: %v\n", err)
			return 1
		}
		return 0
	}

	for _, art := range artifacts {
		cleanPath := filepath.Clean(art.path)
		switch {
		case art.width > 0 && art.height > 0 && art.isPreview:
			fmt.Fprintf(stdout, "%s (%sx%s px) [preview-1x]\n", cleanPath, formatDim(art.width), formatDim(art.height))
		case art.width > 0 && art.height > 0:
			fmt.Fprintf(stdout, "%s (%sx%s px)\n", cleanPath, formatDim(art.width), formatDim(art.height))
		case art.isPreview:
			fmt.Fprintf(stdout, "%s [preview-1x]\n", cleanPath)
		default:
			fmt.Fprintf(stdout, "%s\n", cleanPath)
		}
	}
	return 0
}

func parseRenderArgs(args []string) (renderOptions, error) {
	opts := renderOptions{
		scale:     godraw.DefaultScale,
		maxWidth:  godraw.DefaultMaxWidth,
		maxHeight: godraw.DefaultMaxHeight,
		padding:   godraw.DefaultPadding,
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
				return "", fmt.Errorf("flag %s requires a value", name)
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
				return false, fmt.Errorf("invalid boolean value for %s: %q", name, val)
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
				return renderOptions{}, err
			}
			if strings.TrimSpace(v) == "" {
				return renderOptions{}, fmt.Errorf("%s path cannot be empty", name)
			}
			opts.outs = append(opts.outs, v)
		case "--preview-1x":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			if strings.TrimSpace(v) == "" {
				return renderOptions{}, errors.New("--preview-1x path cannot be empty")
			}
			opts.preview1x = v
			opts.hasPreview1x = true
		case "--preview":
			b, err := parseBool()
			if err != nil {
				return renderOptions{}, err
			}
			opts.preview = b
		case "--format":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			norm := strings.ToLower(strings.TrimSpace(v))
			if norm != string(godraw.FormatPNG) && norm != string(godraw.FormatSVG) {
				return renderOptions{}, fmt.Errorf("--format: expected png or svg, got %q", v)
			}
			opts.format = norm
		case "--scale":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return renderOptions{}, fmt.Errorf("--scale: invalid number %q", v)
			}
			opts.scale = f
		case "--max-width":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return renderOptions{}, fmt.Errorf("--max-width: invalid integer %q", v)
			}
			opts.maxWidth = n
		case "--max-height":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return renderOptions{}, fmt.Errorf("--max-height: invalid integer %q", v)
			}
			opts.maxHeight = n
		case "--padding":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return renderOptions{}, fmt.Errorf("--padding: invalid integer %q", v)
			}
			opts.padding = n
		case "--theme":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			norm := strings.ToLower(strings.TrimSpace(v))
			if norm != string(godraw.ThemeLight) && norm != string(godraw.ThemeDark) {
				return renderOptions{}, fmt.Errorf("--theme: expected light or dark, got %q", v)
			}
			opts.theme = norm
			opts.hasTheme = true
		case "--transparent":
			b, err := parseBool()
			if err != nil {
				return renderOptions{}, err
			}
			opts.transparent = b
		case "--frame-id":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			if strings.TrimSpace(v) == "" {
				return renderOptions{}, errors.New("--frame-id cannot be empty")
			}
			opts.frameID = v
			opts.hasFrameID = true
		case "--all-frames":
			b, err := parseBool()
			if err != nil {
				return renderOptions{}, err
			}
			opts.allFrames = b
		case "--fonts-url":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			opts.fontsURL = v
			opts.hasFontsURL = true
		case "--timeout":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			n, err := strconv.Atoi(v)
			if err != nil {
				return renderOptions{}, fmt.Errorf("--timeout: invalid integer %q", v)
			}
			if n < minTimeoutMS || n > maxTimeoutMS {
				return renderOptions{}, fmt.Errorf("--timeout: expected %d..%d ms, got %d", minTimeoutMS, maxTimeoutMS, n)
			}
			opts.timeoutMS = n
		case "--no-lint":
			b, err := parseBool()
			if err != nil {
				return renderOptions{}, err
			}
			opts.noLint = b
		case "--strict":
			b, err := parseBool()
			if err != nil {
				return renderOptions{}, err
			}
			opts.strict = b
		case "--no-leak-check":
			b, err := parseBool()
			if err != nil {
				return renderOptions{}, err
			}
			opts.noLeakCheck = b
		case "--deny-list":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			opts.denyList = v
			opts.hasDenyList = true
		case "--allow-host":
			v, err := nextVal()
			if err != nil {
				return renderOptions{}, err
			}
			opts.allowHosts = append(opts.allowHosts, v)
		default:
			return renderOptions{}, fmt.Errorf("unknown flag: %s", name)
		}
	}

	if len(positional) == 0 {
		return renderOptions{}, errors.New("missing <scene.excalidraw|-> input argument")
	}
	if len(positional) > 1 {
		return renderOptions{}, fmt.Errorf("unexpected extra positional arguments: %v", positional[1:])
	}
	opts.scenePath = positional[0]

	if len(opts.outs) == 0 && !opts.preview && !opts.hasPreview1x {
		return renderOptions{}, errors.New("at least one -o/--out or --preview/--preview-1x output is required")
	}
	if opts.allFrames && opts.hasFrameID {
		return renderOptions{}, errors.New("use either --frame-id or --all-frames, not both")
	}
	if opts.allFrames && len(opts.outs) == 0 {
		return renderOptions{}, errors.New("--all-frames requires -o/--out <dir/>")
	}

	return opts, nil
}

func resolveTargets(opts renderOptions) (targets []outputTarget, previewPath string, hasStdout bool, err error) {
	seenOutPaths := make(map[string]bool, len(opts.outs)+1)

	for _, out := range opts.outs {
		if out == "-" {
			if opts.allFrames {
				return nil, "", false, errors.New(`--all-frames writes one file per frame; pass a directory to -o/--out, not "-"`)
			}
			if hasStdout {
				return nil, "", false, errors.New(`stdout "-" cannot be specified more than once`)
			}
			hasStdout = true
			format := godraw.FormatPNG
			if opts.format != "" {
				format = godraw.Format(opts.format)
			}
			targets = append(targets, outputTarget{path: "-", format: format})
			continue
		}

		clean := filepath.Clean(out)
		if opts.scenePath != "-" && clean == filepath.Clean(opts.scenePath) {
			return nil, "", false, fmt.Errorf("output path %q overwrites input scene", out)
		}
		if seenOutPaths[clean] {
			return nil, "", false, fmt.Errorf("duplicate output path: %s", out)
		}
		seenOutPaths[clean] = true

		if opts.allFrames {
			format := godraw.FormatPNG
			if opts.format != "" {
				format = godraw.Format(opts.format)
			}
			targets = append(targets, outputTarget{path: out, format: format})
			continue
		}

		format, err := inferFileFormat(out, opts.format, len(opts.outs) == 1)
		if err != nil {
			return nil, "", false, err
		}
		targets = append(targets, outputTarget{path: out, format: format})
	}

	previewPath, err = derivePreviewPath(opts)
	if err != nil {
		return nil, "", false, err
	}
	if previewPath != "" {
		cleanPreview := filepath.Clean(previewPath)
		if opts.scenePath != "-" && cleanPreview == filepath.Clean(opts.scenePath) {
			return nil, "", false, fmt.Errorf("preview output path %q overwrites input scene", previewPath)
		}
		if seenOutPaths[cleanPreview] {
			return nil, "", false, fmt.Errorf("preview output path %q collides with -o/--out target", previewPath)
		}
		targets = append(targets, outputTarget{
			path:      previewPath,
			format:    godraw.FormatPNG,
			isPreview: true,
		})
	}

	return targets, previewPath, hasStdout, nil
}

func inferFileFormat(out, explicit string, singleTarget bool) (godraw.Format, error) {
	if strings.HasSuffix(out, "/") || strings.HasSuffix(out, string(filepath.Separator)) {
		return "", fmt.Errorf("directory output %q requires --all-frames", out)
	}
	ext := strings.ToLower(filepath.Ext(out))
	var implied godraw.Format
	switch ext {
	case ".png":
		implied = godraw.FormatPNG
	case ".svg":
		implied = godraw.FormatSVG
	}

	if implied != "" {
		if singleTarget && explicit != "" && godraw.Format(explicit) != implied {
			return "", fmt.Errorf("--format %s does not match output extension of %q", explicit, out)
		}
		return implied, nil
	}
	if explicit != "" {
		return godraw.Format(explicit), nil
	}
	return "", fmt.Errorf("cannot infer output format from %q (use .svg or .png extension, or pass --format png|svg)", out)
}

func derivePreviewPath(opts renderOptions) (string, error) {
	if opts.hasPreview1x {
		if opts.preview1x == "-" {
			return "", errors.New(`--preview-1x requires a .png file path, not "-"`)
		}
		if !strings.EqualFold(filepath.Ext(opts.preview1x), ".png") {
			return "", fmt.Errorf("--preview-1x path %q must end in .png", opts.preview1x)
		}
		return opts.preview1x, nil
	}
	if !opts.preview {
		return "", nil
	}

	if !opts.allFrames {
		for _, out := range opts.outs {
			if out == "-" {
				continue
			}
			dir := filepath.Dir(out)
			base := filepath.Base(out)
			stem := cmp.Or(strings.TrimSuffix(base, filepath.Ext(base)), "preview")
			return filepath.Join(dir, stem+"-1x.png"), nil
		}
	}

	if opts.scenePath != "-" {
		dir := filepath.Dir(opts.scenePath)
		base := filepath.Base(opts.scenePath)
		stem := cmp.Or(strings.TrimSuffix(base, filepath.Ext(base)), "preview")
		return filepath.Join(dir, stem+"-1x.png"), nil
	}

	if opts.allFrames && len(opts.outs) > 0 {
		return filepath.Join(opts.outs[0], "preview-1x.png"), nil
	}
	return "", errors.New(`--preview with stdin "-" requires a file -o/--out or explicit --preview-1x <file.png>`)
}

func renderAllTargets(
	ctx context.Context,
	scene *godraw.Scene,
	baseOpts godraw.Options,
	allFrames bool,
	targets []outputTarget,
	timeout time.Duration,
) ([]renderedArtifact, []string, error) {
	var (
		artifacts    []renderedArtifact
		warnings     []string
		seenWarnings = make(map[string]bool)
	)
	addWarning := func(w string) {
		for line := range strings.SplitSeq(w, "\n") {
			line = strings.TrimSpace(line)
			if line != "" && !seenWarnings[line] {
				seenWarnings[line] = true
				warnings = append(warnings, line)
			}
		}
	}

	type cacheKey struct {
		format    godraw.Format
		isPreview bool
	}
	singleCache := make(map[cacheKey]*godraw.Result, len(targets))
	baseOptionFuncs := buildOptionFuncs(baseOpts)

	for _, t := range targets {
		if t.isPreview {
			previewOpts := baseOpts
			previewOpts.Scale = 1.0
			previewOpts.MaxWidth = previewMaxWidth
			previewOpts.MaxHeight = godraw.DefaultMaxHeight
			res, err := godraw.RenderPNG(ctx, scene, buildOptionFuncs(previewOpts)...)
			if err != nil {
				return nil, nil, wrapTimeoutErr(err, timeout)
			}
			addWarning(res.Warning)
			artifacts = append(artifacts, renderedArtifact{
				path:      t.path,
				format:    godraw.FormatPNG,
				data:      res.Data,
				width:     res.Width,
				height:    res.Height,
				isPreview: true,
			})
			continue
		}

		if allFrames {
			var frameArtifacts []renderedArtifact
			topWarn, err := godraw.RenderAllFrames(ctx, scene, t.format, func(index, total int, res *godraw.Result) error {
				addWarning(res.Warning)
				var frameID, frameName string
				if res.Frame != nil {
					frameID = res.Frame.ID
					if res.Frame.Name != nil {
						frameName = *res.Frame.Name
					}
				}
				fname := frameFileName(frameID, frameName, index, total, string(t.format))
				frameArtifacts = append(frameArtifacts, renderedArtifact{
					path:   filepath.Join(t.path, fname),
					format: t.format,
					data:   res.Data,
					width:  res.Width,
					height: res.Height,
				})
				return nil
			}, baseOptionFuncs...)
			if err != nil {
				return nil, nil, wrapTimeoutErr(err, timeout)
			}
			addWarning(topWarn)
			artifacts = append(artifacts, frameArtifacts...)
			continue
		}

		key := cacheKey{format: t.format, isPreview: false}
		res, cached := singleCache[key]
		if !cached {
			var err error
			res, err = godraw.Render(ctx, scene, t.format, baseOptionFuncs...)
			if err != nil {
				return nil, nil, wrapTimeoutErr(err, timeout)
			}
			singleCache[key] = res
			addWarning(res.Warning)
		}
		artifacts = append(artifacts, renderedArtifact{
			path:   t.path,
			format: t.format,
			data:   res.Data,
			width:  res.Width,
			height: res.Height,
		})
	}

	return artifacts, warnings, nil
}

func buildOptionFuncs(o godraw.Options) []godraw.Option {
	opts := []godraw.Option{
		godraw.WithPadding(o.Padding),
		godraw.WithScale(o.Scale),
		godraw.WithMaxWidth(o.MaxWidth),
		godraw.WithMaxHeight(o.MaxHeight),
		godraw.WithTheme(o.Theme),
		godraw.WithTransparent(o.Transparent),
		godraw.WithFontsURL(o.FontsURL),
	}
	if o.FrameID != "" {
		opts = append(opts, godraw.WithFrameID(o.FrameID))
	}
	if o.CacheDir != "" {
		opts = append(opts, godraw.WithCacheDir(o.CacheDir))
	}
	return opts
}

func wrapTimeoutErr(err error, timeout time.Duration) error {
	if errors.Is(err, context.DeadlineExceeded) && !strings.Contains(strings.ToLower(err.Error()), "timed out") {
		return fmt.Errorf("rendering timed out after %d ms", timeout.Milliseconds())
	}
	return err
}

func validateDenyListContainment(opts renderOptions, previewPath string) error {
	if strings.TrimSpace(opts.denyList) == "" {
		return errors.New("--deny-list path cannot be empty")
	}
	denyInfo, err := os.Stat(opts.denyList)
	if err != nil {
		return fmt.Errorf("deny-list file not found: %s", opts.denyList)
	}
	if denyInfo.IsDir() {
		return fmt.Errorf("deny-list path is a directory: %s", opts.denyList)
	}

	denyAbs, err := filepath.Abs(opts.denyList)
	if err != nil {
		return err
	}
	denyReal := resolvePathWithExistingAncestor(denyAbs)

	var fileTargets []string
	var dirTargets []string
	if opts.scenePath != "-" {
		fileTargets = append(fileTargets, opts.scenePath)
	}
	for _, out := range opts.outs {
		if out == "-" {
			continue
		}
		if opts.allFrames {
			dirTargets = append(dirTargets, out)
		} else {
			fileTargets = append(fileTargets, out)
		}
	}
	if previewPath != "" {
		fileTargets = append(fileTargets, previewPath)
	}

	for _, dirTarget := range dirTargets {
		targetAbs, err := filepath.Abs(dirTarget)
		if err != nil {
			return err
		}
		targetReal := resolvePathWithExistingAncestor(targetAbs)
		if isPathWithinOrEqual(denyReal, targetReal) || isPathWithinOrEqual(denyAbs, targetAbs) {
			return fmt.Errorf(
				"deny-list '%s' resolves inside scanned target '%s'; keep the deny-list outside scanned paths so it never ships",
				opts.denyList, dirTarget,
			)
		}
	}

	for _, fileTarget := range fileTargets {
		if fi, statErr := os.Stat(fileTarget); statErr == nil && os.SameFile(denyInfo, fi) {
			return fmt.Errorf(
				"deny-list '%s' matches scanned file '%s'; keep the deny-list outside scanned paths so it never ships",
				opts.denyList, fileTarget,
			)
		}
		targetAbs, err := filepath.Abs(fileTarget)
		if err != nil {
			return err
		}
		targetReal := resolvePathWithExistingAncestor(targetAbs)
		if denyReal == targetReal || denyAbs == filepath.Clean(targetAbs) {
			return fmt.Errorf(
				"deny-list '%s' matches scanned file '%s'; keep the deny-list outside scanned paths so it never ships",
				opts.denyList, fileTarget,
			)
		}
	}

	return nil
}

func resolvePathWithExistingAncestor(absPath string) string {
	clean := filepath.Clean(absPath)
	cur := clean
	var tail []string
	for {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, tail[i])
			}
			return filepath.Clean(resolved)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return clean
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

func isPathWithinOrEqual(child, dir string) bool {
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

func runLeakCheckGate(
	scanPaths []string,
	tempInputPath string,
	tempSVGPath string,
	opts renderOptions,
	hitOut io.Writer,
	stderr io.Writer,
) int {
	leakArgs := make([]string, 0, len(scanPaths)+2+2*len(opts.allowHosts))
	leakArgs = append(leakArgs, scanPaths...)
	if opts.hasDenyList {
		leakArgs = append(leakArgs, "--deny-list", opts.denyList)
	}
	for _, host := range opts.allowHosts {
		leakArgs = append(leakArgs, "--allow-host", host)
	}

	var leakOut, leakErr bytes.Buffer
	code := leakcheck.Run(leakArgs, &leakOut, &leakErr)
	if code == 0 {
		return 0
	}

	outStr := leakOut.String()
	errStr := leakErr.String()
	if tempInputPath != "" {
		outStr = strings.ReplaceAll(outStr, tempInputPath, "<stdin>")
		errStr = strings.ReplaceAll(errStr, tempInputPath, "<stdin>")
	}
	if tempSVGPath != "" {
		outStr = strings.ReplaceAll(outStr, tempSVGPath, "<stdout.svg>")
		errStr = strings.ReplaceAll(errStr, tempSVGPath, "<stdout.svg>")
	}
	if outStr != "" {
		_, _ = io.WriteString(hitOut, outStr)
	}
	if errStr != "" {
		_, _ = io.WriteString(stderr, errStr)
	}
	return code
}

func readSceneBytes(path string, stdin io.Reader) ([]byte, error) {
	var (
		data []byte
		err  error
	)
	if path == "-" {
		if stdin == nil {
			return nil, errors.New("stdin reader is nil")
		}
		data, err = io.ReadAll(stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	return bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF}), nil
}

func inputLabel(path string) string {
	if path == "-" {
		return "<stdin>"
	}
	return path
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		if !info.Mode().IsRegular() {
			return os.WriteFile(path, data, mode)
		}
		mode = info.Mode().Perm()
	}

	tmp, err := os.CreateTemp(dir, ".vizctl-excalidraw-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func cleanupFiles(paths []string) {
	for _, p := range paths {
		_ = os.Remove(p)
	}
}

func formatDim(v float64) string {
	rounded := math.Round(v*100) / 100
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

var (
	nonSlugCharsRe = regexp.MustCompile(`[^a-z0-9]+`)
	vtControlSeqRe = regexp.MustCompile(
		`(?:\x1b\]|\x{009d})[^\x07\x1b\x{009c}]*(?:\x07|\x1b\\|\x{009c})` +
			`|(?:\x1b[PX^_]|[\x{0090}\x{0098}\x{009e}\x{009f}])[^\x1b\x{009c}]*(?:\x1b\\|\x{009c})` +
			`|(?:\x1b\[|\x{009b})[0-?]*[ -/]*[@-~]` +
			`|\x1b[ -/]*[0-~]`,
	)
)

func stripControlChars(s string) string {
	cleaned := vtControlSeqRe.ReplaceAllString(s, "")
	var b strings.Builder
	b.Grow(len(cleaned))
	for _, r := range cleaned {
		if (r >= 0x0000 && r <= 0x0008) || (r >= 0x000b && r <= 0x001f) || (r >= 0x007f && r <= 0x009f) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func frameFileName(frameID, frameName string, index, count int, format string) string {
	width := max(2, len(strconv.Itoa(count)))
	num := fmt.Sprintf("%0*d", width, index+1)
	source := cmp.Or(frameName, frameID, "frame")

	var folded strings.Builder
	folded.Grow(len(source))
	for _, r := range strings.ToLower(source) {
		if mapped, ok := foldLatinRune(r); ok {
			folded.WriteString(mapped)
			continue
		}
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		folded.WriteRune(r)
	}

	slug := nonSlugCharsRe.ReplaceAllString(folded.String(), "-")
	slug = strings.Trim(slug, "-")
	if len(slug) > 60 {
		slug = strings.TrimRight(slug[:60], "-")
	}
	if slug == "" {
		return fmt.Sprintf("%s.%s", num, format)
	}
	return fmt.Sprintf("%s-%s.%s", num, slug, format)
}

func foldLatinRune(r rune) (string, bool) {
	switch r {
	case 'á', 'à', 'â', 'ã', 'ä', 'å':
		return "a", true
	case 'æ':
		return "ae", true
	case 'ç', 'ć', 'č':
		return "c", true
	case 'é', 'è', 'ê', 'ë', 'ě':
		return "e", true
	case 'í', 'ì', 'î', 'ï':
		return "i", true
	case 'ñ', 'ń':
		return "n", true
	case 'ó', 'ò', 'ô', 'õ', 'ö', 'ø':
		return "o", true
	case 'œ':
		return "oe", true
	case 'ß':
		return "ss", true
	case 'ú', 'ù', 'û', 'ü':
		return "u", true
	case 'ý', 'ÿ':
		return "y", true
	default:
		return "", false
	}
}
