package excalidraw

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const cleanArchSceneJSON = `{
  "type": "excalidraw",
  "version": 2,
  "appState": {
    "viewBackgroundColor": "#FEFEFE"
  },
  "elements": [
    {
      "id": "box-api",
      "type": "rectangle",
      "x": 40,
      "y": 60,
      "width": 240,
      "height": 100,
      "strokeColor": "#1F2233",
      "backgroundColor": "#F5F5FF",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "solid",
      "roughness": 0,
      "boundElements": [
        {"id": "lbl-api", "type": "text"},
        {"id": "arr-1", "type": "arrow"}
      ]
    },
    {
      "id": "lbl-api",
      "type": "text",
      "x": 70,
      "y": 98,
      "width": 180,
      "height": 24,
      "strokeColor": "#1E1E1E",
      "text": "API Gateway",
      "fontSize": 18,
      "fontFamily": 2,
      "containerId": "box-api"
    },
    {
      "id": "box-db",
      "type": "rectangle",
      "x": 560,
      "y": 60,
      "width": 300,
      "height": 100,
      "strokeColor": "#1F2233",
      "backgroundColor": "#1F2233",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "solid",
      "roughness": 0,
      "boundElements": [
        {"id": "arr-1", "type": "arrow"}
      ]
    },
    {
      "id": "lbl-db-unbound",
      "type": "text",
      "x": 610,
      "y": 98,
      "width": 200,
      "height": 24,
      "strokeColor": "#FFFFFF",
      "text": "Orders Postgres",
      "fontSize": 18,
      "fontFamily": 2
    },
    {
      "id": "arr-1",
      "type": "arrow",
      "x": 280,
      "y": 110,
      "width": 280,
      "height": 0,
      "strokeColor": "#1E1E1E",
      "strokeWidth": 2,
      "strokeStyle": "solid",
      "roughness": 0,
      "points": [[0, 0], [280, 0]],
      "startBinding": {"elementId": "box-api", "focus": 0, "gap": 4},
      "endBinding": {"elementId": "box-db", "focus": 0, "gap": 4}
    }
  ]
}`

func TestGodrawVersion(t *testing.T) {
	v := GodrawVersion()
	if strings.TrimSpace(v) == "" {
		t.Fatal("GodrawVersion() returned empty string")
	}
}

