package d2render

import (
	"bytes"
	"encoding/xml"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const validD2 = `title: Arquitetura de Teste
direction: right

user: Cliente {
  class: person
}
api: "API [Go]" {
  class: container
}
user -> api: HTTPS/JSON

legend: {
  label: "Legenda"
}
`

const badLintD2 = `a -> b
`

const warnOnlyD2 = `title: Aviso D9
direction: right

api: API sem colchetes {
  class: container
}
db: Banco sem colchetes {
  class: container
}
api -> db: TCP/5432
`

const leakURLD2 = `title: Leak URL
direction: right

api: "API [Go]" {
  class: container
  tooltip: "https://internal.secret-corp.example/admin"
}
`

const leakPathD2 = `title: Leak Path
direction: right

api: "API [Go]" {
  class: container
  tooltip: "/Users/alice/secrets/key.pem"
}
`

const denyTermD2 = `title: Deny Term
direction: right

api: "Codename Falcon [Go]" {
  class: container
}
`

var pngMagic = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", filepath.Dir(p), err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

func assertValidXML(t *testing.T, data []byte) {
	t.Helper()
	dec := xml.NewDecoder(bytes.NewReader(data))
	var root string
	for {
		tok, err := dec.Token()
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			t.Fatalf("invalid SVG XML: %v", err)
		}
		if se, ok := tok.(xml.StartElement); ok && root == "" {
			root = se.Name.Local
		}
	}
	if root != "svg" {
		t.Fatalf("expected <svg> root element, got %q", root)
	}
}

func assertValidPNG(t *testing.T, data []byte) image.Config {
	t.Helper()
	if !bytes.HasPrefix(data, pngMagic) {
		t.Fatalf("missing PNG magic header")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode PNG config: %v", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		t.Fatalf("invalid PNG dimensions: %dx%d", cfg.Width, cfg.Height)
	}
	return cfg
}

func TestD2Version(t *testing.T) {
	v := D2Version()
	if v == "" {
		t.Fatal("D2Version() returned empty string")
	}
}

func TestHelp(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := Run([]string{"--help"}, &out, &errBuf); code != 0 {
		t.Fatalf("expected exit 0, got %d (stderr=%s)", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "vizctl render-d2") {
		t.Fatalf("expected usage in stdout, got %q", out.String())
	}
}

func TestParseErrorsExit2(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "ok.d2", validD2)

	cases := [][]string{
		{},
		{in},
		{in, "-o", filepath.Join(dir, "out.pdf")},
		{in, "--preview-1x", filepath.Join(dir, "p.svg")},
		{in, "-o", filepath.Join(dir, "out.svg"), "--layout", "invalid"},
		{in, "-o", filepath.Join(dir, "out.svg"), "--theme", "abc"},
		{in, "-o", filepath.Join(dir, "out.svg"), "--dark-theme", "abc"},
		{in, "-o", filepath.Join(dir, "out.svg"), "--pad", "-1"},
		{in, "-o", filepath.Join(dir, "out.svg"), "--scale", "0"},
		{in, "-o", filepath.Join(dir, "out.svg"), "--timeout", "0"},
		{in, "-o", filepath.Join(dir, "out.svg"), "--nope"},
		{in, in, "-o", filepath.Join(dir, "out.svg")},
		{filepath.Join(dir, "missing.d2"), "-o", filepath.Join(dir, "out.svg")},
	}

	for _, args := range cases {
		var out, errBuf bytes.Buffer
		if code := Run(args, &out, &errBuf); code != 2 {
			t.Errorf("args=%v: expected exit 2, got %d (stderr=%s)", args, code, errBuf.String())
		}
	}
}

