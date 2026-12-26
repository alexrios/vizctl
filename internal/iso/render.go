package iso

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json/v2"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/alexrios/vizctl/internal/cli"
	"github.com/alexrios/vizctl/internal/fileutil"
	"github.com/alexrios/vizctl/internal/leakcheck"
)

//go:embed embed/player.html.tmpl
var playerTemplateSrc string

var playerTmpl = template.Must(template.New("player").Parse(playerTemplateSrc))

const renderUsageText = `Usage: vizctl render-iso <spec.iso.json> -o <out.html> [flags]

Lint, leak-check, and render a 2.5D isometric architecture specification into a
single self-contained, offline, embeddable HTML file (plus optional 1x PNG preview).

Flags:
  --profile <name>           Load iso.json from a named profile (default: VIZCTL_PROFILE)
  -o, --output, --out <file> Output HTML file path (required)
  --embed                    Render compact chrome for <iframe> embedding
  --preview-1x <file.png>    Also write a <= 700 px pure-Go 1x verification PNG
  --step <index>             Step index to rasterize for --preview-1x (default 0)
  --strict                   Fail on lint warnings as well as errors
  --no-lint, --skip-lint     Skip structural/semiotic lint checks (I1..I4)
  --no-leak-check, --skip-leak-check
                             Skip pre-publish leak-check scan
  --deny-list <file>         Optional deny-list passed to leak-check
  --allow-host <host>        Allow an additional URL host in leak-check (repeatable)
`

type RenderOptions struct {
	colors colorProfile
	Embed  bool
}

type uiStrings struct {
	AllFlows      string `json:"allFlows"`
	Pause         string `json:"pause"`
	Play          string `json:"play"`
	Dark          string `json:"dark"`
	Light         string `json:"light"`
	Inspector     string `json:"inspector"`
	InspectorHint string `json:"inspectorHint"`
	Prev          string `json:"prev"`
	Next          string `json:"next"`
	Component     string `json:"component"`
	Link          string `json:"link"`
	NoNotes       string `json:"noNotes"`
	ConnectsTpl   string `json:"connectsTpl"`
	Replicas      string `json:"replicas"`
	Delta         string `json:"delta"`
	Step          string `json:"step"`
	Of            string `json:"of"`
	MetricsAria   string `json:"metricsAria"`
	LegendAria    string `json:"legendAria"`
	StepsAria     string `json:"stepsAria"`
	ChangesAria   string `json:"changesAria"`
}

func uiStringsForLang(lang string) uiStrings {
	if lang == "pt-BR" {
		return uiStrings{
			AllFlows:      "Todos os fluxos",
			Pause:         "Pausar",
			Play:          "Reproduzir",
			Dark:          "Escuro",
			Light:         "Claro",
			Inspector:     "Inspetor",
			InspectorHint: "Clique ou foque qualquer componente ou conexão no diagrama para inspecionar seu papel, protocolo e notas.",
			Prev:          "Anterior",
			Next:          "Próximo",
			Component:     "Componente",
			Link:          "Conexão",
			NoNotes:       "Sem notas adicionais.",
			ConnectsTpl:   "Conecta %s a %s.",
			Replicas:      "réplicas",
			Delta:         "delta",
			Step:          "Etapa",
			Of:            "de",
			MetricsAria:   "Métricas de arquitetura",
			LegendAria:    "Legenda do diagrama",
			StepsAria:     "Etapas da arquitetura",
			ChangesAria:   "Mudanças nesta etapa",
		}
	}
	return uiStrings{
		AllFlows:      "All flows",
		Pause:         "Pause",
		Play:          "Play",
		Dark:          "Dark",
		Light:         "Light",
		Inspector:     "Inspector",
		InspectorHint: "Click or focus any component or link in the diagram to inspect its role, protocol, and notes.",
		Prev:          "Prev",
		Next:          "Next",
		Component:     "Component",
		Link:          "Link",
		NoNotes:       "No extra notes provided.",
		ConnectsTpl:   "Connects %s to %s.",
		Replicas:      "replicas",
		Delta:         "delta",
		Step:          "Step",
		Of:            "of",
		MetricsAria:   "Architecture metrics",
		LegendAria:    "Diagram legend",
		StepsAria:     "Architecture steps",
		ChangesAria:   "Changes in this step",
	}
}

