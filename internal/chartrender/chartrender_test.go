package chartrender

import (
	"bytes"
	"encoding/xml"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const canonicalSpecWithCSV = `{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": {
    "text": "MAU cresceu 13% entre março e agosto",
    "subtitle": "Usuários ativos por mês. Fonte: analytics.mau, 08/09/2026"
  },
  "data": {"url": "mau.csv", "format": {"parse": {"mes": "date:'%Y-%m-%d'"}}},
  "mark": "bar",
  "encoding": {
    "x": {
      "field": "mes",
      "type": "ordinal",
      "timeUnit": "yearmonth",
      "axis": {"title": null, "format": "%b/%y"}
    },
    "y": {
      "field": "mau",
      "type": "quantitative",
      "axis": {"title": "Usuários ativos (un)", "format": ",.0f"}
    }
  }
}`

const canonicalMAUCSV = `mes,mau
2026-03-01,10000
2026-04-01,10400
2026-05-01,10735
2026-06-01,10900
2026-07-01,11120
2026-08-01,11300
`

func TestMain(m *testing.M) {
	tmp, err := os.MkdirTemp("", "vizctl-chartrender-test-*")
	if err != nil {
		panic(err)
	}
	_ = os.Setenv("XDG_CONFIG_HOME", tmp)
	for _, k := range []string{"VIZCTL_PROFILE", "VIZCTL_TOKENS_FILE", "VIZCTL_THEME_FILE", "VIZCTL_THEME_DARK_FILE"} {
		_ = os.Unsetenv(k)
	}
	code := m.Run()
	_ = os.RemoveAll(tmp)
	os.Exit(code)
}

func TestRenderChartSVGAndPNGWithCSVLocaleAndThemes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	specPath := filepath.Join(dir, "mau.vl.json")
	csvPath := filepath.Join(dir, "mau.csv")
	if err := os.WriteFile(specPath, []byte(canonicalSpecWithCSV), 0o644); err != nil {
		t.Fatalf("write spec: %v", err)
	}
	if err := os.WriteFile(csvPath, []byte(canonicalMAUCSV), 0o644); err != nil {
		t.Fatalf("write csv: %v", err)
	}

	t.Run("render light SVG with CSV data.url and pt-BR locale", func(t *testing.T) {
		t.Parallel()
		outSVG := filepath.Join(t.TempDir(), "mau.svg")
		var stdout, stderr bytes.Buffer
		// Positional spec before flags matching documented CLI usage!
		code := Run([]string{specPath, "-o", outSVG}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("Run() = %d, want 0; stderr=%q stdout=%q", code, stderr.String(), stdout.String())
		}
		if got := strings.TrimSpace(stdout.String()); got != outSVG+" escrito" {
			t.Fatalf("stdout = %q, want %q", got, outSVG+" escrito")
		}

		svgBytes, err := os.ReadFile(outSVG)
		if err != nil {
			t.Fatalf("read svg: %v", err)
		}
		// Verify well-formed XML.
		dec := xml.NewDecoder(bytes.NewReader(svgBytes))
		for {
			if _, err := dec.Token(); err != nil {
				if err.Error() == "EOF" {
					break
				}
				t.Fatalf("invalid SVG XML: %v", err)
			}
		}

		svgStr := string(svgBytes)
		for _, want := range []string{
			"<svg",
			"#FFFFFF", // light surface from active theme
			"mai/26",  // pt-BR shortMonths ("mai" instead of "May")
			"ago/26",  // pt-BR shortMonths ("ago" instead of "Aug")
			"10.000",  // pt-BR thousands separator "."
		} {
			if !strings.Contains(svgStr, want) {
				t.Errorf("SVG missing expected substring %q", want)
			}
		}
	})

	t.Run("render dark PNG at scale 1 vs scale 2 verifies 2x raster dimensions", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		outSVGDark := filepath.Join(tmp, "dark.svg")
		var out1, err1 bytes.Buffer
		if code := Run([]string{specPath, "-o", outSVGDark, "--dark"}, &out1, &err1); code != 0 {
			t.Fatalf("dark SVG Run() = %d; stderr=%q", code, err1.String())
		}
		darkSVGBytes, err := os.ReadFile(outSVGDark)
		if err != nil {
			t.Fatalf("read dark svg: %v", err)
		}
		darkBG := "#0F172A"
		if strings.Contains(string(darkSVGBytes), "#1A1A3B") {
			darkBG = "#1A1A3B"
		}
		if !strings.Contains(string(darkSVGBytes), darkBG) {
			t.Fatalf("dark SVG missing dark background (%s)", darkBG)
		}

		outPNG1x := filepath.Join(tmp, "mau-1x.png")
		outPNG2x := filepath.Join(tmp, "mau-2x.png")
		var outBuf, errBuf bytes.Buffer
		if code := Run([]string{specPath, "-o", outPNG1x, "--scale", "1", "--dark"}, &outBuf, &errBuf); code != 0 {
			t.Fatalf("1x PNG Run() = %d; stderr=%q", code, errBuf.String())
		}
		outBuf.Reset()
		errBuf.Reset()
		if code := Run([]string{specPath, "-o", outPNG2x, "--scale", "2", "--dark"}, &outBuf, &errBuf); code != 0 {
			t.Fatalf("2x PNG Run() = %d; stderr=%q", code, errBuf.String())
		}

		img1, w1, h1 := decodePNG(t, outPNG1x)
		img2, w2, h2 := decodePNG(t, outPNG2x)
		_ = img1
		if w2 != w1*2 || h2 != h1*2 {
			t.Fatalf("expected 2x dimensions (%dx%d), got 1x=%dx%d and 2x=%dx%d", w1*2, h1*2, w1, h1, w2, h2)
		}

		// Corner pixel of --dark PNG should match the active dark background (#0F172A default or custom overlay).
		r, g, b, a := img2.At(2, 2).RGBA()
		isDefaultDark := r>>8 == 0x0F && g>>8 == 0x17 && b>>8 == 0x2A
		isCustomDark := r>>8 == 0x1A && g>>8 == 0x1A && b>>8 == 0x3B
		if (!isDefaultDark && !isCustomDark) || a>>8 != 0xFF {
			t.Fatalf("expected top-left dark background (#0F172A or #1A1A3B), got RGBA(%d,%d,%d,%d)", r>>8, g>>8, b>>8, a>>8)
		}
	})
}

