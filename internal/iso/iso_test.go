package iso

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/alexrios/vizctl/internal/leakcheck"
	"github.com/alexrios/vizctl/internal/palette"
)

const sampleCheckoutJSON = `{
  "version": 1,
  "title": "Checkout API with cache-aside",
  "summary": "Reads hit Redis before falling back to Postgres.",
  "metrics": [
    { "label": "p95", "value": "40 ms", "tone": "ok" },
    { "label": "DB CPU", "value": "25%", "tone": "neutral" }
  ],
  "legend": [
    { "kind": "sync", "label": "Sync request" },
    { "kind": "async", "label": "Fallback query" },
    { "kind": "added", "label": "Added cache" }
  ],
  "scene": {
    "zones": [
      { "id": "vpc", "label": "Production VPC", "members": ["app", "cache", "db"] }
    ],
    "entities": [
      { "id": "client", "kind": "client",  "label": "Browser",  "x": 0, "y": 1, "detail": "GET /cart via HTTPS" },
      { "id": "lb",     "kind": "lb",      "label": "ALB",      "x": 2, "y": 1, "detail": "TLS termination" },
      { "id": "app",    "kind": "service", "label": "API",      "x": 4, "y": 1, "replicas": 2, "detail": "Stateless API" },
      { "id": "cache",  "kind": "cache",   "label": "Redis",    "x": 6, "y": 0, "delta": "added", "detail": "TTL 60s" },
      { "id": "db",     "kind": "db",      "label": "Postgres", "x": 6, "y": 2, "detail": "Source of truth" }
    ],
    "links": [
      { "id": "c-lb", "from": "client", "to": "lb",    "protocol": "HTTPS", "style": "sync" },
      { "id": "lb-a", "from": "lb",     "to": "app",   "protocol": "HTTP",  "style": "sync" },
      { "id": "a-c",  "from": "app",    "to": "cache", "protocol": "RESP",  "style": "sync",  "bend": "x-first" },
      { "id": "a-db", "from": "app",    "to": "db",    "protocol": "SQL",   "style": "async", "bend": "y-first" }
    ],
    "flows": [
      { "id": "hit",  "label": "Cache hit (85%)",  "route": ["c-lb", "lb-a", "a-c"],  "tone": "primary",   "rate": 0.85, "bounce": true },
      { "id": "miss", "label": "Cache miss (15%)", "route": ["c-lb", "lb-a", "a-db"], "tone": "secondary", "rate": 0.15, "bounce": true }
    ]
  }
}`

const sampleEvolutionV2JSON = `{
  "version": 2,
  "lang": "pt-BR",
  "title": "Evolução do Checkout",
  "legend": [
    { "kind": "sync", "label": "Síncrono" },
    { "kind": "async", "label": "Assíncrono" },
    { "kind": "added", "label": "Adicionado" }
  ],
  "steps": [
    {
      "id": "s1",
      "label": "Base",
      "title": "Servidor único",
      "summary": "API fala direto com Postgres.",
      "metrics": [{ "label": "p95", "value": "450 ms", "tone": "danger" }],
      "scene": {
        "entities": [
          { "id": "client", "kind": "client", "label": "Web", "sublabel": "SPA", "x": 0, "y": 1 },
          { "id": "api", "kind": "service", "label": "API", "sublabel": "monólito", "x": 2, "y": 1, "badge": { "text": "CPU 92%", "tone": "danger" } },
          { "id": "db", "kind": "db", "label": "Postgres", "x": 4, "y": 1 }
        ],
        "links": [
          { "id": "c-a", "from": "client", "to": "api", "protocol": "HTTPS", "style": "sync" },
          { "id": "a-d", "from": "api", "to": "db", "protocol": "SQL", "style": "sync" }
        ],
        "flows": [
          { "id": "req", "label": "Checkout", "route": ["c-a", "a-d"], "tone": "primary", "rate": 0.8 }
        ]
      }
    },
    {
      "id": "s2",
      "label": "Cache",
      "title": "+ Cache Redis",
      "summary": "Leituras quentes saem do Redis.",
      "changes": ["+ Redis (TTL 60s)", "~ API stateless"],
      "metrics": [{ "label": "p95", "value": "40 ms", "tone": "ok" }],
      "scene": {
        "entities": [
          { "id": "client", "kind": "client", "label": "Web", "sublabel": "SPA", "x": 0, "y": 1 },
          { "id": "api", "kind": "service", "label": "API", "sublabel": "stateless", "replicas": 2, "delta": "modified", "x": 2, "y": 1 },
          { "id": "redis", "kind": "cache", "label": "Redis", "sublabel": "TTL 60s", "delta": "added", "badge": { "text": "hit 85%", "tone": "ok" }, "x": 4, "y": 0 },
          { "id": "db", "kind": "db", "label": "Postgres", "x": 4, "y": 2 }
        ],
        "links": [
          { "id": "c-a", "from": "client", "to": "api", "protocol": "HTTPS", "style": "sync" },
          { "id": "a-r", "from": "api", "to": "redis", "protocol": "RESP", "style": "sync" },
          { "id": "a-d", "from": "api", "to": "db", "protocol": "SQL", "style": "async", "bend": "y-first" }
        ],
        "flows": [
          { "id": "hit", "label": "Hit (85%)", "route": ["c-a", "a-r"], "tone": "ok", "rate": 0.85 },
          { "id": "miss", "label": "Miss (15%)", "route": ["c-a", "a-d"], "tone": "secondary", "rate": 0.2 }
        ]
      }
    }
  ]
}`