func TestRenderWorksWithoutExternalD2Binary(t *testing.T) {
	// Strip PATH completely to prove zero external d2 CLI or Chrome dependency.
	t.Setenv("PATH", "")

	dir := t.TempDir()
	in := writeFile(t, dir, "arch.d2", validD2)

	for _, layout := range []string{"", "tala", "elk", "dagre"} {
		name := layout
		if name == "" {
			name = "default-tala"
		}
		t.Run(name, func(t *testing.T) {
			outSVG := filepath.Join(dir, name+".svg")
			outPNG := filepath.Join(dir, name+".png")
			previewPNG := filepath.Join(dir, name+"-1x.png")

			args := []string{in, "-o", outSVG, "-o", outPNG, "--preview-1x", previewPNG}
			if layout != "" {
				args = append(args, "--layout", layout)
			}

			var out, errBuf bytes.Buffer
			if code := Run(args, &out, &errBuf); code != 0 {
				t.Fatalf("layout=%s failed: exit=%d\nstdout:\n%s\nstderr:\n%s", name, code, out.String(), errBuf.String())
			}

			svgBytes, err := os.ReadFile(outSVG)
			if err != nil {
				t.Fatalf("read svg: %v", err)
			}
			assertValidXML(t, svgBytes)

			pngBytes, err := os.ReadFile(outPNG)
			if err != nil {
				t.Fatalf("read png: %v", err)
			}
			assertValidPNG(t, pngBytes)

			prevBytes, err := os.ReadFile(previewPNG)
			if err != nil {
				t.Fatalf("read preview png: %v", err)
			}
			prevCfg := assertValidPNG(t, prevBytes)
			if prevCfg.Width > previewMaxWidth {
				t.Fatalf("expected preview width <= %d, got %d", previewMaxWidth, prevCfg.Width)
			}

			for _, p := range []string{outSVG, outPNG, previewPNG} {
				want := p + " escrito"
				if !strings.Contains(out.String(), want) {
					t.Errorf("expected %q in stdout, got %q", want, out.String())
				}
				info, err := os.Stat(p)
				if err != nil {
					t.Errorf("stat %s: %v", p, err)
					continue
				}
				if perm := info.Mode().Perm(); perm != 0o644 {
					t.Errorf("expected mode 0644 for %s, got %04o", p, perm)
				}
			}
		})
	}
}

func TestRenderFlagsSketchThemeDarkThemePadScale(t *testing.T) {
	t.Setenv("PATH", "")

	dir := t.TempDir()
	in := writeFile(t, dir, "flags.d2", validD2)

	t.Run("sketch and dark-theme", func(t *testing.T) {
		outSVG := filepath.Join(dir, "sketch.svg")
		outPNG := filepath.Join(dir, "sketch.png")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			in,
			"--layout", "tala",
			"--sketch",
			"--theme", "0",
			"--dark-theme", "200",
			"--pad", "32",
			"-o", outSVG,
			"-o", outPNG,
		}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d (stderr=%s)", code, errBuf.String())
		}
		svgBytes, err := os.ReadFile(outSVG)
		if err != nil {
			t.Fatalf("read svg: %v", err)
		}
		assertValidXML(t, svgBytes)
		if !strings.Contains(string(svgBytes), "prefers-color-scheme:dark") {
			t.Errorf("expected dark-theme CSS media query in SVG")
		}
		pngBytes, err := os.ReadFile(outPNG)
		if err != nil {
			t.Fatalf("read png: %v", err)
		}
		assertValidPNG(t, pngBytes)
	})

	t.Run("scale changes PNG dimensions proportionally", func(t *testing.T) {
		png1x := filepath.Join(dir, "scale1.png")
		png2x := filepath.Join(dir, "scale2.png")
		var out, errBuf bytes.Buffer
		if code := Run([]string{in, "--layout", "tala", "--scale", "1", "-o", png1x}, &out, &errBuf); code != 0 {
			t.Fatalf("scale 1 failed: %d (stderr=%s)", code, errBuf.String())
		}
		out.Reset()
		errBuf.Reset()
		if code := Run([]string{in, "--layout", "tala", "--scale", "2", "-o", png2x}, &out, &errBuf); code != 0 {
			t.Fatalf("scale 2 failed: %d (stderr=%s)", code, errBuf.String())
		}
		b1, err := os.ReadFile(png1x)
		if err != nil {
			t.Fatal(err)
		}
		b2, err := os.ReadFile(png2x)
		if err != nil {
			t.Fatal(err)
		}
		c1 := assertValidPNG(t, b1)
		c2 := assertValidPNG(t, b2)
		if c2.Width <= c1.Width || c2.Height <= c1.Height {
			t.Fatalf("expected scale=2 (%dx%d) > scale=1 (%dx%d)", c2.Width, c2.Height, c1.Width, c1.Height)
		}
	})

	t.Run("pad changes PNG dimensions", func(t *testing.T) {
		pngSmall := filepath.Join(dir, "pad10.png")
		pngLarge := filepath.Join(dir, "pad120.png")
		var out, errBuf bytes.Buffer
		if code := Run([]string{in, "--layout", "tala", "--pad", "10", "-o", pngSmall}, &out, &errBuf); code != 0 {
			t.Fatalf("pad 10 failed: %d (stderr=%s)", code, errBuf.String())
		}
		out.Reset()
		errBuf.Reset()
		if code := Run([]string{in, "--layout", "tala", "--pad", "120", "-o", pngLarge}, &out, &errBuf); code != 0 {
			t.Fatalf("pad 120 failed: %d (stderr=%s)", code, errBuf.String())
		}
		b1, err := os.ReadFile(pngSmall)
		if err != nil {
			t.Fatal(err)
		}
		b2, err := os.ReadFile(pngLarge)
		if err != nil {
			t.Fatal(err)
		}
		c1 := assertValidPNG(t, b1)
		c2 := assertValidPNG(t, b2)
		if c2.Width <= c1.Width || c2.Height <= c1.Height {
			t.Fatalf("expected pad=120 (%dx%d) > pad=10 (%dx%d)", c2.Width, c2.Height, c1.Width, c1.Height)
		}
	})

	t.Run("unknown theme returns exit 1", func(t *testing.T) {
		outSVG := filepath.Join(dir, "badtheme.svg")
		var out, errBuf bytes.Buffer
		code := Run([]string{in, "--theme", "99999", "-o", outSVG}, &out, &errBuf)
		if code != 1 {
			t.Fatalf("expected exit 1 on unknown theme, got %d (stderr=%s)", code, errBuf.String())
		}
	})
}