func TestSingleCallMultiOutputAndPreview1xOfflineNoPath(t *testing.T) {
	// Empty PATH proves zero exec calls to any external godraw binary.
	t.Setenv("PATH", "")

	dir := t.TempDir()
	scenePath := filepath.Join(dir, "arch.excalidraw")
	if err := os.WriteFile(scenePath, []byte(cleanArchSceneJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	svgOut := filepath.Join(dir, "out", "arch.svg")
	png2xOut := filepath.Join(dir, "out", "arch-2x.png")
	png1xOut := filepath.Join(dir, "out", "arch-1x.png")

	// Intermixed flags before and after the positional scene file.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"-o", svgOut,
		"--scale=2",
		scenePath,
		"--out=" + png2xOut,
		"--preview-1x", png1xOut,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Run() = %d, want 0\nstdout:\n%s\nstderr:\n%s", code, stdout.String(), stderr.String())
	}

	// 1. Validate SVG output.
	svgBytes, err := os.ReadFile(svgOut)
	if err != nil {
		t.Fatalf("reading svg output: %v", err)
	}
	if !strings.Contains(string(svgBytes), "<svg") {
		t.Fatalf("expected valid <svg markup in %s", svgOut)
	}

	// 2. Validate 2x PNG dimensions (> 1400 px wide for an 820px+padded scene at 2x).
	f2x, err := os.Open(png2xOut)
	if err != nil {
		t.Fatalf("opening 2x png: %v", err)
	}
	defer f2x.Close()
	img2x, err := png.Decode(f2x)
	if err != nil {
		t.Fatalf("decoding 2x png: %v", err)
	}
	if img2x.Bounds().Dx() <= 1400 {
		t.Fatalf("expected 2x PNG width > 1400, got %d", img2x.Bounds().Dx())
	}

	// 3. Validate 1x preview PNG capped to <= 700 px wide!
	f1x, err := os.Open(png1xOut)
	if err != nil {
		t.Fatalf("opening 1x preview png: %v", err)
	}
	defer f1x.Close()
	img1x, err := png.Decode(f1x)
	if err != nil {
		t.Fatalf("decoding 1x preview png: %v", err)
	}
	if gotW := img1x.Bounds().Dx(); gotW > 700 || gotW < 600 {
		t.Fatalf("expected 1x preview width capped near 700 (<= 700), got %d", gotW)
	}

	// 4. Status lines include all three written paths and dimensions; scale warning went to stderr.
	outText := stdout.String()
	for _, want := range []string{
		filepath.Clean(svgOut),
		filepath.Clean(png2xOut),
		filepath.Clean(png1xOut),
		"[preview-1x]",
	} {
		if !strings.Contains(outText, want) {
			t.Errorf("stdout missing %q:\n%s", want, outText)
		}
	}
	if !strings.Contains(stderr.String(), "--max-width 700") {
		t.Errorf("expected godraw scale cap warning on stderr, got %q", stderr.String())
	}
}

func TestPreviewBooleanShorthandDerivation(t *testing.T) {
	dir := t.TempDir()
	scenePath := filepath.Join(dir, "flow.excalidraw")
	if err := os.WriteFile(scenePath, []byte(cleanArchSceneJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("derives beside first -o file", func(t *testing.T) {
		exportDir := filepath.Join(dir, "exports")
		svgOut := filepath.Join(exportDir, "diagram.svg")
		wantPreview := filepath.Join(exportDir, "diagram-1x.png")

		var stdout, stderr bytes.Buffer
		if code := Run([]string{scenePath, "-o", svgOut, "--preview"}, &stdout, &stderr); code != 0 {
			t.Fatalf("Run() = %d, stderr=%s", code, stderr.String())
		}
		if _, err := os.Stat(svgOut); err != nil {
			t.Fatalf("missing svg output: %v", err)
		}
		if _, err := os.Stat(wantPreview); err != nil {
			t.Fatalf("missing derived preview %s: %v", wantPreview, err)
		}
	})

	t.Run("derives beside scene when -o is omitted", func(t *testing.T) {
		wantPreview := filepath.Join(dir, "flow-1x.png")
		var stdout, stderr bytes.Buffer
		if code := Run([]string{scenePath, "--preview"}, &stdout, &stderr); code != 0 {
			t.Fatalf("Run() = %d, stderr=%s", code, stderr.String())
		}
		if _, err := os.Stat(wantPreview); err != nil {
			t.Fatalf("missing scene-derived preview %s: %v", wantPreview, err)
		}
	})
}

func TestAllFramesAndFrameID(t *testing.T) {
	const framedScene = `{
  "type": "excalidraw",
  "version": 2,
  "appState": {"viewBackgroundColor": "#FEFEFE"},
  "elements": [
    {
      "id": "fr-second",
      "type": "frame",
      "name": "Detalhes Técnicos",
      "x": 500, "y": 0, "width": 320, "height": 200,
      "customData": {"slidesOrder": 2}
    },
    {
      "id": "box-2",
      "type": "rectangle",
      "frameId": "fr-second",
      "x": 540, "y": 40, "width": 120, "height": 80,
      "strokeColor": "#1E1E1E", "backgroundColor": "#F3F4F6"
    },
    {
      "id": "fr-first",
      "type": "frame",
      "name": "Visão Geral",
      "x": 0, "y": 0, "width": 320, "height": 200,
      "customData": {"slidesOrder": 1}
    },
    {
      "id": "box-1",
      "type": "rectangle",
      "frameId": "fr-first",
      "x": 40, "y": 40, "width": 120, "height": 80,
      "strokeColor": "#1E1E1E", "backgroundColor": "#DBEAFE"
    }
  ]
}`

	dir := t.TempDir()
	scenePath := filepath.Join(dir, "deck.excalidraw")
	if err := os.WriteFile(scenePath, []byte(framedScene), 0o644); err != nil {
		t.Fatal(err)
	}

	slidesDir := filepath.Join(dir, "slides")
	var stdout, stderr bytes.Buffer
	code := Run([]string{scenePath, "--all-frames", "--format", "svg", "-o", slidesDir, "--preview"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Run(--all-frames) = %d\nstdout=%s\nstderr=%s", code, stdout.String(), stderr.String())
	}

	for _, expected := range []string{
		filepath.Join(slidesDir, "01-visao-geral.svg"),
		filepath.Join(slidesDir, "02-detalhes-tecnicos.svg"),
		filepath.Join(dir, "deck-1x.png"),
	} {
		if _, err := os.Stat(expected); err != nil {
			t.Fatalf("expected output %s to exist: %v", expected, err)
		}
	}

	// Single frame render via --frame-id.
	singleOut := filepath.Join(dir, "frame1.png")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{scenePath, "--frame-id", "fr-first", "-o", singleOut}, &stdout, &stderr); code != 0 {
		t.Fatalf("Run(--frame-id) = %d, stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(singleOut); err != nil {
		t.Fatalf("expected %s: %v", singleOut, err)
	}

	// Combining --all-frames and --frame-id must exit 2.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{scenePath, "--all-frames", "--frame-id", "fr-first", "-o", slidesDir}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2 for --all-frames + --frame-id, got %d", code)
	}
}

func TestStdinAndStdoutStreaming(t *testing.T) {
	dir := t.TempDir()
	pngOut := filepath.Join(dir, "from-stdin.png")

	// 1. Read from stdin '-' via os.Stdin pipe using exported Run() and write both '-' SVG stdout and a PNG file.
	rPipe, wPipe, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := wPipe.WriteString(cleanArchSceneJSON); err != nil {
		t.Fatal(err)
	}
	_ = wPipe.Close()

	origStdin := os.Stdin
	os.Stdin = rPipe
	t.Cleanup(func() {
		os.Stdin = origStdin
		_ = rPipe.Close()
	})

	var stdout, stderr bytes.Buffer
	code := Run([]string{"-", "-o", "-", "--format", "svg", "-o", pngOut}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Run(stdin -> stdout svg + png) = %d, stderr=%s", code, stderr.String())
	}

	rawSVG := strings.TrimSpace(stdout.String())
	if !strings.HasPrefix(rawSVG, "<svg") || !strings.HasSuffix(rawSVG, "</svg>") {
		t.Fatalf("expected pure SVG on stdout without status line pollution, got:\n%.200s", rawSVG)
	}
	if _, err := os.Stat(pngOut); err != nil {
		t.Fatalf("expected PNG file alongside stdout SVG: %v", err)
	}

	// 2. Also test PNG bytes to stdout '-' via runWithStdin.
	var pngStdout, pngStderr bytes.Buffer
	code = runWithStdin([]string{"-", "-o", "-", "--theme", "dark", "--padding", "16", "--max-width", "600", "--max-height", "500", "--fonts-url", "none", "--timeout", "15000"}, strings.NewReader(cleanArchSceneJSON), &pngStdout, &pngStderr)
	if code != 0 {
		t.Fatalf("runWithStdin(png stdout) = %d, stderr=%s", code, pngStderr.String())
	}
	if _, err := png.Decode(bytes.NewReader(pngStdout.Bytes())); err != nil {
		t.Fatalf("stdout did not contain valid PNG bytes: %v", err)
	}
}

func TestLintExcalidrawRulesE1ToE4AndStrict(t *testing.T) {
	t.Run("E1 empty scene all deleted negative dims and duplicate id", func(t *testing.T) {
		cases := []struct {
			name    string
			json    string
			wantSub string
		}{
			{
				name:    "empty elements array",
				json:    `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[]}`,
				wantSub: "empty scene",
			},
			{
				name: "only deleted elements",
				json: `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
					{"id":"d1","type":"rectangle","x":0,"y":0,"width":100,"height":50,"isDeleted":true}
				]}`,
				wantSub: "empty scene",
			},
			{
				name: "negative width",
				json: `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
					{"id":"neg1","type":"rectangle","x":0,"y":0,"width":-20,"height":50}
				]}`,
				wantSub: "negative dimensions",
			},
			{
				name: "duplicate active element id",
				json: `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
					{"id":"dup","type":"rectangle","x":0,"y":0,"width":100,"height":50,"strokeColor":"#1E1E1E"},
					{"id":"dup","type":"rectangle","x":150,"y":0,"width":100,"height":50,"strokeColor":"#1E1E1E"}
				]}`,
				wantSub: "duplicate active element id",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				dir := t.TempDir()
				p := filepath.Join(dir, "bad.excalidraw")
				if err := os.WriteFile(p, []byte(tc.json), 0o644); err != nil {
					t.Fatal(err)
				}

				var out, errBuf bytes.Buffer
				if code := RunLint([]string{p}, &out, &errBuf); code != 1 {
					t.Fatalf("RunLint() = %d, want 1 (out=%q err=%q)", code, out.String(), errBuf.String())
				}
				if !strings.Contains(out.String(), "[FAIL] E1") || !strings.Contains(out.String(), tc.wantSub) {
					t.Fatalf("expected [FAIL] E1 with %q, got:\n%s", tc.wantSub, out.String())
				}

				// Run() must also block rendering with exit 1 before writing any output.
				outSVG := filepath.Join(dir, "blocked.svg")
				out.Reset()
				errBuf.Reset()
				if code := Run([]string{p, "-o", outSVG}, &out, &errBuf); code != 1 {
					t.Fatalf("Run() = %d, want 1 (stderr=%q)", code, errBuf.String())
				}
				if !strings.Contains(errBuf.String(), "[FAIL] E1") {
					t.Fatalf("expected [FAIL] E1 on stderr, got:\n%s", errBuf.String())
				}
				if _, err := os.Stat(outSVG); !os.IsNotExist(err) {
					t.Fatalf("expected %s not to be written when E1 fails", outSVG)
				}
			})
		}
	})

	t.Run("E2 E3 E4 warnings pass normally fail with --strict and skip with --no-lint", func(t *testing.T) {
		const warnScene = `{
  "type": "excalidraw",
  "version": 2,
  "appState": {
    "viewBackgroundColor": "transparent"
  },
  "elements": [
    {
      "id": "box-1",
      "type": "rectangle",
      "x": 20, "y": 20, "width": 200, "height": 80,
      "strokeColor": "#1E1E1E",
      "backgroundColor": "#F0F0F0"
    },
    {
      "id": "txt-low",
      "type": "text",
      "x": 40, "y": 45, "width": 140, "height": 24,
      "strokeColor": "#B0B0B0",
      "text": "Low contrast",
      "fontSize": 16,
      "containerId": "box-1"
    },
    {
      "id": "arr-float",
      "type": "arrow",
      "x": 220, "y": 60, "width": 100, "height": 0,
      "strokeColor": "#1E1E1E",
      "points": [[0, 0], [100, 0]],
      "startBinding": {"elementId": "box-1", "focus": 0, "gap": 2}
    }
  ]
}`
		dir := t.TempDir()
		scenePath := filepath.Join(dir, "warns.excalidraw")
		if err := os.WriteFile(scenePath, []byte(warnScene), 0o644); err != nil {
			t.Fatal(err)
		}

		// Default lint-excalidraw: exit 0 with E2, E3, E4 warnings.
		var out, errBuf bytes.Buffer
		if code := RunLint([]string{scenePath}, &out, &errBuf); code != 0 {
			t.Fatalf("RunLint() = %d, want 0 (out=%s err=%s)", code, out.String(), errBuf.String())
		}
		for _, rule := range []string{"[WARN] E2", "[WARN] E3", "[WARN] E4"} {
			if !strings.Contains(out.String(), rule) {
				t.Errorf("expected %s in lint output:\n%s", rule, out.String())
			}
		}

		// With --strict (also testing stdin '-' on RunLint): exit 1.
		out.Reset()
		errBuf.Reset()
		if code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(warnScene), &out, &errBuf); code != 1 {
			t.Fatalf("RunLint(--strict) = %d, want 1", code)
		}

		// Also check E4 low-contrast shape border against opaque viewBackgroundColor.
		const lowBorderScene = `{
  "type": "excalidraw",
  "version": 2,
  "appState": {"viewBackgroundColor": "#FFFFFF"},
  "elements": [
    {
      "id": "pale-box",
      "type": "rectangle",
      "x": 10, "y": 10, "width": 120, "height": 60,
      "strokeColor": "#CCCCCC",
      "backgroundColor": "transparent"
    }
  ]
}`
		out.Reset()
		errBuf.Reset()
		if code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(lowBorderScene), &out, &errBuf); code != 1 || !strings.Contains(out.String(), "[WARN] E4") {
			t.Fatalf("expected E4 border contrast failure under --strict, code=%d out=%s", code, out.String())
		}

		// Run() with --strict exits 1 without writing output; with --strict --no-lint exits 0.
		outSVG := filepath.Join(dir, "strict.svg")
		out.Reset()
		errBuf.Reset()
		if code := Run([]string{scenePath, "-o", outSVG, "--strict"}, &out, &errBuf); code != 1 {
			t.Fatalf("Run(--strict) = %d, want 1", code)
		}
		if _, err := os.Stat(outSVG); !os.IsNotExist(err) {
			t.Fatalf("expected %s not to exist on --strict failure", outSVG)
		}

		out.Reset()
		errBuf.Reset()
		if code := Run([]string{scenePath, "-o", outSVG, "--strict", "--no-lint"}, &out, &errBuf); code != 0 {
			t.Fatalf("Run(--strict --no-lint) = %d, want 0 (stderr=%s)", code, errBuf.String())
		}
		if _, err := os.Stat(outSVG); err != nil {
			t.Fatalf("expected %s to be written with --no-lint: %v", outSVG, err)
		}
	})
}