func TestLintValidSpec(t *testing.T) {
	spec, err := ParseSpec([]byte(sampleCheckoutJSON))
	if err != nil {
		t.Fatalf("ParseSpec failed: %v", err)
	}
	findings := LintSpec(spec)
	if len(findings) != 0 {
		t.Fatalf("expected 0 findings, got %+v", findings)
	}
}

func TestLintCatchesErrorsI1ToI4(t *testing.T) {
	bad := `{
		"version": 99,
		"title": "",
		"scene": {
			"zones": [{"id": "z1", "label": "Z", "members": ["missing"]}],
			"entities": [
				{"id": "a", "kind": "service", "label": "A", "x": 1, "y": 1},
				{"id": "b", "kind": "service", "label": "B", "x": 1.1, "y": 1.1}
			],
			"links": [
				{"id": "l1", "from": "a", "to": "ghost", "style": "sync"},
				{"id": "l2", "from": "a", "to": "b", "style": "async"}
			],
			"flows": [
				{"id": "f1", "label": "F", "route": ["l2", "l1"]}
			]
		}
	}`
	spec, err := ParseSpec([]byte(bad))
	if err != nil {
		t.Fatalf("ParseSpec failed: %v", err)
	}
	findings := LintSpec(spec)
	rules := map[string]bool{}
	for _, f := range findings {
		rules[f.Rule] = true
	}
	for _, want := range []string{"I1", "I2", "I3", "I4"} {
		if !rules[want] {
			t.Errorf("expected rule %s in findings, got %+v", want, findings)
		}
	}
}