func TestRelativeD2Imports(t *testing.T) {
	t.Setenv("PATH", "")

	dir := t.TempDir()
	writeFile(t, dir, filepath.Join("shared", "classes.d2"), `classes: {
  svc: {
    style.fill: "#EEF2FF"
    style.stroke: "#3730A3"
  }
}
`)
	in := writeFile(t, dir, filepath.Join("diagrams", "main.d2"), `...@../shared/classes

title: Relative Import Test
direction: right

api: "API [Go]" {
  class: svc
}
db: "DB [PostgreSQL]" {
  shape: cylinder
}
api -> db: SQL
legend: {
  label: "Legenda"
}
`)
	outSVG := filepath.Join(dir, "diagrams", "main.svg")
	outPNG := filepath.Join(dir, "diagrams", "main.png")

	var out, errBuf bytes.Buffer
	code := Run([]string{in, "-o", outSVG, "-o", outPNG}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("relative import render failed: exit=%d\nstdout:\n%s\nstderr:\n%s", code, out.String(), errBuf.String())
	}
	svgBytes, err := os.ReadFile(outSVG)
	if err != nil {
		t.Fatal(err)
	}
	assertValidXML(t, svgBytes)
	if !strings.Contains(string(svgBytes), "#EEF2FF") {
		t.Errorf("expected imported class fill #EEF2FF in rendered SVG")
	}
	pngBytes, err := os.ReadFile(outPNG)
	if err != nil {
		t.Fatal(err)
	}
	assertValidPNG(t, pngBytes)
}

