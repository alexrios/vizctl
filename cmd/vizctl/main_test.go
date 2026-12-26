package main

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDispatchHelpAndVersion(t *testing.T) {
	for _, args := range [][]string{
		{"--help"},
		{"-h"},
		{"help"},
		{"help", "version"},
		{"help", "help"},
	} {
		var out, errBuf bytes.Buffer
		if code := run(args, &out, &errBuf); code != 0 {
			t.Fatalf("run(%v) = %d, stderr=%s", args, code, errBuf.String())
		}
		if !strings.Contains(out.String(), "Usage: vizctl <command>") {
			t.Errorf("run(%v) missing usage header:\n%s", args, out.String())
		}
	}

	for _, args := range [][]string{
		{"version"},
		{"--version"},
		{"-v"},
	} {
		var out, errBuf bytes.Buffer
		if code := run(args, &out, &errBuf); code != 0 {
			t.Fatalf("run(%v) = %d, stderr=%s", args, code, errBuf.String())
		}
		s := out.String()
		if !strings.Contains(s, "vizctl "+version) || !strings.Contains(s, "godraw ") || !strings.Contains(s, "vego ") || !strings.Contains(s, "d2 ") {
			t.Errorf("unexpected version output: %s", s)
		}
	}

	// doctor must report godraw/vego/d2 and must not check external binaries (Chrome or d2 on PATH).
	{
		var out, errBuf bytes.Buffer
		if code := run([]string{"doctor"}, &out, &errBuf); code != 0 {
			t.Fatalf("run([doctor]) = %d, stderr=%s", code, errBuf.String())
		}
		s := out.String()
		if !strings.Contains(s, "godraw ") || !strings.Contains(s, "vego ") || !strings.Contains(s, "d2 ") {
			t.Errorf("doctor missing embedded engine versions:\n%s", s)
		}
		if strings.Contains(strings.ToLower(s), "chrome") {
			t.Errorf("doctor unexpectedly mentions chrome:\n%s", s)
		}
		if strings.Contains(s, "[miss] d2") || strings.Contains(s, "[ok]   d2") {
			t.Errorf("doctor unexpectedly checks external d2 binary:\n%s", s)
		}
	}
}

func TestHelpDelegationAcrossAllSubcommandsAndAliases(t *testing.T) {
	commands := []string{
		"render-excalidraw",
		"excalidraw",
		"draw",
		"lint-excalidraw",
		"render-d2",
		"d2",
		"leak-check",
		"lint-d2",
		"validate-palette",
		"lint-chart",
		"lint-spec",
		"render-chart",
		"render",
		"lint-table",
		"tokens",
		"mcp",
	}

	for _, cmd := range commands {
		var out1, err1 bytes.Buffer
		if code := run([]string{cmd, "--help"}, &out1, &err1); code != 0 {
			t.Errorf("run([%s --help]) = %d, stderr=%s", cmd, code, err1.String())
		}
		if out1.Len() == 0 {
			t.Errorf("run([%s --help]) produced empty stdout", cmd)
		}

		var out2, err2 bytes.Buffer
		if code := run([]string{"help", cmd}, &out2, &err2); code != 0 {
			t.Errorf("run([help %s]) = %d, stderr=%s", cmd, code, err2.String())
		}
		if out2.String() != out1.String() {
			t.Errorf("help %s differed from %s --help", cmd, cmd)
		}
	}
}

func TestDispatchErrorsReturnTwo(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{},
		{"unknown-subcmd"},
		{"help", "unknown-subcmd"},
		{"help", "tokens", "extra"},
		{"version", "extra"},
	} {
		var out, errBuf bytes.Buffer
		if code := run(args, &out, &errBuf); code != 2 {
			t.Errorf("run(%v) = %d, want 2", args, code)
		}
		if errBuf.Len() == 0 {
			t.Errorf("run(%v) expected message on stderr", args)
		}
	}
}