func TestRenderHTMLPreviewAndLeakCheck(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "checkout.iso.json")
	outHTML := filepath.Join(dir, "checkout.html")
	outPNG := filepath.Join(dir, "checkout-1x.png")

	if err := os.WriteFile(inPath, []byte(sampleCheckoutJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := Run([]string{inPath, "-o", outHTML, "--preview-1x", outPNG}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("render-iso failed (code=%d): stderr=%s", code, stderr.String())
	}

	htmlData, err := os.ReadFile(outHTML)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(htmlData, []byte(`id="viz-svg"`)) || !bytes.Contains(htmlData, []byte(`vizctl:resize`)) {
		t.Fatalf("generated HTML missing expected SVG or resize contract")
	}
	// Single-state v1 spec must hide stepper chrome.
	if bytes.Contains(htmlData, []byte(`id="viz-stepper"`)) || bytes.Contains(htmlData, []byte(`id="viz-changes"`)) {
		t.Fatalf("single-state v1 HTML should not emit stepper chrome")
	}

	// Verify leak-check explicitly passes on the rendered HTML.
	var leakOut, leakErr bytes.Buffer
	if lc := leakcheck.Run([]string{outHTML}, &leakOut, &leakErr); lc != 0 {
		t.Fatalf("leak-check failed on generated HTML: %s %s", leakOut.String(), leakErr.String())
	}

	// Verify 1x PNG is valid and <= 700 px wide.
	pngData, err := os.ReadFile(outPNG)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(pngData))
	if err != nil {
		t.Fatalf("invalid PNG output: %v", err)
	}
	if img.Bounds().Dx() > 700 || img.Bounds().Dx() < 100 || img.Bounds().Dy() < 100 {
		t.Fatalf("unexpected 1x PNG dimensions: %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestMultiStepV2LintRenderAndStepPreview(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "evo.iso.json")
	outHTML := filepath.Join(dir, "evo.html")
	outPNG0 := filepath.Join(dir, "evo-s0.png")
	outPNG1 := filepath.Join(dir, "evo-s1.png")

	if err := os.WriteFile(inPath, []byte(sampleEvolutionV2JSON), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{inPath, "-o", outHTML, "--step", "0", "--preview-1x", outPNG0}, &stdout, &stderr); code != 0 {
		t.Fatalf("render-iso --step 0 failed (code=%d): stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{inPath, "-o", outHTML, "--step", "1", "--preview-1x", outPNG1}, &stdout, &stderr); code != 0 {
		t.Fatalf("render-iso --step 1 failed (code=%d): stderr=%s", code, stderr.String())
	}

	htmlData, err := os.ReadFile(outHTML)
	if err != nil {
		t.Fatal(err)
	}
	htmlStr := string(htmlData)
	for _, want := range []string{
		`lang="pt-BR"`,
		`id="viz-stepper"`,
		`data-step-index="0"`,
		`data-step-index="1"`,
		`id="s0-link-`,
		`id="s1-link-`,
		`Todos os fluxos`,
		`Pausar`,
		`Anterior`,
		`Próximo`,
		`Inspetor`,
		`Escuro`,
		`rgba(245, 185, 66`,
		`pointer-events: bounding-box`,
		`pointer-events: none`,
		`iso-sublabel-text`,
		`iso-badge-bg`,
		`iso-badge-tone-danger`,
		`iso-badge-tone-ok`,
	} {
		if !strings.Contains(htmlStr, want) {
			t.Errorf("multi-step pt-BR HTML missing %q", want)
		}
	}
	if strings.Contains(htmlStr, "transition: filter") {
		t.Errorf("generated HTML must not contain transition: filter")
	}

	var leakOut, leakErr bytes.Buffer
	if lc := leakcheck.Run([]string{outHTML}, &leakOut, &leakErr); lc != 0 {
		t.Fatalf("leak-check failed on multi-step HTML: %s %s", leakOut.String(), leakErr.String())
	}

	png0, err := os.ReadFile(outPNG0)
	if err != nil {
		t.Fatal(err)
	}
	png1, err := os.ReadFile(outPNG1)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(png0, png1) {
		t.Fatalf("--step 0 and --step 1 produced identical PNG bytes")
	}
	for i, raw := range [][]byte{png0, png1} {
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("step %d PNG decode failed: %v", i, err)
		}
		if img.Bounds().Dx() > 700 || img.Bounds().Dx() < 100 || img.Bounds().Dy() < 100 {
			t.Fatalf("step %d unexpected PNG dimensions: %dx%d", i, img.Bounds().Dx(), img.Bounds().Dy())
		}
	}
}

func TestStepFlagOutOfRange(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "checkout.iso.json")
	outHTML := filepath.Join(dir, "checkout.html")
	if err := os.WriteFile(inPath, []byte(sampleCheckoutJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, badStep := range []string{"-1", "2", "abc"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{inPath, "-o", outHTML, "--step", badStep}, &stdout, &stderr); code != 2 {
			t.Errorf("--step %s expected exit 2, got %d (stderr=%s)", badStep, code, stderr.String())
		}
	}
}

func TestAutoLayoutZeroCollisions(t *testing.T) {
	autoJSON := `{
		"version": 1,
		"layout": "auto",
		"title": "Auto-layout microservices",
		"scene": {
			"entities": [
				{ "id": "client", "kind": "client", "label": "Browser" },
				{ "id": "gw", "kind": "lb", "label": "Gateway" },
				{ "id": "orders", "kind": "service", "label": "Orders", "sublabel": "Go" },
				{ "id": "billing", "kind": "service", "label": "Billing", "sublabel": "Go" },
				{ "id": "queue", "kind": "queue", "label": "Events" },
				{ "id": "db", "kind": "db", "label": "Postgres" }
			],
			"links": [
				{ "id": "c-g", "from": "client", "to": "gw", "protocol": "HTTPS" },
				{ "id": "g-o", "from": "gw", "to": "orders", "protocol": "gRPC" },
				{ "id": "g-b", "from": "gw", "to": "billing", "protocol": "gRPC" },
				{ "id": "o-q", "from": "orders", "to": "queue", "style": "async" },
				{ "id": "b-d", "from": "billing", "to": "db", "protocol": "SQL" }
			]
		}
	}`
	spec, err := ParseSpec([]byte(autoJSON))
	if err != nil {
		t.Fatalf("ParseSpec failed: %v", err)
	}
	findings := LintSpec(spec)
	for _, f := range findings {
		if f.Rule == "I3" || f.Severity == "error" {
			t.Fatalf("unexpected lint finding for auto-layout spec: %+v", findings)
		}
	}
	steps := spec.ResolveSteps()
	if len(steps) != 1 {
		t.Fatalf("expected 1 resolved step, got %d", len(steps))
	}
	vc := BuildStepCanvas(steps[0])
	pngBytes, w, h, err := vc.RenderPreviewPNG(context.Background())
	if err != nil {
		t.Fatalf("RenderPreviewPNG failed: %v", err)
	}
	if len(pngBytes) == 0 || w > 700 || h <= 0 {
		t.Fatalf("unexpected auto-layout PNG result: len=%d %dx%d", len(pngBytes), w, h)
	}
}

func TestSublabelAndBadgeSVGRendering(t *testing.T) {
	spec := &Spec{
		Version: 1,
		Title:   "Sublabel and badge test",
		Scene: Scene{
			Entities: []Entity{
				{
					ID:       "api",
					Kind:     "service",
					Label:    "Checkout API",
					Sublabel: "Go 1.27 · stateless",
					Delta:    "added",
					Badge:    &EntityBadge{Text: "p95 40ms", Tone: "ok"},
					X:        FloatPtr(0),
					Y:        FloatPtr(0),
				},
			},
		},
	}
	spec.normalize()
	vc := BuildSceneCanvas(spec)
	svg := vc.ToSVG()
	for _, want := range []string{
		`class="iso-sublabel-text"`,
		`Go 1.27 · stateless`,
		`class="iso-badge-bg iso-badge-tone-ok"`,
		`class="iso-badge-text iso-badge-tone-ok"`,
		`p95 40ms`,
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG missing %q", want)
		}
	}

	// Verify badge bottom clears the top of the delta circle when both are present.
	var deltaTopY, badgeBottomY float64
	foundDelta, foundBadge := false, false
	for _, it := range vc.Items {
		if strings.Contains(it.Class, "iso-delta-badge") {
			deltaTopY = it.CY - it.RY
			foundDelta = true
		}
		if strings.Contains(it.Class, "iso-badge-bg") {
			badgeBottomY = it.Y + it.H
			foundBadge = true
		}
	}
	if !foundDelta || !foundBadge {
		t.Fatalf("expected both delta and floating badge items (foundDelta=%v foundBadge=%v)", foundDelta, foundBadge)
	}
	if badgeBottomY >= deltaTopY {
		t.Errorf("floating badge bottom (%.1f) overlaps delta badge top (%.1f)", badgeBottomY, deltaTopY)
	}

	if pngBytes, w, h, err := vc.RenderPreviewPNG(context.Background()); err != nil || len(pngBytes) == 0 || w > 700 || h <= 0 {
		t.Fatalf("RenderPreviewPNG failed: err=%v len=%d %dx%d", err, len(pngBytes), w, h)
	}
}

func TestXSSEscapingInEmbeddedJSON(t *testing.T) {
	spec, err := ParseSpec([]byte(sampleCheckoutJSON))
	if err != nil {
		t.Fatal(err)
	}
	spec.Scene.Entities[0].Detail = `</script><script>alert(1)</script>`
	htmlBytes, _, err := RenderHTML(spec, RenderOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(htmlBytes, []byte(`</script><script>alert(1)`)) {
		t.Fatalf("unescaped </script> leaked into HTML output")
	}
	if !bytes.Contains(htmlBytes, []byte(`\u003c/script>`)) {
		t.Fatalf("expected escaped closing tag in embedded JSON")
	}
}

func TestAllSevenPrimitivesRenderToPNG(t *testing.T) {
	spec := &Spec{
		Version: 1,
		Title:   "All 7 primitives",
		Scene: Scene{
			Entities: []Entity{
				{ID: "c", Kind: "client", Label: "Client", X: FloatPtr(0), Y: FloatPtr(0)},
				{ID: "l", Kind: "lb", Label: "LB", X: FloatPtr(2), Y: FloatPtr(0)},
				{ID: "s", Kind: "service", Label: "Service", X: FloatPtr(4), Y: FloatPtr(0), Replicas: 3},
				{ID: "d", Kind: "db", Label: "DB", X: FloatPtr(0), Y: FloatPtr(2), Delta: "modified"},
				{ID: "k", Kind: "cache", Label: "Cache", X: FloatPtr(2), Y: FloatPtr(2), Delta: "added"},
				{ID: "q", Kind: "queue", Label: "Queue", X: FloatPtr(4), Y: FloatPtr(2), Delta: "fault"},
				{ID: "x", Kind: "external", Label: "External", X: FloatPtr(6), Y: FloatPtr(1), Delta: "removed"},
			},
			Links: []Link{
				{ID: "cl", From: "c", To: "l", Protocol: "HTTPS", Style: "sync"},
				{ID: "ls", From: "l", To: "s", Protocol: "gRPC", Style: "sync"},
				{ID: "sq", From: "s", To: "q", Protocol: "AMQP", Style: "async"},
			},
		},
	}
	spec.normalize()
	vc := BuildSceneCanvas(spec)
	pngBytes, w, h, err := vc.RenderPreviewPNG(context.Background())
	if err != nil {
		t.Fatalf("RenderPreviewPNG failed: %v", err)
	}
	if len(pngBytes) == 0 || w > 700 || h <= 0 {
		t.Fatalf("unexpected PNG result: len=%d %dx%d", len(pngBytes), w, h)
	}
}

func TestPaletteWCAGContrast(t *testing.T) {
	check := func(name, fg, bg string, minRatio float64) {
		t.Helper()
		r := contrastRatioHex(fg, bg)
		if r < minRatio {
			t.Errorf("%s contrast(%s on %s) = %.2f < %.2f", name, fg, bg, r, minRatio)
		}
	}

	// Light palette WCAG checks.
	check("light ink on canvas", LightPalette.Ink, LightPalette.CanvasBg, 4.5)
	check("light muted on canvas", LightPalette.InkMuted, LightPalette.CanvasBg, 4.5)
	check("light ink on pill", LightPalette.Ink, LightPalette.PillBg, 4.5)
	check("light sync link on canvas", LightPalette.LinkSync, LightPalette.CanvasBg, 3.0)
	check("light async link on canvas", LightPalette.LinkAsync, LightPalette.CanvasBg, 3.0)
	check("light primary on canvas", LightPalette.Primary, LightPalette.CanvasBg, 3.0)
	check("light secondary on canvas", LightPalette.Secondary, LightPalette.CanvasBg, 3.0)
	check("light ok on canvas", LightPalette.Ok, LightPalette.CanvasBg, 4.5)
	check("light danger on canvas", LightPalette.Danger, LightPalette.CanvasBg, 4.5)

	// Dark palette WCAG checks.
	check("dark ink on canvas", DarkPalette.Ink, DarkPalette.CanvasBg, 4.5)
	check("dark muted on canvas", DarkPalette.InkMuted, DarkPalette.CanvasBg, 4.5)
	check("dark ink on pill", DarkPalette.Ink, DarkPalette.PillBg, 4.5)
	check("dark sync link on canvas", DarkPalette.LinkSync, DarkPalette.CanvasBg, 3.0)
	check("dark async link on canvas", DarkPalette.LinkAsync, DarkPalette.CanvasBg, 3.0)
	check("dark primary on canvas", DarkPalette.Primary, DarkPalette.CanvasBg, 3.0)
	check("dark secondary on canvas", DarkPalette.Secondary, DarkPalette.CanvasBg, 3.0)
	check("dark ok on canvas", DarkPalette.Ok, DarkPalette.CanvasBg, 4.5)
	check("dark danger on canvas", DarkPalette.Danger, DarkPalette.CanvasBg, 4.5)

	// Floating badge WCAG checks across all tones in light and dark themes.
	for _, tone := range []string{"neutral", "ok", "warn", "danger", "primary", "secondary"} {
		lBg, _, lInk := badgeLightColors(tone)
		check("light badge "+tone, lInk, lBg, 4.5)
		dBg, _, dInk := badgeDarkColors(tone)
		check("dark badge "+tone, dInk, dBg, 4.5)
	}

	// Verify semantic flow hues via internal/palette (Machado 2009 CVD + OKLab + contrast).
	// LightPalette must pass every check cleanly (ok=true, zero WARN/FAIL); DarkPalette
	// uses higher-L hues for dark-mode legibility and must pass CVD floor + surface contrast.
	for _, tc := range []struct {
		name      string
		mode      string
		surface   string
		colors    []string
		strictAll bool
	}{
		{"light semantic", "light", LightPalette.CanvasBg, []string{LightPalette.Primary, LightPalette.Secondary, LightPalette.Ok}, true},
		{"dark semantic", "dark", DarkPalette.CanvasBg, []string{DarkPalette.Primary, DarkPalette.Secondary, DarkPalette.Ok}, false},
	} {
		var out, errBuf bytes.Buffer
		args := []string{strings.Join(tc.colors, ","), "--mode", tc.mode, "--surface", tc.surface, "--pairs", "all", "--format", "json"}
		_ = palette.Run(args, &out, &errBuf)
		var res struct {
			OK     bool `json:"ok"`
			Checks []struct {
				Status string `json:"status"`
				Name   string `json:"name"`
				Detail string `json:"detail"`
			} `json:"checks"`
		}
		if err := json.Unmarshal(out.Bytes(), &res); err != nil {
			t.Fatalf("%s palette JSON parse failed: %v (out=%s err=%s)", tc.name, err, out.String(), errBuf.String())
		}
		if tc.strictAll && !res.OK {
			t.Errorf("%s failed full OKLab/CVD validation: %s", tc.name, out.String())
		}
		foundCVD, foundContrast := false, false
		for _, c := range res.Checks {
			if tc.strictAll && c.Status != "PASS" {
				t.Errorf("%s check %q = %s (%s), want PASS", tc.name, c.Name, c.Status, c.Detail)
			}
			if c.Name == "Separação CVD" {
				foundCVD = true
				if c.Status == "FAIL" {
					t.Errorf("%s failed Machado 2009 CVD check: %s", tc.name, c.Detail)
				}
			}
			if c.Name == "Contraste vs superfície" {
				foundContrast = true
				if c.Status == "FAIL" {
					t.Errorf("%s failed surface contrast check: %s", tc.name, c.Detail)
				}
			}
		}
		if !foundCVD || !foundContrast {
			t.Errorf("%s missing expected checks (foundCVD=%v foundContrast=%v) in %s", tc.name, foundCVD, foundContrast, out.String())
		}
	}
}

func TestRenderIsoLeakCheckNoFileLeftOnFailureAndAliases(t *testing.T) {
	dir := t.TempDir()
	leakedSpec := strings.Replace(sampleCheckoutJSON, "TTL 60s", "leaked secret ghp_1234567890abcdefghijklmnopqrstuv", 1)
	inPath := filepath.Join(dir, "leaked.iso.json")
	outHTML := filepath.Join(dir, "should-not-exist.html")
	if err := os.WriteFile(inPath, []byte(leakedSpec), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	code := Run([]string{inPath, "--out", outHTML, "--no-lint"}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected leak-check to block leaked spec")
	}
	if _, err := os.Stat(outHTML); !os.IsNotExist(err) {
		t.Fatalf("expected %s not to exist after leak-check failure, stat err=%v", outHTML, err)
	}

	// --no-leak-check + --out aliases allow explicit bypass.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{inPath, "--out", outHTML, "--no-lint", "--no-leak-check"}, &stdout, &stderr); code != 0 {
		t.Fatalf("expected exit 0 with --no-leak-check alias, got %d (stderr=%s)", code, stderr.String())
	}
	if _, err := os.Stat(outHTML); err != nil {
		t.Fatalf("expected %s to exist after --no-leak-check: %v", outHTML, err)
	}

	// Missing input / invalid JSON exit 2 on both render-iso and lint-iso.
	missing := filepath.Join(dir, "missing.iso.json")
	if code := Run([]string{missing, "-o", filepath.Join(dir, "x.html")}, &stdout, &stderr); code != 2 {
		t.Errorf("render-iso missing file exit = %d, want 2", code)
	}
	if code := RunLint([]string{missing}, &stdout, &stderr); code != 2 {
		t.Errorf("lint-iso missing file exit = %d, want 2", code)
	}
	badJSON := filepath.Join(dir, "bad.iso.json")
	if err := os.WriteFile(badJSON, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{badJSON, "-o", filepath.Join(dir, "x.html")}, &stdout, &stderr); code != 2 {
		t.Errorf("render-iso bad JSON exit = %d, want 2", code)
	}
	if code := RunLint([]string{badJSON}, &stdout, &stderr); code != 2 {
		t.Errorf("lint-iso bad JSON exit = %d, want 2", code)
	}
}

func TestToSVGScopedDoesNotCorruptTextLabels(t *testing.T) {
	vc := &VectorCanvas{
		ViewBox: rect{MinX: 0, MinY: 0, MaxX: 200, MaxY: 100},
		Bg:      "#FFFFFF",
		Items: []VectorItem{
			{Kind: "text", X: 10, Y: 20, FontSize: 12, Fill: "#111111", Text: `id="iso-foo" id="link-bar"`},
		},
	}
	svg := vc.ToSVGScoped("viz-svg-1", "s1-")
	if !strings.Contains(svg, `id="iso-foo" id="link-bar"`) && !strings.Contains(svg, `id=&#34;iso-foo&#34;`) {
		t.Fatalf("unexpected SVG text output: %s", svg)
	}
	if strings.Contains(svg, `s1-iso-foo`) || strings.Contains(svg, `s1-link-bar`) {
		t.Fatalf("ToSVGScoped corrupted literal text content: %s", svg)
	}
	if !strings.Contains(svg, `id="s1-viz-packets"`) {
		t.Fatalf("expected scoped viz-packets id, got: %s", svg)
	}
}

func contrastRatioHex(h1, h2 string) float64 {
	lum := func(hex string) float64 {
		raw := strings.TrimPrefix(hex, "#")
		var c [3]float64
		for i := range 3 {
			v, _ := strconv.ParseUint(raw[i*2:i*2+2], 16, 8)
			s := float64(v) / 255.0
			if s <= 0.04045 {
				c[i] = s / 12.92
			} else {
				c[i] = math.Pow((s+0.055)/1.055, 2.4)
			}
		}
		return 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
	}
	l1, l2 := lum(h1), lum(h2)
	hi, lo := max(l1, l2), min(l1, l2)
	return (hi + 0.05) / (lo + 0.05)
}
