package speclint

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTempSpec(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "spec.vl.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write temp spec: %v", err)
	}
	return path
}

func TestCanonicalSpecFromSkillMD(t *testing.T) {
	t.Parallel()

	spec := `{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": {"text": "MAU cresceu 13% entre março e agosto",
            "subtitle": "Médicos ativos por mês. Fonte: Databricks product.mau, 08/09/2026"},
  "data": {"url": "mau.csv", "format": {"parse": {"mes": "date:'%Y-%m-%d'"}}},
  "mark": "bar",
  "encoding": {
    "x": {"field": "mes", "type": "ordinal", "timeUnit": "yearmonth",
          "axis": {"title": null, "format": "%b/%y"}},
    "y": {"field": "mau", "type": "quantitative",
          "axis": {"title": "Médicos ativos (un)", "format": ",.0f"}}
  }
}`
	path := writeTempSpec(t, spec)
	var stdout, stderr bytes.Buffer
	code := Run([]string{path}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("Run() = %d, want 0; stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	want := "  [AVISO] L9 data.url relativo: confira o diretório de trabalho ao renderizar\nOK\n"
	if stdout.String() != want {
		t.Fatalf("stdout = %q, want %q", stdout.String(), want)
	}
}

func TestRulesL1ThroughL9(t *testing.T) {
	t.Parallel()

	t.Run("L1 missing or single-word or field-name title", func(t *testing.T) {
		t.Parallel()
		spec := `{
  "title": "receita",
  "data": {"values": [{"receita": 10}]},
  "mark": "bar",
  "encoding": {"y": {"field": "receita", "type": "quantitative", "axis": {"title": "Receita (R$)"}}}
}`
		var stdout, stderr bytes.Buffer
		code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
		if code != 1 || !strings.Contains(stdout.String(), "[FALHA] L1") {
			t.Fatalf("expected L1 failure, code=%d out=%s", code, stdout.String())
		}
	})

	t.Run("L2 dual independent y axes across layers", func(t *testing.T) {
		t.Parallel()
		spec := `{
  "title": "Receita cresceu mais que volume",
  "data": {"values": [{"m": "jan", "receita": 10, "vol": 5}]},
  "resolve": {"scale": {"y": "independent"}},
  "layer": [
    {"mark": "line", "encoding": {"x": {"field": "m"}, "y": {"field": "receita", "type": "quantitative", "axis": {"format": ",.0f"}}}},
    {"mark": "line", "encoding": {"x": {"field": "m"}, "y": {"field": "vol", "type": "quantitative", "axis": {"format": ",.0f"}}}}
  ]
}`
		var stdout, stderr bytes.Buffer
		code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
		if code != 1 || !strings.Contains(stdout.String(), "[FALHA] L2") {
			t.Fatalf("expected L2 failure, code=%d out=%s", code, stdout.String())
		}
	})

	t.Run("L3 bar or area with scale.zero false", func(t *testing.T) {
		t.Parallel()
		spec := `{
  "title": "Latência caiu em agosto",
  "data": {"values": [{"m": "jan", "p99": 120}]},
  "mark": {"type": "area"},
  "encoding": {
    "x": {"field": "m", "type": "nominal"},
    "y": {"field": "p99", "type": "quantitative", "scale": {"zero": false}, "axis": {"title": "p99 ms"}}
  }
}`
		var stdout, stderr bytes.Buffer
		code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
		if code != 1 || !strings.Contains(stdout.String(), "[FALHA] L3 area com scale.zero desligado em y") {
			t.Fatalf("expected L3 failure, code=%d out=%s", code, stdout.String())
		}
	})

	t.Run("L4 forbidden scheme, >6 nominal values, L7 legend null, and inline range warning", func(t *testing.T) {
		t.Parallel()
		spec := `{
  "title": "Sete squads disputaram atenção",
  "data": {"values": [
    {"s": "A", "v": 1}, {"s": "B", "v": 2}, {"s": "C", "v": 3}, {"s": "D", "v": 4},
    {"s": "E", "v": 5}, {"s": "F", "v": 6}, {"s": "G", "v": 7}
  ]},
  "mark": "bar",
  "encoding": {
    "x": {"field": "s", "type": "nominal"},
    "y": {"field": "v", "type": "quantitative", "axis": {"title": "Itens (un)"}},
    "color": {
      "field": "s",
      "type": "nominal",
      "legend": null,
      "scale": {"scheme": "tableau10", "range": ["#6161FF", "#EA580C"]}
    }
  }
}`
		var stdout, stderr bytes.Buffer
		code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("expected exit 1, got %d", code)
		}
		got := stdout.String()
		for _, want := range []string{
			"[AVISO] L7 legenda desligada",
			"[AVISO] L4 cor com range inline",
			"[FALHA] L4 scheme 'tableau10' fora do tema",
			"[FALHA] L4 cor nominal com 7 valores",
			"FALHA: 2 regra(s) violada(s)",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in:\n%s", want, got)
			}
		}
	})

	t.Run("L5 quantitative axis missing unit including accented words like Mês", func(t *testing.T) {
		t.Parallel()
		spec := `{
  "title": "Volume subiu no trimestre",
  "data": {"values": [{"x": 1, "y": 2}]},
  "mark": "line",
  "encoding": {
    "x": {"field": "x", "type": "quantitative", "title": "Mês"},
    "y": {"field": "y", "type": "quantitative", "axis": {"title": "País"}}
  }
}`
		var stdout, stderr bytes.Buffer
		code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("expected warnings only (exit 0), got %d; out=%s", code, stdout.String())
		}
		if !strings.Contains(stdout.String(), "L5 eixo x quantitativo sem unidade no título ('Mês')") {
			t.Errorf("expected L5 on Mês, got:\n%s", stdout.String())
		}
		if !strings.Contains(stdout.String(), "L5 eixo y quantitativo sem unidade no título ('País')") {
			t.Errorf("expected L5 on País, got:\n%s", stdout.String())
		}
	})

	t.Run("L6 pie/arc >3 slices and L8 quantitative color scheme inside nested concat/spec", func(t *testing.T) {
		t.Parallel()
		spec := `{
  "title": "Distribuição concentrada em dois canais",
  "data": {"values": [
    {"c": "A", "v": 10}, {"c": "B", "v": 20}, {"c": "C", "v": 30}, {"c": "D", "v": 40}
  ]},
  "vconcat": [
    {
      "mark": "arc",
      "encoding": {
        "theta": {"field": "v", "type": "quantitative"},
        "color": {"field": "c", "type": "nominal"}
      }
    },
    {
      "spec": {
        "mark": "rect",
        "encoding": {
          "color": {"field": "v", "type": "quantitative", "scale": {"scheme": "blues"}}
        }
      }
    }
  ]
}`
		var stdout, stderr bytes.Buffer
		code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
		if code != 1 {
			t.Fatalf("expected exit 1, got %d; out=%s", code, stdout.String())
		}
		got := stdout.String()
		if !strings.Contains(got, "[FALHA] L6 arc (pizza) com 4 categorias") {
			t.Errorf("missing L6 in:\n%s", got)
		}
		if !strings.Contains(got, "[FALHA] L8 cor quantitativa com scheme explícito") {
			t.Errorf("missing L8 in:\n%s", got)
		}
	})

	t.Run("errors and usage return exit 2", func(t *testing.T) {
		t.Parallel()
		var out, errBuf bytes.Buffer
		if code := Run(nil, &out, &errBuf); code != 2 {
			t.Errorf("Run(nil) = %d, want 2", code)
		}
		if code := Run([]string{"/nonexistent/spec.vl.json"}, &out, &errBuf); code != 2 {
			t.Errorf("Run(nonexistent) = %d, want 2", code)
		}
		badJSON := writeTempSpec(t, "{broken")
		if code := Run([]string{badJSON}, &out, &errBuf); code != 2 {
			t.Errorf("Run(badJSON) = %d, want 2", code)
		}
	})
}