func TestRenderChartEdgeCases(t *testing.T) {
	t.Parallel()

	t.Run("spec config overrides theme and missing Outfit warns on stderr", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		specPath := filepath.Join(tmp, "override.vl.json")
		// Spec explicitly sets background #ABCDEF (must win over theme #FFFFFF) and nested layer JSON data.url.
		dataJSON := filepath.Join(tmp, "pts.json")
		if err := os.WriteFile(dataJSON, []byte(`[{"k":"A","v":12.5},{"k":"B","v":25.0}]`), 0o644); err != nil {
			t.Fatal(err)
		}
		spec := `{
  "title": "Spec vence config do tema",
  "config": {"background": "#ABCDEF", "font": "Outfit"},
  "layer": [{
    "data": {"url": "pts.json"},
    "mark": "bar",
    "encoding": {
      "x": {"field": "k", "type": "nominal"},
      "y": {"field": "v", "type": "quantitative", "axis": {"format": ",.1f"}}
    }
  }]
}`
		if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
			t.Fatal(err)
		}
		outSVG := filepath.Join(tmp, "override.svg")
		emptyFontsDir := filepath.Join(tmp, "empty-fonts")
		if err := os.MkdirAll(emptyFontsDir, 0o755); err != nil {
			t.Fatal(err)
		}

		var stdout, stderr bytes.Buffer
		code := runWithFontsDir([]string{specPath, "-o", outSVG}, emptyFontsDir, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("runWithFontsDir() = %d; stderr=%q", code, stderr.String())
		}
		wantWarn := "aviso: Outfit não encontrada em ~/Library/Fonts; o render cai para Helvetica/Arial"
		if !strings.Contains(stderr.String(), wantWarn) {
			t.Fatalf("expected missing Outfit warning %q, got stderr=%q", wantWarn, stderr.String())
		}
		svgBytes, err := os.ReadFile(outSVG)
		if err != nil {
			t.Fatal(err)
		}
		svgStr := string(svgBytes)
		if !strings.Contains(svgStr, "#ABCDEF") {
			t.Errorf("expected spec.config background #ABCDEF to override theme")
		}
		if !strings.Contains(svgStr, "12,5") {
			t.Errorf("expected pt-BR decimal comma '12,5' in SVG")
		}
	})

	t.Run("missing data.url exits 1 with exact error prefix", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		specPath := filepath.Join(tmp, "missing.vl.json")
		spec := `{"title": "Arquivo ausente falha", "data": {"url": "nao_existe.csv"}, "mark": "bar"}`
		if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := Run([]string{specPath, "-o", filepath.Join(tmp, "out.svg")}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("expected exit 1 for missing data.url, got %d", code)
		}
		if !strings.Contains(stderr.String(), "data.url não encontrado:") {
			t.Fatalf("unexpected stderr: %q", stderr.String())
		}
	})

	t.Run("--no-theme and custom --theme work", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		specPath := filepath.Join(tmp, "notheme.vl.json")
		themePath := filepath.Join(tmp, "custom_theme.json")
		spec := `{
  "title": "Tema customizado aplicado",
  "data": {"values": [{"a": "X", "b": 10}]},
  "mark": "bar",
  "encoding": {"x": {"field": "a", "type": "nominal"}, "y": {"field": "b", "type": "quantitative"}}
}`
		if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(themePath, []byte(`{"background": "#F0F4F8"}`), 0o644); err != nil {
			t.Fatal(err)
		}

		outNoTheme := filepath.Join(tmp, "raw.svg")
		var out1, err1 bytes.Buffer
		if code := Run([]string{"--no-theme", "-o=" + outNoTheme, specPath}, &out1, &err1); code != 0 {
			t.Fatalf("--no-theme Run() = %d; stderr=%q", code, err1.String())
		}
		rawSVG, _ := os.ReadFile(outNoTheme)
		if strings.Contains(string(rawSVG), "#0072B2") || strings.Contains(string(rawSVG), "#D55E00") {
			t.Errorf("--no-theme SVG unexpectedly contained theme primary color")
		}

		outCustom := filepath.Join(tmp, "custom.svg")
		var out2, err2 bytes.Buffer
		if code := Run([]string{specPath, "--theme", themePath, "-o", outCustom}, &out2, &err2); code != 0 {
			t.Fatalf("--theme Run() = %d; stderr=%q", code, err2.String())
		}
		customSVG, _ := os.ReadFile(outCustom)
		if !strings.Contains(string(customSVG), "#F0F4F8") {
			t.Errorf("--theme SVG missing #F0F4F8 background")
		}
	})

	t.Run("invalid Vega-Lite spec fails cleanly with exit 1", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		specPath := filepath.Join(tmp, "invalid_mark.vl.json")
		spec := `{"title": "Marca inexistente", "data": {"values": [{"x": 1}]}, "mark": "not_a_real_mark"}`
		if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := Run([]string{specPath, "-o", filepath.Join(tmp, "out.svg")}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("expected exit 1 for invalid Vega-Lite spec, got %d; stderr=%q", code, stderr.String())
		}
		if stderr.Len() == 0 {
			t.Fatal("expected error message on stderr")
		}
	})

	t.Run("CLI usage errors exit 2", func(t *testing.T) {
		t.Parallel()
		badCases := [][]string{
			{},
			{"only-spec.vl.json"},
			{"spec.vl.json", "-o", "out.pdf"},
			{"spec.vl.json", "-o", "out.svg", "-o", "out.pdf"},
			{"spec.vl.json", "-o", ""},
			{"spec.vl.json", "-o", "out.png", "--scale", "0"},
			{"spec.vl.json", "-o", "out.png", "--scale", "abc"},
			{"spec.vl.json", "-o", "out.svg", "--bogus"},
		}
		for _, args := range badCases {
			var stdout, stderr bytes.Buffer
			if code := Run(args, &stdout, &stderr); code != 2 {
				t.Errorf("Run(%v) = %d, want 2 (stderr=%q)", args, code, stderr.String())
			}
		}
	})
}