type stepTemplateData struct {
	Index   int
	Number  int
	ID      string
	Label   string
	Title   string
	Summary string
	Metrics []Metric
	Legend  []LegendItem
	Changes []ChangeBadge
	SVG     template.HTML
	Active  bool
	IsFirst bool
	IsLast  bool
}

// ChangeBadge parses a leading +, ~, -, or × prefix on a step change string.
type ChangeBadge struct {
	Kind string `json:"kind"` // added | modified | removed | fault | neutral
	Text string `json:"text"`
}

func classifyChange(raw string) ChangeBadge {
	s := strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(s, "+"):
		return ChangeBadge{Kind: "added", Text: s}
	case strings.HasPrefix(s, "~"):
		return ChangeBadge{Kind: "modified", Text: s}
	case strings.HasPrefix(s, "-"):
		return ChangeBadge{Kind: "removed", Text: s}
	case strings.HasPrefix(s, "×"):
		return ChangeBadge{Kind: "fault", Text: s}
	default:
		return ChangeBadge{Kind: "neutral", Text: s}
	}
}

type embeddedStepPayload struct {
	Index   int          `json:"index"`
	ID      string       `json:"id"`
	Label   string       `json:"label"`
	Title   string       `json:"title"`
	Summary string       `json:"summary,omitempty"`
	Metrics []Metric     `json:"metrics,omitempty"`
	Legend  []LegendItem `json:"legend,omitempty"`
	Changes []string     `json:"changes,omitempty"`
	Scene   Scene        `json:"scene"`
}

type embeddedDataPayload struct {
	Version int                   `json:"version"`
	Lang    string                `json:"lang"`
	Title   string                `json:"title"`
	Summary string                `json:"summary,omitempty"`
	UI      uiStrings             `json:"ui"`
	Steps   []embeddedStepPayload `json:"steps"`
	Scene   Scene                 `json:"scene"`
}

type templateModel struct {
	Lang      string
	Title     string
	Summary   string
	Embed     bool
	MultiStep bool
	StepCount int
	Metrics   []Metric
	Legend    []LegendItem
	Flows     []Flow
	HasFlows  bool
	Changes   []ChangeBadge
	Steps     []stepTemplateData
	UI        uiStrings
	DataJSON  template.JS
}

func effectiveLang(lang string) string {
	if strings.TrimSpace(lang) == "pt-BR" {
		return "pt-BR"
	}
	return "en"
}