func TestSyntaxErrorCleansPathAndReturnsExit1(t *testing.T) {
	t.Setenv("PATH", "")

	dir := t.TempDir()
	in := writeFile(t, dir, "broken.d2", "a: {\n  unclosed\n")
	outSVG := filepath.Join(dir, "broken.svg")

	var out, errBuf bytes.Buffer
	code := Run([]string{in, "--no-lint", "-o", outSVG}, &out, &errBuf)
	if code != 1 {
		t.Fatalf("expected exit 1 on syntax error, got %d (stderr=%s)", code, errBuf.String())
	}
	if strings.Contains(errBuf.String(), dir) {
		t.Errorf("expected temp dir path %q to be collapsed in stderr, got %q", dir, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "broken.d2") {
		t.Errorf("expected basename broken.d2 in stderr, got %q", errBuf.String())
	}
}

func TestLintBlocksAndNoLintBypasses(t *testing.T) {
	t.Setenv("PATH", "")

	dir := t.TempDir()
	in := writeFile(t, dir, "bad.d2", badLintD2)
	outSVG := filepath.Join(dir, "out.svg")

	var out, errBuf bytes.Buffer
	code := Run([]string{in, "-o", outSVG}, &out, &errBuf)
	if code != 1 {
		t.Fatalf("expected exit 1 from lint-d2, got %d (stdout=%s stderr=%s)", code, out.String(), errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "[FALHA]") {
		t.Fatalf("expected [FALHA] on stderr, got %q", errBuf.String())
	}
	if _, err := os.Stat(outSVG); !os.IsNotExist(err) {
		t.Fatalf("expected %s not to be created when lint fails", outSVG)
	}

	out.Reset()
	errBuf.Reset()
	code = Run([]string{"--no-lint", "--layout", "dagre", "-o", outSVG, in}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0 with --no-lint, got %d (stderr=%s)", code, errBuf.String())
	}
	if _, err := os.Stat(outSVG); err != nil {
		t.Fatalf("expected %s to exist: %v", outSVG, err)
	}
}

func TestLintWarningsEmittedToStderr(t *testing.T) {
	t.Setenv("PATH", "")

	dir := t.TempDir()
	in := writeFile(t, dir, "warn.d2", warnOnlyD2)
	outSVG := filepath.Join(dir, "warn.svg")

	var out, errBuf bytes.Buffer
	code := Run([]string{in, "--layout", "dagre", "-o", outSVG}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0 with warnings only, got %d (stderr=%s)", code, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "[AVISO]") {
		t.Fatalf("expected [AVISO] on stderr, got %q", errBuf.String())
	}
}

func TestLeakCheckBlocksAndBypasses(t *testing.T) {
	t.Setenv("PATH", "")

	dir := t.TempDir()

	t.Run("URL leak blocked", func(t *testing.T) {
		in := writeFile(t, dir, "leak_url.d2", leakURLD2)
		outSVG := filepath.Join(dir, "leak_url.svg")

		var out, errBuf bytes.Buffer
		code := Run([]string{in, "--layout", "dagre", "-o", outSVG}, &out, &errBuf)
		if code != 1 {
			t.Fatalf("expected exit 1 on URL leak, got %d (stdout=%s stderr=%s)", code, out.String(), errBuf.String())
		}
		if _, err := os.Stat(outSVG); !os.IsNotExist(err) {
			t.Fatalf("expected %s not to be written on leak", outSVG)
		}

		// Allow host should pass.
		out.Reset()
		errBuf.Reset()
		code = Run([]string{in, "--layout", "dagre", "--allow-host", "internal.secret-corp.example", "-o", outSVG}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("expected exit 0 with --allow-host, got %d (stdout=%s stderr=%s)", code, out.String(), errBuf.String())
		}
	})

	t.Run("private path leak blocked and --no-leak-check bypasses", func(t *testing.T) {
		in := writeFile(t, dir, "leak_path.d2", leakPathD2)
		outSVG := filepath.Join(dir, "leak_path.svg")

		var out, errBuf bytes.Buffer
		code := Run([]string{in, "--layout", "dagre", "-o", outSVG}, &out, &errBuf)
		if code != 1 {
			t.Fatalf("expected exit 1 on path leak, got %d (stdout=%s stderr=%s)", code, out.String(), errBuf.String())
		}

		out.Reset()
		errBuf.Reset()
		code = Run([]string{in, "--layout", "dagre", "--no-leak-check", "-o", outSVG}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("expected exit 0 with --no-leak-check, got %d (stderr=%s)", code, errBuf.String())
		}
	})
}

func TestDenyListContainmentAndMatching(t *testing.T) {
	t.Setenv("PATH", "")

	dir := t.TempDir()
	in := writeFile(t, dir, "deny.d2", denyTermD2)
	outSVG := filepath.Join(dir, "deny.svg")

	// deny-list matching input file -> exit 2
	var out, errBuf bytes.Buffer
	code := Run([]string{in, "-o", outSVG, "--deny-list", in}, &out, &errBuf)
	if code != 2 {
		t.Fatalf("expected exit 2 when deny-list matches input, got %d (stderr=%s)", code, errBuf.String())
	}

	// deny-list matching output file -> exit 2
	out.Reset()
	errBuf.Reset()
	denyFile := writeFile(t, t.TempDir(), "deny.txt", "Codename Falcon\n")
	code = Run([]string{in, "-o", denyFile, "--deny-list", denyFile}, &out, &errBuf)
	if code != 2 {
		t.Fatalf("expected exit 2 when deny-list matches output, got %d (stderr=%s)", code, errBuf.String())
	}

	// deny-list outside target with forbidden term -> exit 1
	out.Reset()
	errBuf.Reset()
	code = Run([]string{in, "--layout", "dagre", "-o", outSVG, "--deny-list", denyFile}, &out, &errBuf)
	if code != 1 {
		t.Fatalf("expected exit 1 when deny-list term matches, got %d (stdout=%s stderr=%s)", code, out.String(), errBuf.String())
	}
}

func TestRenderRealD2SVGAndPNGAndPreview1x(t *testing.T) {
	t.Setenv("PATH", "")

	dir := t.TempDir()
	in := writeFile(t, dir, "arch.d2", validD2)
	outSVG := filepath.Join(dir, "arch.svg")
	outPNG := filepath.Join(dir, "arch.png")
	previewPNG := filepath.Join(dir, "arch-preview.png")

	var out, errBuf bytes.Buffer
	// Test intermixed flags before and after positional input.
	code := Run([]string{
		"--layout", "dagre",
		"--theme", "0",
		"--pad", "24",
		"-o", outSVG,
		in,
		"--out", outPNG,
		"--preview-1x", previewPNG,
	}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0, got %d\nstdout:\n%s\nstderr:\n%s", code, out.String(), errBuf.String())
	}

	svgBytes, err := os.ReadFile(outSVG)
	if err != nil {
		t.Fatalf("read svg: %v", err)
	}
	assertValidXML(t, svgBytes)

	pngBytes, err := os.ReadFile(outPNG)
	if err != nil {
		t.Fatalf("read png: %v", err)
	}
	assertValidPNG(t, pngBytes)

	prevBytes, err := os.ReadFile(previewPNG)
	if err != nil {
		t.Fatalf("read preview png: %v", err)
	}
	prevCfg := assertValidPNG(t, prevBytes)
	if prevCfg.Width > previewMaxWidth || prevCfg.Width <= 0 {
		t.Fatalf("expected preview width in 1..%d, got %d", previewMaxWidth, prevCfg.Width)
	}

	for _, p := range []string{outSVG, outPNG, previewPNG} {
		want := p + " escrito"
		if !strings.Contains(out.String(), want) {
			t.Errorf("expected %q in stdout, got %q", want, out.String())
		}
		info, err := os.Stat(p)
		if err != nil {
			t.Errorf("stat %s: %v", p, err)
			continue
		}
		if perm := info.Mode().Perm(); perm != 0o644 {
			t.Errorf("expected mode 0644 for %s, got %04o", p, perm)
		}
	}
}

func TestPreviewShorthandResolution(t *testing.T) {
	t.Setenv("PATH", "")

	dir := t.TempDir()
	in := writeFile(t, dir, "short.d2", validD2)
	wantPreview := filepath.Join(dir, "short-1x.png")

	var out, errBuf bytes.Buffer
	code := Run([]string{in, "--layout", "tala", "--preview"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0 with --preview only, got %d (stderr=%s)", code, errBuf.String())
	}
	data, err := os.ReadFile(wantPreview)
	if err != nil {
		t.Fatalf("expected %s to exist: %v", wantPreview, err)
	}
	cfg := assertValidPNG(t, data)
	if cfg.Width > previewMaxWidth || cfg.Width <= 0 {
		t.Fatalf("expected preview width in 1..%d, got %d", previewMaxWidth, cfg.Width)
	}
	info, err := os.Stat(wantPreview)
	if err != nil {
		t.Fatalf("stat %s: %v", wantPreview, err)
	}
	if perm := info.Mode().Perm(); perm != 0o644 {
		t.Fatalf("expected mode 0644 for %s, got %04o", wantPreview, perm)
	}
}

func TestDownscaleWidth(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 1400, 700))
	for y := range 700 {
		for x := range 1400 {
			src.SetNRGBA(x, y, color.NRGBA{R: 97, G: 97, B: 255, A: 255})
		}
	}
	dst := downscaleWidth(src, previewMaxWidth)
	if dst.Bounds().Dx() != 700 || dst.Bounds().Dy() != 350 {
		t.Fatalf("expected 700x350, got %dx%d", dst.Bounds().Dx(), dst.Bounds().Dy())
	}
}