func TestEndToEndSubcommandSmoke(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("VIZCTL_PROFILE", "")
	t.Setenv("VIZCTL_TOKENS_FILE", "")
	t.Setenv("VIZCTL_THEME_FILE", "")
	t.Setenv("VIZCTL_THEME_DARK_FILE", "")
	tmp := t.TempDir()

	// 1. tokens
	{
		var out, errBuf bytes.Buffer
		if code := run([]string{"tokens", "--scope", "table", "--format", "json"}, &out, &errBuf); code != 0 {
			t.Fatalf("tokens failed: code=%d stderr=%s", code, errBuf.String())
		}
		if !strings.Contains(out.String(), `"size_table_pt": 11`) {
			t.Errorf("unexpected tokens output: %s", out.String())
		}
	}

	// 2. validate-palette
	{
		var out, errBuf bytes.Buffer
		code := run([]string{"validate-palette", "#0072B2,#D55E00,#009E73,#C026D3,#A16207,#0284C7", "--mode", "light"}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("validate-palette failed: code=%d out=%s stderr=%s", code, out.String(), errBuf.String())
		}
	}

	// 3. lint-chart & alias lint-spec
	specFile := filepath.Join(tmp, "ok.vl.json")
	specContent := `{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": {"text": "MAU cresceu 13% no semestre"},
  "data": {"values": [{"m": "jan", "v": 10}, {"m": "fev", "v": 12}]},
  "mark": "bar",
  "encoding": {
    "x": {"field": "m", "type": "ordinal"},
    "y": {"field": "v", "type": "quantitative", "axis": {"title": "Usuários (un)"}}
  }
}`
	if err := os.WriteFile(specFile, []byte(specContent), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, alias := range []string{"lint-chart", "lint-spec"} {
		var out, errBuf bytes.Buffer
		if code := run([]string{alias, specFile}, &out, &errBuf); code != 0 {
			t.Fatalf("%s failed: code=%d out=%s stderr=%s", alias, code, out.String(), errBuf.String())
		}
	}

	// 4. lint-table
	tblFile := filepath.Join(tmp, "ok.md")
	tblContent := "Tabela 1. Latência por serviço.\n\n| Serviço | p95 (ms) |\n|---|---:|\n| api | 120,0 |\n"
	if err := os.WriteFile(tblFile, []byte(tblContent), 0o644); err != nil {
		t.Fatal(err)
	}
	{
		var out, errBuf bytes.Buffer
		if code := run([]string{"lint-table", tblFile}, &out, &errBuf); code != 0 {
			t.Fatalf("lint-table failed: code=%d out=%s stderr=%s", code, out.String(), errBuf.String())
		}
	}

	// 5. lint-d2 & render-d2
	d2File := filepath.Join(tmp, "ok.d2")
	d2Content := `direction: right
title: "Order Service Containers"
api: "Order API\n[Go]" { class: container }
db: "Orders DB\n[PostgreSQL]" { class: database }
api -> db: "Reads and writes orders [SQL]"
legend: "Legend" {
  c: "Container" { class: container }
  d: "Database" { class: database }
}
`
	if err := os.WriteFile(d2File, []byte(d2Content), 0o644); err != nil {
		t.Fatal(err)
	}
	{
		var out, errBuf bytes.Buffer
		if code := run([]string{"lint-d2", d2File}, &out, &errBuf); code != 0 {
			t.Fatalf("lint-d2 failed: code=%d out=%s stderr=%s", code, out.String(), errBuf.String())
		}
	}
	{
		outD2SVG := filepath.Join(tmp, "ok-d2.svg")
		outD2PNG := filepath.Join(tmp, "ok-d2.png")
		var out, errBuf bytes.Buffer
		if code := run([]string{"render-d2", d2File, "-o", outD2SVG, "-o", outD2PNG}, &out, &errBuf); code != 0 {
			t.Fatalf("render-d2 failed: code=%d out=%s stderr=%s", code, out.String(), errBuf.String())
		}
		if _, err := os.Stat(outD2SVG); err != nil {
			t.Errorf("expected %s: %v", outD2SVG, err)
		}
		if _, err := os.Stat(outD2PNG); err != nil {
			t.Errorf("expected %s: %v", outD2PNG, err)
		}
	}

	// 6. lint-excalidraw & render-excalidraw
	sceneFile := filepath.Join(tmp, "scene.excalidraw")
	sceneContent := `{
  "type": "excalidraw",
  "version": 2,
  "appState": {"viewBackgroundColor": "#FFFFFF"},
  "elements": [
    {
      "id": "box1",
      "type": "rectangle",
      "x": 20,
      "y": 20,
      "width": 220,
      "height": 80,
      "strokeColor": "#1F2233",
      "backgroundColor": "#F5F5FF",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "roughness": 0
    },
    {
      "id": "txt1",
      "type": "text",
      "x": 50,
      "y": 48,
      "width": 160,
      "height": 24,
      "text": "Order API",
      "fontSize": 18,
      "fontFamily": 1,
      "strokeColor": "#1F2233",
      "containerId": "box1"
    }
  ]
}`
	if err := os.WriteFile(sceneFile, []byte(sceneContent), 0o644); err != nil {
		t.Fatal(err)
	}
	{
		var out, errBuf bytes.Buffer
		if code := run([]string{"lint-excalidraw", sceneFile, "--strict"}, &out, &errBuf); code != 0 {
			t.Fatalf("lint-excalidraw failed: code=%d out=%s stderr=%s", code, out.String(), errBuf.String())
		}
	}
	outSVG := filepath.Join(tmp, "scene.svg")
	outPreview := filepath.Join(tmp, "scene-1x.png")
	{
		var out, errBuf bytes.Buffer
		code := run([]string{"render-excalidraw", sceneFile, "-o", outSVG, "--preview-1x", outPreview}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("render-excalidraw failed: code=%d out=%s stderr=%s", code, out.String(), errBuf.String())
		}
		if _, err := os.Stat(outSVG); err != nil {
			t.Errorf("expected %s: %v", outSVG, err)
		}
		if _, err := os.Stat(outPreview); err != nil {
			t.Errorf("expected %s: %v", outPreview, err)
		}
	}

	// 7. leak-check across generated fixtures
	{
		var out, errBuf bytes.Buffer
		if code := run([]string{"leak-check", tmp}, &out, &errBuf); code != 0 {
			t.Fatalf("leak-check failed: code=%d out=%s stderr=%s", code, out.String(), errBuf.String())
		}
	}
}

func TestFormatJSONSubcommands(t *testing.T) {
	tmp := t.TempDir()

	specFile := filepath.Join(tmp, "chart.vl.json")
	spec := `{"title":{"text":"Vendas sobem 10%"},"mark":"bar","data":{"values":[{"x":"A","y":1}]},"encoding":{"x":{"field":"x","type":"nominal"},"y":{"field":"y","type":"quantitative"}}}`
	if err := os.WriteFile(specFile, []byte(spec), 0o600); err != nil {
		t.Fatal(err)
	}

	d2File := filepath.Join(tmp, "diag.d2")
	if err := os.WriteFile(d2File, []byte("title: Fluxo simples\ndirection: right\na: A\nb: B\na -> b: chama\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	sceneFile := filepath.Join(tmp, "scene.excalidraw")
	scene := `{"type":"excalidraw","version":2,"source":"test","elements":[{"id":"r1","type":"rectangle","x":10,"y":10,"width":100,"height":50,"angle":0,"strokeColor":"#1e293b","backgroundColor":"#f8fafc","fillStyle":"solid","strokeWidth":2,"strokeStyle":"solid","roughness":0,"opacity":100,"groupIds":[],"frameId":null,"index":"a0","roundness":null,"seed":1,"version":1,"versionNonce":1,"isDeleted":false,"boundElements":null,"updated":1,"link":null,"locked":false}],"appState":{"viewBackgroundColor":"#ffffff"},"files":{}}`
	if err := os.WriteFile(sceneFile, []byte(scene), 0o600); err != nil {
		t.Fatal(err)
	}

	mdFile := filepath.Join(tmp, "table.md")
	if err := os.WriteFile(mdFile, []byte("| Item | Valor (R$) |\n|---|---:|\n| A | 10 |\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		args     []string
		wantCode int
		wantKeys []string
	}{
		{
			name:     "validate-palette pass",
			args:     []string{"validate-palette", "#00826B,#B34323", "--format", "json"},
			wantCode: 0,
			wantKeys: []string{"ok", "mode", "surface", "kind", "pairs", "colors", "checks"},
		},
		{
			name:     "validate-palette fail",
			args:     []string{"validate-palette", "#777777,#888888", "--format=json"},
			wantCode: 1,
			wantKeys: []string{"ok", "checks"},
		},
		{
			name:     "validate-palette ordinal",
			args:     []string{"validate-palette", "#5EC4AF,#2BA38C,#00826B,#006654,#004D3F", "--ordinal", "--format", "json"},
			wantCode: 0,
			wantKeys: []string{"ok", "kind", "checks"},
		},
		{
			name:     "lint-chart",
			args:     []string{"lint-chart", specFile, "--format", "json"},
			wantCode: 0,
			wantKeys: []string{"ok", "path", "failures", "warnings"},
		},
		{
			name:     "lint-d2",
			args:     []string{"lint-d2", d2File, "--format", "json"},
			wantCode: 0,
			wantKeys: []string{"ok", "files"},
		},
		{
			name:     "lint-excalidraw",
			args:     []string{"lint-excalidraw", sceneFile, "--format", "json"},
			wantCode: 0,
			wantKeys: []string{"ok", "strict", "files"},
		},
		{
			name:     "lint-table",
			args:     []string{"lint-table", mdFile, "--format", "json"},
			wantCode: 0,
			wantKeys: []string{"ok", "path", "failures", "checks"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errBuf bytes.Buffer
			code := run(tc.args, &out, &errBuf)
			if code != tc.wantCode {
				t.Fatalf("run(%v) code = %d, want %d; stdout=%s stderr=%s", tc.args, code, tc.wantCode, out.String(), errBuf.String())
			}
			var doc map[string]any
			if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
				t.Fatalf("run(%v) invalid JSON: %v\nraw:\n%s", tc.args, err, out.String())
			}
			for _, k := range tc.wantKeys {
				if _, ok := doc[k]; !ok {
					t.Errorf("run(%v) missing JSON key %q in %s", tc.args, k, out.String())
				}
			}
			if strings.Contains(out.String(), ": null") {
				t.Errorf("run(%v) emitted null instead of empty array:\n%s", tc.args, out.String())
			}
		})
	}
}