// RenderHTML builds VectorCanvases for all resolved steps and renders a single-file offline HTML document.
// The returned *VectorCanvas corresponds to step 0 for backward compatibility.
func RenderHTML(spec *Spec, opts RenderOptions) ([]byte, *VectorCanvas, error) {
	steps := spec.ResolveSteps()
	if len(steps) == 0 {
		steps = []ResolvedStep{{
			Index:   0,
			ID:      "step-1",
			Label:   "Overview",
			Title:   spec.Title,
			Summary: spec.Summary,
			Metrics: spec.Metrics,
			Legend:  spec.Legend,
			Scene:   spec.Scene,
		}}
	}
	lang := effectiveLang(spec.Lang)
	ui := uiStringsForLang(lang)
	multiStep := len(steps) > 1

	var firstVC *VectorCanvas
	stepData := make([]stepTemplateData, 0, len(steps))
	stepPayloads := make([]embeddedStepPayload, 0, len(steps))

	for i, st := range steps {
		vc := opts.colors.canvas(st)
		if i == 0 {
			firstVC = vc
		}
		svgID := "viz-svg"
		idPrefix := ""
		if multiStep {
			if i > 0 {
				svgID = fmt.Sprintf("viz-svg-%d", i)
			}
			idPrefix = fmt.Sprintf("s%d-", i)
		}
		svgMarkup := vc.ToSVGScoped(svgID, idPrefix)

		changes := make([]ChangeBadge, 0, len(st.Changes))
		for _, ch := range st.Changes {
			changes = append(changes, classifyChange(ch))
		}
		stepData = append(stepData, stepTemplateData{
			Index:   i,
			Number:  i + 1,
			ID:      st.ID,
			Label:   st.Label,
			Title:   st.Title,
			Summary: st.Summary,
			Metrics: st.Metrics,
			Legend:  st.Legend,
			Changes: changes,
			SVG:     template.HTML(svgMarkup),
			Active:  i == 0,
			IsFirst: i == 0,
			IsLast:  i == len(steps)-1,
		})
		stepPayloads = append(stepPayloads, embeddedStepPayload{
			Index:   i,
			ID:      st.ID,
			Label:   st.Label,
			Title:   st.Title,
			Summary: st.Summary,
			Metrics: st.Metrics,
			Legend:  st.Legend,
			Changes: st.Changes,
			Scene:   st.Scene,
		})
	}

	payload := embeddedDataPayload{
		Version: spec.Version,
		Lang:    lang,
		Title:   steps[0].Title,
		Summary: steps[0].Summary,
		UI:      ui,
		Steps:   stepPayloads,
		Scene:   steps[0].Scene,
	}

	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal spec json: %w", err)
	}
	// Prevent </script> breakout inside <script type="application/json">.
	safeJSON := strings.ReplaceAll(string(rawJSON), "</", `\u003c/`)

	model := templateModel{
		Lang:      lang,
		Title:     steps[0].Title,
		Summary:   steps[0].Summary,
		Embed:     opts.Embed,
		MultiStep: multiStep,
		StepCount: len(steps),
		Metrics:   steps[0].Metrics,
		Legend:    steps[0].Legend,
		Flows:     steps[0].Scene.Flows,
		HasFlows:  len(steps[0].Scene.Flows) > 0,
		Changes:   stepData[0].Changes,
		Steps:     stepData,
		UI:        ui,
		DataJSON:  template.JS(safeJSON),
	}

	var buf bytes.Buffer
	player := playerTmpl
	if len(opts.colors) > 0 {
		player = template.Must(template.New("player").Parse(opts.colors.applyTemplate(playerTemplateSrc)))
	}
	if err := player.Execute(&buf, model); err != nil {
		return nil, nil, fmt.Errorf("execute player template: %w", err)
	}
	return buf.Bytes(), firstVC, nil
}