func TestRulesL10ThroughL12Warnings(t *testing.T) {
	t.Parallel()

	t.Run("L10 subtitle currency unit missing from axes and text layers", func(t *testing.T) {
		t.Parallel()
		spec := `{
  "title": {
    "text": "Parcerias B2B concentram 58% da receita total",
    "subtitle": "Distribuição de receita por canal (% e R$ mi). Fonte: ERP"
  },
  "data": {"values": [{"canal": "B2B", "participacao": 0.58}, {"canal": "Direta", "participacao": 0.42}]},
  "layer": [
    {"mark": "arc", "encoding": {"color": {"field": "canal", "type": "nominal"}}},
    {"mark": "text", "encoding": {"text": {"field": "participacao", "type": "quantitative", "format": ".0%"}}}
  ],
  "encoding": {"theta": {"field": "participacao", "type": "quantitative"}}
}`
		var stdout, stderr bytes.Buffer
		code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("expected exit 0 (warnings only), got %d; out=%s", code, stdout.String())
		}
		got := stdout.String()
		if !strings.Contains(got, "[AVISO] L10") || !strings.Contains(got, "R$ mi") {
			t.Errorf("expected L10 warning for R$ mi, got:\n%s", got)
		}
		if !strings.Contains(got, "[AVISO] L12") {
			t.Errorf("expected L12 warning for arc without category label, got:\n%s", got)
		}
	})

	t.Run("L10 satisfied when unit appears in axis title or currency format", func(t *testing.T) {
		t.Parallel()
		spec := `{
  "title": {
    "text": "Receita cresceu no trimestre",
    "subtitle": "Receita mensal (R$ mi)"
  },
  "data": {"values": [{"m": "jan", "r": 12.5}]},
  "mark": "bar",
  "encoding": {
    "x": {"field": "m", "type": "nominal"},
    "y": {"field": "r", "type": "quantitative", "axis": {"title": "Receita (R$ mi)"}}
  }
}`
		var stdout, stderr bytes.Buffer
		code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d; out=%s", code, stdout.String())
		}
		if strings.Contains(stdout.String(), "L10") {
			t.Errorf("did not expect L10 warning, got:\n%s", stdout.String())
		}
	})

	t.Run("L11 scatter trend title warns without regression or text layer", func(t *testing.T) {
		t.Parallel()
		spec := `{
  "title": "Endpoints com maior volume tendem a registrar latência mais alta",
  "data": {"values": [{"req": 100, "lat": 20}, {"req": 500, "lat": 80}]},
  "mark": "point",
  "encoding": {
    "x": {"field": "req", "type": "quantitative", "axis": {"title": "Volume (req/min)"}},
    "y": {"field": "lat", "type": "quantitative", "axis": {"title": "Latência (ms)"}}
  }
}`
		var stdout, stderr bytes.Buffer
		code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d; out=%s", code, stdout.String())
		}
		if !strings.Contains(stdout.String(), "[AVISO] L11") {
			t.Errorf("expected L11 warning, got:\n%s", stdout.String())
		}
	})

	t.Run("L11 quiet with regression transform or text layer", func(t *testing.T) {
		t.Parallel()
		spec := `{
  "title": "Volume se correlaciona com latência sob carga",
  "data": {"values": [{"req": 100, "lat": 20}, {"req": 500, "lat": 80}]},
  "layer": [
    {
      "mark": "point",
      "encoding": {
        "x": {"field": "req", "type": "quantitative", "axis": {"title": "Volume (req/min)"}},
        "y": {"field": "lat", "type": "quantitative", "axis": {"title": "Latência (ms)"}}
      }
    },
    {
      "transform": [{"regression": "lat", "on": "req"}],
      "mark": "line",
      "encoding": {
        "x": {"field": "req", "type": "quantitative", "axis": {"title": "Volume (req/min)"}},
        "y": {"field": "lat", "type": "quantitative", "axis": {"title": "Latência (ms)"}}
      }
    }
  ]
}`
		var stdout, stderr bytes.Buffer
		code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d; out=%s", code, stdout.String())
		}
		if strings.Contains(stdout.String(), "L11") {
			t.Errorf("did not expect L11 warning, got:\n%s", stdout.String())
		}
	})

	t.Run("L12 multi-series line via color.sort warns without text layer", func(t *testing.T) {
		t.Parallel()
		spec := `{
  "title": "Adoção subiu em todas as plataformas",
  "data": {"url": "chart-03.csv"},
  "mark": "line",
  "encoding": {
    "x": {"field": "mes", "type": "temporal"},
    "y": {"field": "adocao", "type": "quantitative", "axis": {"format": ".0%"}},
    "color": {"field": "plataforma", "type": "nominal", "sort": ["Web", "iOS", "Android"]}
  }
}`
		var stdout, stderr bytes.Buffer
		code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
		if code != 0 {
			t.Fatalf("expected exit 0, got %d; out=%s", code, stdout.String())
		}
		if !strings.Contains(stdout.String(), "[AVISO] L12") {
			t.Errorf("expected L12 warning, got:\n%s", stdout.String())
		}
	})

	t.Run("L12 quiet when line has text layer or arc labels category", func(t *testing.T) {
		t.Parallel()
		lineSpec := `{
  "title": "Adoção subiu em todas as plataformas",
  "data": {"values": [{"m": "jan", "v": 0.5, "p": "Web"}, {"m": "jan", "v": 0.3, "p": "iOS"}]},
  "layer": [
    {"mark": "line"},
    {"mark": "text", "encoding": {"text": {"field": "p", "type": "nominal"}}}
  ],
  "encoding": {
    "x": {"field": "m", "type": "nominal"},
    "y": {"field": "v", "type": "quantitative", "axis": {"format": ".0%"}},
    "color": {"field": "p", "type": "nominal"}
  }
}`
		arcSpec := `{
  "title": "Parcerias concentram receita do trimestre",
  "data": {"values": [{"c": "B2B", "p": 0.6}, {"c": "Direta", "p": 0.4}]},
  "layer": [
    {"mark": "arc", "encoding": {"color": {"field": "c", "type": "nominal"}}},
    {"mark": "text", "encoding": {"text": {"field": "c", "type": "nominal"}}}
  ],
  "encoding": {"theta": {"field": "p", "type": "quantitative"}}
}`
		for name, spec := range map[string]string{"line": lineSpec, "arc": arcSpec} {
			var stdout, stderr bytes.Buffer
			code := Run([]string{writeTempSpec(t, spec)}, &stdout, &stderr)
			if code != 0 {
				t.Fatalf("%s: expected exit 0, got %d; out=%s", name, code, stdout.String())
			}
			if strings.Contains(stdout.String(), "L12") {
				t.Errorf("%s: did not expect L12 warning, got:\n%s", name, stdout.String())
			}
		}
	})
}
