package chartrender

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChartRenderLeakedDataURLBlockedForPNGAndSVG(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "secret.csv")
	if err := os.WriteFile(csvPath, []byte("k,v\nghp_1234567890abcdefghijklmnopqrstuv,10\nnormal,20\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(dir, "leak.vl.json")
	spec := `{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": "Revenue increased 20%",
  "data": {"url": "secret.csv"},
  "mark": "bar",
  "encoding": {
    "x": {"field": "k", "type": "nominal"},
    "y": {"field": "v", "type": "quantitative", "axis": {"title": "Val (un)"}}
  }
}`
	if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	outPNG := filepath.Join(dir, "leaked.png")
	outSVG := filepath.Join(dir, "leaked.svg")
	var out, errBuf bytes.Buffer
	if code := Run([]string{specPath, "-o", outPNG, "-o", outSVG}, &out, &errBuf); code == 0 {
		t.Fatalf("expected leak-check to block leaked CSV in PNG/SVG")
	}
	for _, p := range []string{outPNG, outSVG} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("expected %s not to exist after leak-check failure, err=%v", p, err)
		}
	}
}

func TestNonOutfitFontDoesNotEmitOutfitWarning(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "sys.vl.json")
	spec := `{
  "title": "System font chart 2026",
  "data": {"values": [{"k": "A", "v": 10}, {"k": "B", "v": 20}]},
  "mark": "bar",
  "encoding": {
    "x": {"field": "k", "type": "nominal"},
    "y": {"field": "v", "type": "quantitative", "axis": {"title": "Val (un)"}}
  }
}`
	if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	emptyFonts := filepath.Join(dir, "fonts")
	if err := os.MkdirAll(emptyFonts, 0o755); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := runWithFontsDir([]string{specPath, "-o", filepath.Join(dir, "out.svg")}, emptyFonts, &out, &errBuf)
	if code != 0 {
		t.Fatalf("exit=%d err=%s", code, errBuf.String())
	}
	if strings.Contains(errBuf.String(), "Outfit") {
		t.Fatalf("unexpected Outfit warning for non-Outfit font: %s", errBuf.String())
	}
}

func TestEmbedLocalDataIgnoresProtocolRelativeURL(t *testing.T) {
	node := map[string]any{"data": map[string]any{"url": "//example.com/data.csv"}}
	if err := embedLocalData(node, t.TempDir(), nil); err != nil {
		t.Fatalf("protocol-relative URL should be ignored as remote, got: %v", err)
	}
}
