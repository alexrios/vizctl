package d2render

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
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

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

func requireD2(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("d2"); err != nil {
		t.Skip("d2 binary not found in PATH")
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

func TestMissingD2BinaryReturnsExit2(t *testing.T) {
	dir := t.TempDir()
	in := writeFile(t, dir, "ok.d2", validD2)
	outSVG := filepath.Join(dir, "out.svg")

	t.Setenv("PATH", t.TempDir())

	var out, errBuf bytes.Buffer
	code := Run([]string{in, "-o", outSVG}, &out, &errBuf)
	if code != 2 {
		t.Fatalf("expected exit 2 when d2 missing, got %d (stderr=%s)", code, errBuf.String())
	}
	if !strings.Contains(errBuf.String(), "d2") {
		t.Fatalf("expected clear error mentioning d2, got %q", errBuf.String())
	}
}

func TestLintBlocksAndNoLintBypasses(t *testing.T) {
	requireD2(t)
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
	requireD2(t)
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
	requireD2(t)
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
	requireD2(t)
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
	requireD2(t)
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
	if !strings.Contains(string(svgBytes), "<svg") {
		t.Fatalf("expected valid SVG content in %s", outSVG)
	}

	pngBytes, err := os.ReadFile(outPNG)
	if err != nil {
		t.Fatalf("read png: %v", err)
	}
	if _, err := png.DecodeConfig(bytes.NewReader(pngBytes)); err != nil {
		t.Fatalf("decode png %s: %v", outPNG, err)
	}

	prevBytes, err := os.ReadFile(previewPNG)
	if err != nil {
		t.Fatalf("read preview png: %v", err)
	}
	prevCfg, err := png.DecodeConfig(bytes.NewReader(prevBytes))
	if err != nil {
		t.Fatalf("decode preview png %s: %v", previewPNG, err)
	}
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
	requireD2(t)
	dir := t.TempDir()
	in := writeFile(t, dir, "short.d2", validD2)
	wantPreview := filepath.Join(dir, "short-1x.png")

	var out, errBuf bytes.Buffer
	code := Run([]string{in, "--layout", "dagre", "--preview"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("expected exit 0 with --preview only, got %d (stderr=%s)", code, errBuf.String())
	}
	data, err := os.ReadFile(wantPreview)
	if err != nil {
		t.Fatalf("expected %s to exist: %v", wantPreview, err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode preview: %v", err)
	}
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