func TestSinglePassMultiOutputAndInProcessGates(t *testing.T) {
	t.Parallel()

	t.Run("single-call repeatable -o writes both SVG and 2x PNG in one pass", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		specPath := filepath.Join(dir, "mau.vl.json")
		csvPath := filepath.Join(dir, "mau.csv")
		if err := os.WriteFile(specPath, []byte(canonicalSpecWithCSV), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(csvPath, []byte(canonicalMAUCSV), 0o644); err != nil {
			t.Fatal(err)
		}

		outSVG := filepath.Join(dir, "chart.svg")
		outPNG := filepath.Join(dir, "chart.png")
		var stdout, stderr bytes.Buffer
		code := Run([]string{specPath, "-o", outSVG, "-o", outPNG, "--scale", "2"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("Run() = %d, want 0; stderr=%q stdout=%q", code, stderr.String(), stdout.String())
		}

		wantStdout := outSVG + " escrito\n" + outPNG + " escrito\n"
		if stdout.String() != wantStdout {
			t.Fatalf("stdout = %q, want %q", stdout.String(), wantStdout)
		}
		// L9 warning from built-in speclint goes to stderr without polluting stdout.
		if !strings.Contains(stderr.String(), "[AVISO] L9") {
			t.Errorf("expected L9 warning on stderr, got %q", stderr.String())
		}

		svgBytes, err := os.ReadFile(outSVG)
		if err != nil || !strings.Contains(string(svgBytes), "<svg") || !strings.Contains(string(svgBytes), "mai/26") {
			t.Fatalf("invalid SVG output: err=%v", err)
		}
		_, w, h := decodePNG(t, outPNG)
		if w < 600 || h < 400 {
			t.Fatalf("expected 2x PNG dimensions, got %dx%d", w, h)
		}
	})

	t.Run("built-in speclint blocks L1/L3 violations before Chrome unless --no-lint", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()
		specPath := filepath.Join(tmp, "bad_lint.vl.json")
		// Violates L1 (single-word title) and L3 (bar with scale.zero=false).
		badSpec := `{
  "title": "Receita",
  "data": {"values": [{"m": "jan", "v": 100}]},
  "mark": "bar",
  "encoding": {
    "x": {"field": "m", "type": "nominal"},
    "y": {"field": "v", "type": "quantitative", "scale": {"zero": false}, "axis": {"title": "Receita (R$)"}}
  }
}`
		if err := os.WriteFile(specPath, []byte(badSpec), 0o644); err != nil {
			t.Fatal(err)
		}
		outSVG := filepath.Join(tmp, "blocked.svg")

		var stdout, stderr bytes.Buffer
		code := Run([]string{specPath, "-o", outSVG}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("expected exit 1 from built-in speclint, got %d; stderr=%q", code, stderr.String())
		}
		if !strings.Contains(stderr.String(), "[FALHA] L1") || !strings.Contains(stderr.String(), "[FALHA] L3") {
			t.Fatalf("expected L1 and L3 failures on stderr, got:\n%s", stderr.String())
		}
		if _, err := os.Stat(outSVG); !os.IsNotExist(err) {
			t.Fatalf("expected %s NOT to be created when speclint fails", outSVG)
		}

		// With --no-lint, rendering proceeds and succeeds.
		stdout.Reset()
		stderr.Reset()
		code = Run([]string{specPath, "-o", outSVG, "--no-lint"}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("expected exit 0 with --no-lint, got %d; stderr=%q", code, stderr.String())
		}
		if _, err := os.Stat(outSVG); err != nil {
			t.Fatalf("expected %s to exist with --no-lint: %v", outSVG, err)
		}
	})

	t.Run("built-in leakcheck blocks spec and rendered SVG leaks, honors --allow-host, --deny-list, and --no-leak-check", func(t *testing.T) {
		t.Parallel()
		tmp := t.TempDir()

		// 1. Disallowed URL in spec.vl.json blocked before Chrome; allowed via --allow-host or --no-leak-check.
		leakedSpecPath := filepath.Join(tmp, "leaked.vl.json")
		leakedSpec := `{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": {
    "text": "Volume subiu 15% na semana",
    "subtitle": "Fonte: https://gist.github.com/internal/secret"
  },
  "data": {"values": [{"k": "A", "v": 10}]},
  "mark": "bar",
  "encoding": {
    "x": {"field": "k", "type": "nominal"},
    "y": {"field": "v", "type": "quantitative", "axis": {"title": "Itens (un)"}}
  }
}`
		if err := os.WriteFile(leakedSpecPath, []byte(leakedSpec), 0o644); err != nil {
			t.Fatal(err)
		}
		leakedOut := filepath.Join(tmp, "leaked.svg")

		var stdout, stderr bytes.Buffer
		if code := Run([]string{leakedSpecPath, "-o", leakedOut}, &stdout, &stderr); code != 1 {
			t.Fatalf("expected exit 1 on gist.github.com leak, got %d; out=%q err=%q", code, stdout.String(), stderr.String())
		}
		if !strings.Contains(stdout.String(), "[url]") {
			t.Errorf("expected [url] leak hit on stdout, got %q", stdout.String())
		}
		if _, err := os.Stat(leakedOut); !os.IsNotExist(err) {
			t.Fatalf("expected %s not to be written when input spec fails leak-check", leakedOut)
		}

		// Allowing gist.github.com passes cleanly.
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{leakedSpecPath, "-o", leakedOut, "--allow-host", "gist.github.com"}, &stdout, &stderr); code != 0 {
			t.Fatalf("expected exit 0 with --allow-host gist.github.com, got %d; err=%q", code, stderr.String())
		}

		// --no-leak-check also bypasses leak check cleanly.
		stdout.Reset()
		stderr.Reset()
		noLCOut := filepath.Join(tmp, "nolc.svg")
		if code := Run([]string{leakedSpecPath, "-o", noLCOut, "--no-leak-check"}, &stdout, &stderr); code != 0 {
			t.Fatalf("expected exit 0 with --no-leak-check, got %d; err=%q", code, stderr.String())
		}

		// 2. Leak originating inside CSV data.url (clean spec, tainted rendered SVG) caught by post-render SVG scan + --deny-list.
		denyDir := t.TempDir()
		denyFile := filepath.Join(denyDir, "deny.txt")
		if err := os.WriteFile(denyFile, []byte("word:ProjectOmega\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		csvDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(csvDir, "data.csv"), []byte("time,val\nProjectOmega,42\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		csvSpecPath := filepath.Join(csvDir, "clean_spec.vl.json")
		csvSpec := `{
  "title": "Entrega cresceu no trimestre",
  "data": {"url": "data.csv"},
  "mark": "bar",
  "encoding": {
    "x": {"field": "time", "type": "nominal"},
    "y": {"field": "val", "type": "quantitative", "axis": {"title": "Entregas (un)"}}
  }
}`
		if err := os.WriteFile(csvSpecPath, []byte(csvSpec), 0o644); err != nil {
			t.Fatal(err)
		}
		csvOutSVG := filepath.Join(csvDir, "rendered.svg")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{csvSpecPath, "-o", csvOutSVG, "--deny-list", denyFile}, &stdout, &stderr); code != 1 {
			t.Fatalf("expected exit 1 on SVG deny-list leak from CSV data, got %d; out=%q err=%q", code, stdout.String(), stderr.String())
		}
		if !strings.Contains(stdout.String(), "ProjectOmega") {
			t.Errorf("expected ProjectOmega hit in stdout, got %q", stdout.String())
		}

		// 3. --deny-list matching target spec or output returns exit 2 without clobbering deny-list.
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{csvSpecPath, "-o", csvOutSVG, "--deny-list", csvSpecPath}, &stdout, &stderr); code != 2 {
			t.Fatalf("expected exit 2 when --deny-list equals spec, got %d; err=%q", code, stderr.String())
		}
		denySVG := filepath.Join(denyDir, "keepme.svg")
		if err := os.WriteFile(denySVG, []byte("secret-term\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{csvSpecPath, "-o", denySVG, "--deny-list", denySVG}, &stdout, &stderr); code != 2 {
			t.Fatalf("expected exit 2 when --deny-list equals -o output, got %d; err=%q", code, stderr.String())
		}
		preserved, _ := os.ReadFile(denySVG)
		if string(preserved) != "secret-term\n" {
			t.Fatalf("deny-list file was clobbered: got %q", string(preserved))
		}
	})
}

func decodePNG(t *testing.T, path string) (image.Image, int, int) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read png %s: %v", path, err)
	}
	if !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("%s missing PNG magic header", path)
	}
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode png %s: %v", path, err)
	}
	b := decoded.Bounds()
	return decoded, b.Dx(), b.Dy()
}