func TestInProcessLeakCheckAndDenyList(t *testing.T) {
	t.Run("blocks leaked URL and split JSON tokens with exit 1 before writing outputs", func(t *testing.T) {
		const splitAndURLLeakScene = `{
  "type": "excalidraw",
  "version": 2,
  "appState": {"viewBackgroundColor": "#FEFEFE"},
  "elements": [
    {
      "id": "b1",
      "type": "rectangle",
      "x": 20, "y": 20, "width": 260, "height": 90,
      "strokeColor": "#1E1E1E",
      "backgroundColor": "#DBEAFE",
      "link": "https://jira.internal.corp/browse/SEC-101"
    },
    {
      "id": "t1",
      "type": "text",
      "x": 40, "y": 40, "width": 100, "height": 20,
      "strokeColor": "#1E1E1E",
      "text": "dev.lead@\ninternal",
      "fontSize": 16
    },
    {
      "id": "t2",
      "type": "text",
      "x": 140, "y": 40, "width": 100, "height": 20,
      "strokeColor": "#1E1E1E",
      "text": ".corp.io",
      "fontSize": 16
    }
  ]
}`
		dir := t.TempDir()
		scenePath := filepath.Join(dir, "leaky.excalidraw")
		if err := os.WriteFile(scenePath, []byte(splitAndURLLeakScene), 0o644); err != nil {
			t.Fatal(err)
		}
		outSVG := filepath.Join(dir, "leaky.svg")
		outPNG := filepath.Join(dir, "leaky.png")

		var out, errBuf bytes.Buffer
		code := Run([]string{scenePath, "-o", outSVG, "-o", outPNG}, &out, &errBuf)
		if code != 1 {
			t.Fatalf("Run(leaky) = %d, want 1\nout=%s\nerr=%s", code, out.String(), errBuf.String())
		}
		if !strings.Contains(out.String(), "[url]") || !strings.Contains(out.String(), "[email]") {
			t.Fatalf("expected both [url] and split [email] hits, got:\n%s", out.String())
		}
		if _, err := os.Stat(outSVG); !os.IsNotExist(err) {
			t.Fatalf("leaked SVG must not be written to disk")
		}
		if _, err := os.Stat(outPNG); !os.IsNotExist(err) {
			t.Fatalf("leaked PNG must not be written to disk")
		}

		// Also verify stdin '-' scrubs temp file path to <stdin> on leak failure.
		out.Reset()
		errBuf.Reset()
		if code := runWithStdin([]string{"-", "-o", outSVG}, strings.NewReader(splitAndURLLeakScene), &out, &errBuf); code != 1 {
			t.Fatalf("runWithStdin(leaky) = %d, want 1", code)
		}
		if !strings.Contains(out.String(), "<stdin>") || strings.Contains(out.String(), "vizctl-stdin-") {
			t.Fatalf("expected <stdin> label without temp filename leak, got:\n%s", out.String())
		}

		// --no-leak-check bypasses the gate when explicitly requested.
		out.Reset()
		errBuf.Reset()
		if code := Run([]string{scenePath, "-o", outSVG, "--no-leak-check"}, &out, &errBuf); code != 0 {
			t.Fatalf("Run(--no-leak-check) = %d, want 0 (stderr=%s)", code, errBuf.String())
		}
	})

	t.Run("allow-host permits allowed domain and deny-list blocks forbidden terms or bad containment", func(t *testing.T) {
		const hostAndCodenameScene = `{
  "type": "excalidraw",
  "version": 2,
  "appState": {"viewBackgroundColor": "#FEFEFE"},
  "elements": [
    {
      "id": "fr-1",
      "type": "frame",
      "name": "Slide",
      "x": 0, "y": 0, "width": 360, "height": 180
    },
    {
      "id": "b1",
      "type": "rectangle",
      "frameId": "fr-1",
      "x": 20, "y": 20, "width": 280, "height": 90,
      "strokeColor": "#1E1E1E",
      "backgroundColor": "#DBEAFE",
      "link": "https://docs.partner.example/spec"
    },
    {
      "id": "t1",
      "type": "text",
      "frameId": "fr-1",
      "x": 40, "y": 50, "width": 220, "height": 24,
      "strokeColor": "#1E1E1E",
      "text": "Project SUNBURST Gateway",
      "fontSize": 16
    }
  ]
}`
		workDir := t.TempDir()
		denyDir := t.TempDir()
		scenePath := filepath.Join(workDir, "partner.excalidraw")
		if err := os.WriteFile(scenePath, []byte(hostAndCodenameScene), 0o644); err != nil {
			t.Fatal(err)
		}

		// 1. With --allow-host and clean deny-list outside workDir: exit 0.
		cleanDeny := filepath.Join(denyDir, "clean-deny.txt")
		if err := os.WriteFile(cleanDeny, []byte("word:unrelated\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		outSVG := filepath.Join(workDir, "partner.svg")
		var out, errBuf bytes.Buffer
		code := Run([]string{
			scenePath,
			"-o", outSVG,
			"--allow-host", "docs.partner.example",
			"--deny-list", cleanDeny,
		}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("expected exit 0 with --allow-host + clean deny-list, got %d (out=%s err=%s)", code, out.String(), errBuf.String())
		}

		// 2. Deny-list matching "word:sunburst": exit 1 ([deny]).
		hitDeny := filepath.Join(denyDir, "hit-deny.txt")
		if err := os.WriteFile(hitDeny, []byte("word:sunburst\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		errBuf.Reset()
		code = Run([]string{
			scenePath,
			"-o", filepath.Join(workDir, "blocked.svg"),
			"--allow-host", "docs.partner.example",
			"--deny-list", hitDeny,
		}, &out, &errBuf)
		if code != 1 || !strings.Contains(out.String(), "[deny]") {
			t.Fatalf("expected exit 1 with [deny], got code=%d out=%s err=%s", code, out.String(), errBuf.String())
		}

		// 3. Bad --deny-list cases must all exit 2:
		// 3a. Deny-list inside --all-frames output directory (including stdin '-' input!).
		framesDir := filepath.Join(workDir, "frames")
		insideDeny := filepath.Join(framesDir, "sub", "deny.txt")
		if err := os.MkdirAll(filepath.Dir(insideDeny), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(insideDeny, []byte("secret\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out.Reset()
		errBuf.Reset()
		code = runWithStdin([]string{
			"-", "--all-frames", "-o", framesDir, "--deny-list", insideDeny,
		}, strings.NewReader(hostAndCodenameScene), &out, &errBuf)
		if code != 2 || !strings.Contains(errBuf.String(), "resolves inside scanned target") {
			t.Fatalf("expected exit 2 for deny-list inside --all-frames dir, got code=%d err=%q", code, errBuf.String())
		}

		// 3b. Deny-list matching input or output file path -> exit 2.
		out.Reset()
		errBuf.Reset()
		code = Run([]string{scenePath, "-o", outSVG, "--deny-list", outSVG}, &out, &errBuf)
		if code != 2 {
			t.Fatalf("expected exit 2 when --deny-list matches -o target, got %d (err=%q)", code, errBuf.String())
		}

		// 3c. Missing deny-list file -> exit 2.
		out.Reset()
		errBuf.Reset()
		code = Run([]string{scenePath, "-o", outSVG, "--deny-list", filepath.Join(denyDir, "missing.txt")}, &out, &errBuf)
		if code != 2 {
			t.Fatalf("expected exit 2 on missing --deny-list, got %d", code)
		}
	})
}

func TestCLIUsageAndParseErrorsExit2(t *testing.T) {
	dir := t.TempDir()
	badJSON := filepath.Join(dir, "broken.excalidraw")
	if err := os.WriteFile(badJSON, []byte(`{"elements": "not-an-array"`), 0o644); err != nil {
		t.Fatal(err)
	}
	validScene := filepath.Join(dir, "valid.excalidraw")
	if err := os.WriteFile(validScene, []byte(cleanArchSceneJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	// --help exits 0 for both Run and RunLint.
	var out, errBuf bytes.Buffer
	if code := Run([]string{"--help"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "render-excalidraw") {
		t.Fatalf("Run(--help) = %d, out=%q", code, out.String())
	}
	out.Reset()
	if code := RunLint([]string{"-h"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), "lint-excalidraw") {
		t.Fatalf("RunLint(-h) = %d, out=%q", code, out.String())
	}

	exit2RenderCases := [][]string{
		{},                        // missing args
		{validScene},              // neither -o nor --preview/--preview-1x
		{validScene, "--unknown"}, // unknown flag
		{validScene, "-o", filepath.Join(dir, "x.pdf")},                            // unknown extension without --format
		{validScene, "-o", filepath.Join(dir, "x.svg"), "--format", "png"},         // conflicting single-file format
		{validScene, "-o", filepath.Join(dir, "x.png"), "--scale", "0"},            // invalid scale
		{validScene, "-o", filepath.Join(dir, "x.png"), "--theme", "neon"},         // invalid theme
		{validScene, "-o", filepath.Join(dir, "x.png"), "--timeout", "0"},          // invalid timeout
		{validScene, "--preview-1x", filepath.Join(dir, "x.svg")},                  // non-png --preview-1x
		{badJSON, "-o", filepath.Join(dir, "x.svg")},                               // malformed JSON
		{filepath.Join(dir, "nope.excalidraw"), "-o", filepath.Join(dir, "x.svg")}, // missing input
	}
	for _, args := range exit2RenderCases {
		out.Reset()
		errBuf.Reset()
		if code := Run(args, &out, &errBuf); code != 2 {
			t.Errorf("Run(%v) = %d, want 2 (err=%q)", args, code, errBuf.String())
		}
	}

	exit2LintCases := [][]string{
		{},
		{"--unknown"},
		{badJSON},
		{filepath.Join(dir, "nope.excalidraw")},
	}
	for _, args := range exit2LintCases {
		out.Reset()
		errBuf.Reset()
		if code := RunLint(args, &out, &errBuf); code != 2 {
			t.Errorf("RunLint(%v) = %d, want 2 (err=%q)", args, code, errBuf.String())
		}
	}
}

func TestLintRulesE5E6E7AndDeltaDiagram(t *testing.T) {
	t.Run("clean PT-BR design-system delta diagram passes --strict with zero warnings", func(t *testing.T) {
		const deltaScene = `{
  "type": "excalidraw",
  "version": 2,
  "appState": {"viewBackgroundColor": "#FEFEFE"},
  "elements": [
    {
      "id": "title",
      "type": "text",
      "x": 30, "y": 16, "width": 640, "height": 28,
      "strokeColor": "#1F2233",
      "text": "Como o Outbox Relay evita perda de eventos na api-prescricao?",
      "fontSize": 20, "fontFamily": 2
    },
    {
      "id": "subtitle",
      "type": "text",
      "x": 30, "y": 48, "width": 640, "height": 20,
      "strokeColor": "#4A5169",
      "text": "Todo lote confirmado em <= 45 ms (p95) | C4 Container | S3 archive DRL-0042 v2",
      "fontSize": 14, "fontFamily": 2
    },
    {
      "id": "eks-boundary",
      "type": "rectangle",
      "x": 20, "y": 80, "width": 660, "height": 280,
      "strokeColor": "#656D8A",
      "backgroundColor": "#FAFAFF",
      "fillStyle": "solid",
      "strokeWidth": 1.5,
      "strokeStyle": "dashed"
    },
    {
      "id": "eks-label",
      "type": "text",
      "x": 36, "y": 90, "width": 260, "height": 20,
      "strokeColor": "#4A5169",
      "text": "Cluster EKS Produção (Produção)",
      "fontSize": 14, "fontFamily": 2
    },
    {
      "id": "api-box",
      "type": "rectangle",
      "x": 40, "y": 130, "width": 240, "height": 80,
      "strokeColor": "#1F2233",
      "backgroundColor": "#F5F5FF",
      "fillStyle": "solid",
      "strokeWidth": 1.5,
      "strokeStyle": "solid",
      "boundElements": [
        {"id": "api-txt", "type": "text"},
        {"id": "arr-outbox", "type": "arrow"},
        {"id": "arr-legacy", "type": "arrow"}
      ]
    },
    {
      "id": "api-txt",
      "type": "text",
      "x": 55, "y": 150, "width": 210, "height": 40,
      "strokeColor": "#1F2233",
      "text": "api-prescricao\n[Go HTTP API]",
      "fontSize": 16, "fontFamily": 2,
      "containerId": "api-box"
    },
    {
      "id": "outbox-box",
      "type": "rectangle",
      "x": 380, "y": 120, "width": 270, "height": 76,
      "strokeColor": "#197B42",
      "backgroundColor": "#E9FDF3",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "solid",
      "boundElements": [
        {"id": "outbox-txt", "type": "text"},
        {"id": "arr-outbox", "type": "arrow"},
        {"id": "arr-retry", "type": "arrow"}
      ]
    },
    {
      "id": "outbox-txt",
      "type": "text",
      "x": 395, "y": 138, "width": 240, "height": 40,
      "strokeColor": "#1F2233",
      "text": "+ Outbox Relay\n[Go Worker, poll 500 ms]",
      "fontSize": 16, "fontFamily": 2,
      "containerId": "outbox-box"
    },
    {
      "id": "retry-box",
      "type": "rectangle",
      "x": 380, "y": 215, "width": 270, "height": 76,
      "strokeColor": "#754E13",
      "backgroundColor": "#FFF7E0",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "dashed",
      "boundElements": [
        {"id": "retry-txt", "type": "text"},
        {"id": "arr-retry", "type": "arrow"}
      ]
    },
    {
      "id": "retry-txt",
      "type": "text",
      "x": 395, "y": 233, "width": 240, "height": 40,
      "strokeColor": "#1F2233",
      "text": "~ Retry Worker\n(3 tentativas, backoff 2 s)",
      "fontSize": 16, "fontFamily": 2,
      "containerId": "retry-box"
    },
    {
      "id": "legacy-box",
      "type": "rectangle",
      "x": 40, "y": 250, "width": 240, "height": 76,
      "strokeColor": "#4A5169",
      "backgroundColor": "#F2F2F2",
      "fillStyle": "solid",
      "strokeWidth": 1.5,
      "strokeStyle": "dashed",
      "boundElements": [
        {"id": "legacy-txt", "type": "text"},
        {"id": "arr-legacy", "type": "arrow"}
      ]
    },
    {
      "id": "legacy-txt",
      "type": "text",
      "x": 55, "y": 268, "width": 210, "height": 40,
      "strokeColor": "#4A5169",
      "text": "- Fila Legada\n[RabbitMQ]",
      "fontSize": 16, "fontFamily": 2,
      "containerId": "legacy-box"
    },
    {
      "id": "legacy-strike",
      "type": "line",
      "x": 55, "y": 278, "width": 130, "height": 0,
      "strokeColor": "#4A5169",
      "strokeWidth": 1.5,
      "points": [[0, 0], [130, 0]]
    },
    {
      "id": "arr-outbox",
      "type": "arrow",
      "x": 280, "y": 160, "width": 100, "height": 0,
      "strokeColor": "#1F2233", "strokeWidth": 2,
      "points": [[0, 0], [100, 0]],
      "startBinding": {"elementId": "api-box", "focus": 0, "gap": 4},
      "endBinding": {"elementId": "outbox-box", "focus": 0, "gap": 4}
    },
    {
      "id": "arr-retry",
      "type": "arrow",
      "x": 515, "y": 196, "width": 0, "height": 19,
      "strokeColor": "#1F2233", "strokeWidth": 2,
      "points": [[0, 0], [0, 19]],
      "startBinding": {"elementId": "outbox-box", "focus": 0, "gap": 2},
      "endBinding": {"elementId": "retry-box", "focus": 0, "gap": 2}
    },
    {
      "id": "arr-legacy",
      "type": "arrow",
      "x": 160, "y": 210, "width": 0, "height": 40,
      "strokeColor": "#4A5169", "strokeWidth": 1.5, "strokeStyle": "dashed",
      "points": [[0, 0], [0, 40]],
      "startBinding": {"elementId": "api-box", "focus": 0, "gap": 2},
      "endBinding": {"elementId": "legacy-box", "focus": 0, "gap": 2}
    },
    {
      "id": "swatch-add",
      "type": "rectangle",
      "x": 20, "y": 384, "width": 20, "height": 14,
      "strokeColor": "#197B42", "backgroundColor": "#E9FDF3", "fillStyle": "solid"
    },
    {
      "id": "swatch-mod",
      "type": "rectangle",
      "x": 220, "y": 384, "width": 20, "height": 14,
      "strokeColor": "#754E13", "backgroundColor": "#FFF7E0", "fillStyle": "solid", "strokeStyle": "dashed"
    },
    {
      "id": "legend-txt",
      "type": "text",
      "x": 48, "y": 380, "width": 630, "height": 22,
      "strokeColor": "#1F2233",
      "text": "Legenda: + Adicionado (borda sólida) | ~ Modificado (tracejada) | - Removido (tachado) | Sólido neutro: baseline inalterado",
      "fontSize": 13, "fontFamily": 2
    }
  ]
}`
		dir := t.TempDir()
		scenePath := filepath.Join(dir, "service-delta.excalidraw")
		if err := os.WriteFile(scenePath, []byte(deltaScene), 0o644); err != nil {
			t.Fatal(err)
		}

		var out, errBuf bytes.Buffer
		if code := RunLint([]string{"--strict", scenePath}, &out, &errBuf); code != 0 {
			t.Fatalf("RunLint(--strict) = %d, want 0\nout:\n%s\nerr:\n%s", code, out.String(), errBuf.String())
		}
		if !strings.Contains(out.String(), "0 fail(s), 0 warning(s)") {
			t.Fatalf("expected 0 warnings on clean design-system delta diagram, got:\n%s", out.String())
		}

		// Also verify render-excalidraw --strict succeeds end-to-end.
		out.Reset()
		errBuf.Reset()
		svgOut := filepath.Join(dir, "service-delta.svg")
		previewOut := filepath.Join(dir, "service-delta-1x.png")
		if code := Run([]string{scenePath, "--strict", "-o", svgOut, "--preview-1x", previewOut}, &out, &errBuf); code != 0 {
			t.Fatalf("Run(--strict) = %d, want 0\nstderr:\n%s", code, errBuf.String())
		}
	})

	t.Run("E5 catches missing glyph bad stroke styles and missing legend", func(t *testing.T) {
		cases := []struct {
			name    string
			json    string
			wantSub string
		}{
			{
				name: "tinted shape without prefix glyph",
				json: `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
					{"id":"b1","type":"rectangle","x":10,"y":10,"width":220,"height":70,"strokeColor":"#197B42","backgroundColor":"#E9FDF3"},
					{"id":"t1","type":"text","x":24,"y":32,"width":180,"height":24,"strokeColor":"#1F2233","text":"Outbox Relay","fontSize":16,"containerId":"b1"}
				]}`,
				wantSub: "without a prefix glyph",
			},
			{
				name: "modified ~ with solid strokeStyle",
				json: `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
					{"id":"b1","type":"rectangle","x":10,"y":10,"width":220,"height":70,"strokeColor":"#754E13","backgroundColor":"#FFF7E0","strokeStyle":"solid"},
					{"id":"t1","type":"text","x":24,"y":32,"width":180,"height":24,"strokeColor":"#1F2233","text":"~ Retry Worker","fontSize":16,"containerId":"b1"},
					{"id":"leg","type":"text","x":10,"y":110,"width":300,"height":20,"strokeColor":"#1F2233","text":"Legenda: ~ modificado","fontSize":13}
				]}`,
				wantSub: `modified (~) rectangle "b1" uses strokeStyle "solid"`,
			},
			{
				name: "removed - with solid strokeStyle",
				json: `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
					{"id":"b1","type":"rectangle","x":10,"y":10,"width":220,"height":70,"strokeColor":"#4A5169","backgroundColor":"#F2F2F2","strokeStyle":"solid"},
					{"id":"t1","type":"text","x":24,"y":32,"width":180,"height":24,"strokeColor":"#4A5169","text":"- Fila Legada","fontSize":16,"containerId":"b1"},
					{"id":"leg","type":"text","x":10,"y":110,"width":300,"height":20,"strokeColor":"#1F2233","text":"Legenda: - removido","fontSize":13}
				]}`,
				wantSub: `removed (-) rectangle "b1" uses strokeStyle "solid"`,
			},
			{
				name: "fault ✗ with thin solid strokeWidth",
				json: `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
					{"id":"b1","type":"rectangle","x":10,"y":10,"width":240,"height":70,"strokeColor":"#B6363A","backgroundColor":"#FEF5F5","strokeStyle":"solid","strokeWidth":1.5},
					{"id":"t1","type":"text","x":24,"y":32,"width":190,"height":24,"strokeColor":"#1F2233","text":"✗ Reserva Expirada","fontSize":16,"containerId":"b1"},
					{"id":"leg","type":"text","x":10,"y":110,"width":300,"height":20,"strokeColor":"#1F2233","text":"Legenda: ✗ falha","fontSize":13}
				]}`,
				wantSub: `fault/rejected (✗) rectangle "b1" uses thin "solid" stroke`,
			},
			{
				name: "delta glyph without legend",
				json: `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
					{"id":"b1","type":"rectangle","x":10,"y":10,"width":220,"height":70,"strokeColor":"#197B42","backgroundColor":"#E9FDF3","strokeWidth":2},
					{"id":"t1","type":"text","x":24,"y":32,"width":180,"height":24,"strokeColor":"#1F2233","text":"+ Outbox Relay","fontSize":16,"containerId":"b1"}
				]}`,
				wantSub: "without a legend indicator",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var out, errBuf bytes.Buffer
				code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(tc.json), &out, &errBuf)
				if code != 1 {
					t.Fatalf("RunLint(--strict) = %d, want 1\nout=%s\nerr=%s", code, out.String(), errBuf.String())
				}
				if !strings.Contains(out.String(), "[WARN] E5") || !strings.Contains(out.String(), tc.wantSub) {
					t.Fatalf("expected [WARN] E5 containing %q, got:\n%s", tc.wantSub, out.String())
				}
			})
		}
	})

	t.Run("E6 catches placeholders and invented short-codes without false positives", func(t *testing.T) {
		badLabels := []string{
			"Serviço foo",
			"Worker bar",
			"Fila baz",
			"TODO definir contrato",
			"Latência TBD",
			"Processa N items por lote",
			"Retorna M itens",
			"Descrição lorem ipsum",
			"Módulo K01",
			"Etapa S1",
			"Regra R2",
			"Componente RL",
			"Fluxo F02",
		}
		for _, label := range badLabels {
			sceneJSON := `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[` +
				`{"id":"t1","type":"text","x":10,"y":10,"width":300,"height":24,"strokeColor":"#1F2233","text":` + `"` + label + `"` + `,"fontSize":16}]}`
			var out, errBuf bytes.Buffer
			if code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(sceneJSON), &out, &errBuf); code != 1 || !strings.Contains(out.String(), "[WARN] E6") {
				t.Errorf("label %q: expected E6 warning under --strict (exit 1), got code=%d out=%s", label, code, out.String())
			}
		}

		cleanLabels := []string{
			"Todo evento gravado em transação única",
			"Search bar superior",
			"Status bar do prontuário",
			"Retry Loop (RL) com backoff exponencial",
			"C4 Container: HTTP/2 + AWS S3 + api/v2",
			"Latência p95 <= 40 ms (p50 = 12 ms)",
			"Etiqueta north/DRL-0042/3?due=2026-12-15",
		}
		for _, label := range cleanLabels {
			sceneJSON := `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[` +
				`{"id":"t1","type":"text","x":10,"y":10,"width":460,"height":24,"strokeColor":"#1F2233","text":` + `"` + label + `"` + `,"fontSize":16}]}`
			var out, errBuf bytes.Buffer
			if code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(sceneJSON), &out, &errBuf); code != 0 {
				t.Errorf("clean label %q triggered false positive:\n%s", label, out.String())
			}
		}
	})

	t.Run("E7 catches horizontal monospace and vertical text overflow inside containers", func(t *testing.T) {
		// 1. Horizontal overflow via containerId.
		const horizOverflow = `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
			{"id":"box-narrow","type":"rectangle","x":20,"y":20,"width":110,"height":60,"strokeColor":"#1F2233","backgroundColor":"#F5F5FF"},
			{"id":"txt-wide","type":"text","x":25,"y":36,"width":100,"height":24,"strokeColor":"#1F2233","text":"Serviço Assíncrono de Prescrição Digital","fontSize":16,"containerId":"box-narrow"}
		]}`
		var out, errBuf bytes.Buffer
		if code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(horizOverflow), &out, &errBuf); code != 1 || !strings.Contains(out.String(), "[WARN] E7") {
			t.Fatalf("expected E7 horizontal overflow, got code=%d out=%s", code, out.String())
		}

		// 2. Monospace (fontFamily: 3) overflow in 210px box vs clean fit in 360px box.
		const monoOverflow = `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
			{"id":"box-mono","type":"rectangle","x":20,"y":20,"width":210,"height":50,"strokeColor":"#1F2233","backgroundColor":"#F2F2F2"},
			{"id":"txt-mono","type":"text","x":30,"y":34,"width":190,"height":22,"strokeColor":"#1F2233","text":"north/DRL-0042/3?due=2026-12-15","fontSize":16,"fontFamily":3}
		]}`
		out.Reset()
		errBuf.Reset()
		if code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(monoOverflow), &out, &errBuf); code != 1 || !strings.Contains(out.String(), "[WARN] E7") {
			t.Fatalf("expected E7 monospace overflow on 210px box, got code=%d out=%s", code, out.String())
		}

		const monoFits = `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
			{"id":"box-mono","type":"rectangle","x":20,"y":20,"width":360,"height":50,"strokeColor":"#1F2233","backgroundColor":"#F2F2F2"},
			{"id":"txt-mono","type":"text","x":30,"y":34,"width":330,"height":22,"strokeColor":"#1F2233","text":"north/DRL-0042/3?due=2026-12-15","fontSize":16,"fontFamily":3}
		]}`
		out.Reset()
		errBuf.Reset()
		if code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(monoFits), &out, &errBuf); code != 0 {
			t.Fatalf("expected 360px monospace box to fit cleanly, got:\n%s", out.String())
		}

		// 3. Vertical multi-line height overflow on visually positioned unbound text.
		const vertOverflow = `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
			{"id":"box-short","type":"rectangle","x":20,"y":20,"width":240,"height":52,"strokeColor":"#1F2233","backgroundColor":"#F5F5FF"},
			{"id":"txt-tall","type":"text","x":40,"y":24,"width":180,"height":80,"strokeColor":"#1F2233","text":"Linha 1\nLinha 2\nLinha 3\nLinha 4","fontSize":16}
		]}`
		out.Reset()
		errBuf.Reset()
		if code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(vertOverflow), &out, &errBuf); code != 1 || !strings.Contains(out.String(), "[WARN] E7") {
			t.Fatalf("expected E7 vertical height overflow, got code=%d out=%s", code, out.String())
		}
	})
}

func TestLintE7LabelMasksAndE5VectorGlyphs(t *testing.T) {
	t.Run("E7 ignores borderless single-line label mask pills that fit horizontally", func(t *testing.T) {
		const maskScene = `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
			{"id":"mask-transp","type":"rectangle","x":120,"y":200,"width":200,"height":22,"strokeColor":"transparent","backgroundColor":"#FEFEFE","strokeWidth":0},
			{"id":"txt-transp","type":"text","x":128,"y":203,"width":184,"height":18,"strokeColor":"#1F2233","text":"1. GET /v1/receitas","fontSize":14},
			{"id":"mask-bg","type":"rectangle","x":120,"y":250,"width":200,"height":22,"strokeColor":"#FEFEFE","backgroundColor":"#FEFEFE","strokeWidth":0},
			{"id":"txt-bg","type":"text","x":128,"y":253,"width":184,"height":18,"strokeColor":"#1F2233","text":"2. 200 OK (receita)","fontSize":14}
		]}`
		fails, warns, err := parseAndLintBytes([]byte(maskScene), false)
		if err != nil {
			t.Fatalf("parseAndLintBytes error: %v", err)
		}
		if len(fails) != 0 {
			t.Fatalf("unexpected fails: %+v", fails)
		}
		for _, w := range warns {
			if w.Rule == "E7" {
				t.Fatalf("unexpected E7 warning on borderless label mask pill: %+v", w)
			}
		}
	})

	t.Run("E7 still flags borderless label mask when text overflows horizontally", func(t *testing.T) {
		const maskOverflow = `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
			{"id":"mask-narrow","type":"rectangle","x":120,"y":200,"width":100,"height":22,"strokeColor":"transparent","backgroundColor":"#FEFEFE","strokeWidth":0},
			{"id":"txt-wide","type":"text","x":124,"y":203,"width":92,"height":18,"strokeColor":"#1F2233","text":"1. POST /v1/prescricoes/assinar-lote","fontSize":14}
		]}`
		var out, errBuf bytes.Buffer
		if code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(maskOverflow), &out, &errBuf); code != 1 || !strings.Contains(out.String(), "[WARN] E7") {
			t.Fatalf("expected E7 horizontal overflow on narrow label mask, got code=%d out=%s", code, out.String())
		}
	})

	t.Run("E5 accepts vector checkmark and cross glyphs inside tinted boxes", func(t *testing.T) {
		const vectorScene = `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
			{"id":"ok-box","type":"rectangle","x":100,"y":100,"width":240,"height":28,"strokeColor":"#1D4ED8","backgroundColor":"#FAFAFA","strokeWidth":1.5,"strokeStyle":"solid"},
			{"id":"ok-ico","type":"line","x":110,"y":114,"width":10,"height":8,"strokeColor":"#1D4ED8","strokeWidth":2.2,"points":[[0,0],[4,4],[10,-4]]},
			{"id":"ok-txt","type":"text","x":128,"y":106,"width":180,"height":18,"strokeColor":"#1F2233","text":"válido (exp > agora)","fontSize":14},
			{"id":"err-box","type":"rectangle","x":100,"y":150,"width":260,"height":28,"strokeColor":"#B91C1C","backgroundColor":"#FAFAFA","strokeWidth":1.5,"strokeStyle":"dotted"},
			{"id":"err-a","type":"line","x":111,"y":160,"width":9,"height":9,"strokeColor":"#B91C1C","strokeWidth":2.2,"points":[[0,0],[9,9]]},
			{"id":"err-b","type":"line","x":111,"y":169,"width":9,"height":9,"strokeColor":"#B91C1C","strokeWidth":2.2,"points":[[0,0],[9,-9]]},
			{"id":"err-txt","type":"text","x":128,"y":156,"width":200,"height":18,"strokeColor":"#1F2233","text":"expirado (exp <= agora)","fontSize":14},
			{"id":"leg","type":"text","x":100,"y":210,"width":300,"height":20,"strokeColor":"#1F2233","text":"Legenda: válido / falha","fontSize":13}
		]}`
		var out, errBuf bytes.Buffer
		if code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(vectorScene), &out, &errBuf); code != 0 {
			t.Fatalf("expected vector glyphs to satisfy E5, got code=%d out=%s", code, out.String())
		}
	})

	t.Run("E5 still flags vector cross on thin solid strokeStyle", func(t *testing.T) {
		const badCrossStroke = `{"type":"excalidraw","version":2,"appState":{"viewBackgroundColor":"#FEFEFE"},"elements":[
			{"id":"err-box","type":"rectangle","x":100,"y":150,"width":260,"height":28,"strokeColor":"#B91C1C","backgroundColor":"#FEF5F5","strokeWidth":1.5,"strokeStyle":"solid"},
			{"id":"err-a","type":"line","x":111,"y":160,"width":9,"height":9,"strokeColor":"#B91C1C","strokeWidth":2.2,"points":[[0,0],[9,9]]},
			{"id":"err-b","type":"line","x":111,"y":169,"width":9,"height":9,"strokeColor":"#B91C1C","strokeWidth":2.2,"points":[[0,0],[9,-9]]},
			{"id":"err-txt","type":"text","x":128,"y":156,"width":200,"height":18,"strokeColor":"#1F2233","text":"expirado","fontSize":14},
			{"id":"leg","type":"text","x":100,"y":210,"width":300,"height":20,"strokeColor":"#1F2233","text":"Legenda: falha","fontSize":13}
		]}`
		var out, errBuf bytes.Buffer
		if code := runLintWithStdin([]string{"--strict", "-"}, strings.NewReader(badCrossStroke), &out, &errBuf); code != 1 || !strings.Contains(out.String(), `fault/rejected (✗)`) {
			t.Fatalf("expected E5 strokeStyle warning for vector cross on thin solid box, got code=%d out=%s", code, out.String())
		}
	})

	t.Run("blind-eval scratch fixtures", func(t *testing.T) {
		const base = "/Users/alex.rios/.gemini/antigravity/brain/3f65b36c-9307-42ff-855a-d2bf42bfa65b/scratch/blind-eval/sources"
		fixtures := []struct {
			name   string
			wantE7 int
			wantE5 int
		}{
			{name: "seq-04.excalidraw", wantE7: 0, wantE5: 0},
			{name: "seq-05.excalidraw", wantE7: 0, wantE5: 0},
			{name: "micro-02.excalidraw", wantE7: 0, wantE5: 6}, // 6 unprefixed seg_box_* URI chips; all 6 row_bg_* vector glyphs cleared
		}
		for _, fx := range fixtures {
			path := filepath.Join(base, fx.name)
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Skipf("scratch fixture %s not available: %v", path, err)
			}
			fails, warns, err := parseAndLintBytes(raw, false)
			if err != nil {
				t.Fatalf("%s: parse error: %v", fx.name, err)
			}
			if len(fails) != 0 {
				t.Errorf("%s: unexpected fails: %v", fx.name, fails)
			}
			var gotE5, gotE7 int
			for _, w := range warns {
				switch w.Rule {
				case "E5":
					gotE5++
				case "E7":
					gotE7++
				}
			}
			if gotE7 != fx.wantE7 || gotE5 != fx.wantE5 {
				t.Errorf("%s: got E5=%d E7=%d (total=%d), want E5=%d E7=%d\nwarns=%+v", fx.name, gotE5, gotE7, len(warns), fx.wantE5, fx.wantE7, warns)
			}
		}
	})
}