// Run implements `vizctl render-iso` (alias: `iso`).
func Run(args []string, stdout, stderr io.Writer) int {
	var inputPath, outputPath, previewPath, denyList, profile string
	var allowHosts []string
	var embedMode, strict, skipLint, skipLeak, hasDeny bool
	stepIdx := 0

	sc := cli.NewScanner(args)
	for sc.Next() {
		if !sc.IsFlag() {
			if inputPath != "" {
				_, _ = fmt.Fprintln(stderr, "vizctl render-iso: expected a single input spec file")
				return 2
			}
			inputPath = sc.Raw()
			continue
		}
		switch sc.Name() {
		case "-h", "--help":
			_, _ = io.WriteString(stdout, renderUsageText)
			return 0
		case "-o", "--output", "--out":
			v, err := sc.Value()
			if err != nil {
				_, _ = fmt.Fprintln(stderr, "vizctl render-iso: -o requires a file path")
				return 2
			}
			outputPath = v
		case "--profile":
			v, err := sc.NonEmptyValue()
			if err != nil || strings.HasPrefix(v, "-") {
				_, _ = fmt.Fprintln(stderr, "vizctl render-iso: --profile requires a name")
				return 2
			}
			profile = strings.TrimSpace(v)
			if profile == "" {
				_, _ = fmt.Fprintln(stderr, "vizctl render-iso: --profile requires a name")
				return 2
			}
		case "--embed":
			b, err := sc.Bool()
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
				return 2
			}
			embedMode = b
		case "--preview-1x":
			v, err := sc.Value()
			if err != nil {
				_, _ = fmt.Fprintln(stderr, "vizctl render-iso: --preview-1x requires a PNG path")
				return 2
			}
			previewPath = v
		case "--step":
			raw, err := sc.Value()
			if err != nil {
				_, _ = fmt.Fprintln(stderr, "vizctl render-iso: --step requires an integer index")
				return 2
			}
			v, err := strconv.Atoi(raw)
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "vizctl render-iso: invalid --step %q: %v\n", raw, err)
				return 2
			}
			stepIdx = v
		case "--strict":
			b, err := sc.Bool()
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
				return 2
			}
			strict = b
		case "--skip-lint", "--no-lint":
			b, err := sc.Bool()
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
				return 2
			}
			skipLint = b
		case "--skip-leak-check", "--no-leak-check":
			b, err := sc.Bool()
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
				return 2
			}
			skipLeak = b
		case "--deny-list":
			v, err := sc.NonEmptyValue()
			if err != nil {
				_, _ = fmt.Fprintln(stderr, "vizctl render-iso: --deny-list requires a file path")
				return 2
			}
			denyList = v
			hasDeny = true
		case "--allow-host":
			v, err := sc.Value()
			if err != nil {
				_, _ = fmt.Fprintln(stderr, "vizctl render-iso: --allow-host requires a host")
				return 2
			}
			allowHosts = append(allowHosts, v)
		default:
			_, _ = fmt.Fprintf(stderr, "vizctl render-iso: unknown flag %q\n", sc.Raw())
			return 2
		}
	}

	if inputPath == "" || outputPath == "" {
		_, _ = fmt.Fprintln(stderr, "vizctl render-iso: both <spec.iso.json> and -o <out.html> are required")
		_, _ = io.WriteString(stderr, renderUsageText)
		return 2
	}

	data, err := os.ReadFile(inputPath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
		return 2
	}
	spec, err := ParseSpec(data)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
		return 2
	}

	steps := spec.ResolveSteps()
	if stepIdx < 0 || stepIdx >= len(steps) {
		_, _ = fmt.Fprintf(stderr, "vizctl render-iso: --step %d out of range [0..%d]\n", stepIdx, len(steps)-1)
		return 2
	}

	if !skipLint {
		findings := LintSpec(spec)
		for _, f := range findings {
			_, _ = fmt.Fprintf(stderr, "[%s] %s: %s\n", strings.ToUpper(f.Severity), f.Rule, f.Message)
		}
		if hasLintFailures(findings, strict) {
			return 1
		}
	}

	if !skipLeak && hasDeny {
		if err := guardIsoDenyList(denyList, outputPath, previewPath); err != nil {
			_, _ = fmt.Fprintf(stderr, "leak_check: error: %v\n", err)
			return 2
		}
	}

	colors, err := loadProfile(profile)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
		return 1
	}
	htmlBytes, vc, err := RenderHTML(spec, RenderOptions{Embed: embedMode, colors: colors})
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
		return 1
	}

	// Stage HTML in a temp file so a failed leak-check never leaves leaked output at outputPath.
	tmpPath, cleanup, err := fileutil.StageFile(outputPath, htmlBytes)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
		return 1
	}
	defer cleanup()

	if !skipLeak {
		scanPath := tmpPath
		if ext := strings.ToLower(filepath.Ext(tmpPath)); ext != ".html" && ext != ".htm" {
			scanFile, err := os.CreateTemp("", "vizctl-iso-scan-*.html")
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
				return 1
			}
			scanPath = scanFile.Name()
			defer func() { _ = os.Remove(scanPath) }()
			if _, err := scanFile.Write(htmlBytes); err != nil {
				_ = scanFile.Close()
				_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
				return 1
			}
			if err := scanFile.Close(); err != nil {
				_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
				return 1
			}
		}
		leakArgs := []string{inputPath, scanPath}
		if hasDeny {
			leakArgs = append(leakArgs, "--deny-list", denyList)
		}
		for _, h := range allowHosts {
			leakArgs = append(leakArgs, "--allow-host", h)
		}
		var leakOut bytes.Buffer
		if code := leakcheck.Run(leakArgs, &leakOut, stderr); code != 0 {
			_, _ = io.Copy(stderr, &leakOut)
			return code
		}
	}

	if err := fileutil.CommitFile(tmpPath, outputPath); err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
		return 1
	}

	if previewPath != "" {
		previewVC := vc
		if stepIdx != 0 {
			previewVC = colors.canvas(steps[stepIdx])
		}
		pngBytes, w, h, err := previewVC.RenderPreviewPNG(context.Background())
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "vizctl render-iso: preview-1x failed: %v\n", err)
			return 1
		}
		if err := os.MkdirAll(filepath.Dir(previewPath), 0o755); err != nil {
			_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
			return 1
		}
		if err := os.WriteFile(previewPath, pngBytes, 0o644); err != nil {
			_, _ = fmt.Fprintf(stderr, "vizctl render-iso: %v\n", err)
			return 1
		}
		if len(steps) > 1 {
			_, _ = fmt.Fprintf(stdout, "rendered %s (%d bytes, %d steps) + preview %s (step %d, %dx%d)\n", outputPath, len(htmlBytes), len(steps), previewPath, stepIdx, w, h)
		} else {
			_, _ = fmt.Fprintf(stdout, "rendered %s (%d bytes) + preview %s (%dx%d)\n", outputPath, len(htmlBytes), previewPath, w, h)
		}
		return 0
	}

	if len(steps) > 1 {
		_, _ = fmt.Fprintf(stdout, "rendered %s (%d bytes, %d steps)\n", outputPath, len(htmlBytes), len(steps))
	} else {
		_, _ = fmt.Fprintf(stdout, "rendered %s (%d bytes)\n", outputPath, len(htmlBytes))
	}
	return 0
}

