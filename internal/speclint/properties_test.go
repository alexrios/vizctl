package speclint

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestObjectScaleSchemeForbiddenCaughtByL4(t *testing.T) {
	p := filepath.Join(t.TempDir(), "rainbow.vl.json")
	spec := `{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": "Rainbow nominal obj-scheme 2026",
  "data": {"values": [{"x": "a", "y": 1}, {"x": "b", "y": 2}]},
  "mark": "bar",
  "encoding": {
    "x": {"field": "x", "type": "nominal"},
    "y": {"field": "y", "type": "quantitative", "axis": {"title": "Count (un)"}},
    "color": {"field": "x", "type": "nominal", "scale": {"scheme": {"name": "rainbow", "extent": [0, 1]}}}
  }
}`
	if err := os.WriteFile(p, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf bytes.Buffer
	code := Run([]string{p}, &out, &errBuf)
	if code == 0 || !strings.Contains(out.String()+errBuf.String(), "L4") {
		t.Fatalf("expected L4 failure for object scheme rainbow, exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}
}

func TestCaseInsensitiveHasUnitAndRemoteURL(t *testing.T) {
	for _, s := range []string{"Tempo MS", "Prazo Dias", "Latência S"} {
		if !hasUnit(s) {
			t.Errorf("expected hasUnit(%q) = true", s)
		}
	}
	if !isRemoteURL("HTTPS://example.com/data.csv") {
		t.Errorf("expected HTTPS:// URL to be recognized as remote")
	}
}