func guardIsoDenyList(denyPath string, targets ...string) error {
	denyAbs, err := filepath.Abs(denyPath)
	if err != nil {
		return err
	}
	denyReal := filepath.Clean(denyAbs)
	if resolved, err := filepath.EvalSymlinks(denyAbs); err == nil {
		denyReal = filepath.Clean(resolved)
	}
	denyInfo, denyStatErr := os.Stat(denyPath)
	for _, target := range targets {
		if target == "" {
			continue
		}
		tAbs, err := filepath.Abs(target)
		if err != nil {
			continue
		}
		if filepath.Clean(tAbs) == filepath.Clean(denyAbs) {
			return fmt.Errorf("deny-list '%s' matches output path '%s'; keep the deny-list outside output paths", denyPath, target)
		}
		tReal := filepath.Clean(tAbs)
		if resolved, err := filepath.EvalSymlinks(tAbs); err == nil {
			tReal = filepath.Clean(resolved)
		}
		if tReal == denyReal {
			return fmt.Errorf("deny-list '%s' matches output path '%s'; keep the deny-list outside output paths", denyPath, target)
		}
		if denyStatErr == nil {
			if tInfo, err := os.Stat(target); err == nil && os.SameFile(denyInfo, tInfo) {
				return fmt.Errorf("deny-list '%s' matches output path '%s'; keep the deny-list outside output paths", denyPath, target)
			}
		}
	}
	return nil
}
