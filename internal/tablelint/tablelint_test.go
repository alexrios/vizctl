package tablelint_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexrios/vizctl/internal/tablelint"
)

const canonicalMarkdown = `Tabela 1. Latência por serviço, produção, agosto de 2026.

| Serviço | Requisições (mil/dia) | p50 (ms) | p95 (ms) |
|---|---:|---:|---:|
| ms-documents | 1.240,5 | 385,0 | 5.300,0 |
| ms-signature | 312,0 | 610,2 | 6.010,4 |
| api (monólito) | 98,7 | 120,0 | 890,0 |
| **Total** | **1.651,2** | **n/a** | **n/a** |

Fonte: Datadog APM, corte em 31/08/2026.
`

const canonicalHTML = `<style>
  :root {
    --tbl-fg: #1F2233;
    --tbl-muted: #4A5169;
    --tbl-border: #E0E4F0;
    --tbl-head-bg: #F5F5FF;
    --tbl-bg: #FFFFFF;
  }
  @media (prefers-color-scheme: dark) {
    :root:not([data-theme="light"]) {
      --tbl-fg: #FAFAFF;
      --tbl-muted: #C1C1FB;
      --tbl-border: #2E2E80;
      --tbl-head-bg: #2E2E80;
      --tbl-bg: #1A1A3B;
    }
  }
  :root[data-theme="dark"] {
    --tbl-fg: #FAFAFF;
    --tbl-muted: #C1C1FB;
    --tbl-border: #2E2E80;
    --tbl-head-bg: #2E2E80;
    --tbl-bg: #1A1A3B;
  }
  .viz-table-wrap { overflow-x: auto; }
  table.viz {
    border-collapse: collapse;
    font-family: Outfit, "Helvetica Neue", Arial, sans-serif;
    font-size: 11pt;
    color: var(--tbl-fg);
    background: var(--tbl-bg);
    font-variant-numeric: tabular-nums;
    width: 100%;
  }
  table.viz caption {
    text-align: left;
    color: var(--tbl-muted);
    padding: 0 0 6pt 0;
    caption-side: top;
  }
  table.viz th, table.viz td {
    padding: 6pt 8pt;
    text-align: left;
    vertical-align: top;
  }
  table.viz thead th {
    background: var(--tbl-head-bg);
    font-weight: 600;
    border-bottom: 1pt solid var(--tbl-border);
  }
  table.viz th.num, table.viz td.num { text-align: right; }
  table.viz tbody tr:last-child td { border-bottom: 1pt solid var(--tbl-border); }
  table.viz tfoot td { font-weight: 600; border-bottom: 1pt solid var(--tbl-border); }
  table.viz .estado-ok { color: #197B42; }
  table.viz .estado-alerta { color: #754E13; }
  table.viz .estado-erro { color: #B6363A; }
</style>

<div class="viz-table-wrap">
<table class="viz">
  <caption>Tabela 1. Latência por serviço, produção, agosto de 2026.</caption>
  <thead>
    <tr>
      <th>Serviço</th>
      <th class="num">Requisições (mil/dia)</th>
      <th class="num">p50 (ms)</th>
      <th class="num">p95 (ms)</th>
    </tr>
  </thead>
  <tbody>
    <tr><td>ms-documents</td><td class="num">1.240,5</td><td class="num">385,0</td><td class="num">5.300,0</td></tr>
    <tr><td>ms-signature</td><td class="num">312,0</td><td class="num">610,2</td><td class="num estado-erro">6.010,4</td></tr>
    <tr><td>api (monólito)</td><td class="num">98,7</td><td class="num">120,0</td><td class="num">890,0</td></tr>
  </tbody>
  <tfoot>
    <tr><td>Total</td><td class="num">1.651,2</td><td class="num">n/a</td><td class="num">n/a</td></tr>
  </tfoot>
</table>
</div>
`

func writeFixture(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write fixture %s: %v", name, err)
	}
	return p
}

func runCLI(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := tablelint.Run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRunSuccess(t *testing.T) {
	t.Run("canonical markdown from viz-table SKILL.md", func(t *testing.T) {
		path := writeFixture(t, "tabela.md", canonicalMarkdown)
		code, out, errOut := runCLI(path)
		if code != 0 {
			t.Fatalf("Run() code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}
		if errOut != "" {
			t.Fatalf("unexpected stderr: %q", errOut)
		}
		want := strings.Join([]string{
			"OK T1",
			"OK T2",
			"OK T3",
			"OK T4",
			"OK T5",
			"OK T6",
			"OK T7",
			"OK T8",
			"OK T13",
			"OK T14",
		}, "\n") + "\n"
		if out != want {
			t.Fatalf("stdout mismatch:\ngot:\n%s\nwant:\n%s", out, want)
		}
	})

	t.Run("canonical HTML with CSS custom property --tbl-border", func(t *testing.T) {
		path := writeFixture(t, "tabela.html", canonicalHTML)
		code, out, errOut := runCLI(path)
		if code != 0 {
			t.Fatalf("Run() code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}
		if errOut != "" {
			t.Fatalf("unexpected stderr: %q", errOut)
		}
		want := strings.Join([]string{
			"OK T2",
			"OK T3",
			"OK T4",
			"OK T5",
			"OK T6",
			"OK T7",
			"OK T8",
			"OK T13",
			"OK T14",
			"OK T9",
			"OK T10",
			"OK T11",
			"OK T12",
		}, "\n") + "\n"
		if out != want {
			t.Fatalf("stdout mismatch:\ngot:\n%s\nwant:\n%s", out, want)
		}
	})

	t.Run("intermixed positional before --max-cols 9 --locale en", func(t *testing.T) {
		wideEN := `Table 1. Monthly throughput and latency by region, August 2026.

| Service | Jan (req/s) | Feb (req/s) | Mar (req/s) | Apr (req/s) | May (req/s) | Jun (req/s) | p50 (ms) | p95 (ms) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| gateway | 1,240 | 1,310 | 1,400 | 1,520 | 1,610 | 1,705 | 12.5 | 48.2 |
| signer | 310 | 325 | 340 | 390 | 412 | 450 | 25.0 | 110.4 |
| **Total** | **1,550** | **1,635** | **1,740** | **1,910** | **2,022** | **2,155** | **n/a** | **n/a** |
`
		path := writeFixture(t, "wide_en.md", wideEN)
		code, out, errOut := runCLI(path, "--max-cols", "9", "--locale", "en")
		if code != 0 {
			t.Fatalf("Run() code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}

		// Also verify equals-sign flags before and around positional argument.
		codeEq, _, errEq := runCLI("--max-cols=9", path, "--locale=en")
		if codeEq != 0 {
			t.Fatalf("Run(--flag=val) code = %d, want 0; stderr=%q", codeEq, errEq)
		}
	})

	t.Run("explicit n/d and unit in caption", func(t *testing.T) {
		md := `Tabela 1. Receita mensal por produto (R$ mil), 2026.

| Produto | Janeiro | Fevereiro |
|---|---:|---:|
| Prescrição | 1.240,5 | 1.310,0 |
| Exames | n/d | 420,5 |
| Assinatura | 85,0 | n/a |
`
		path := writeFixture(t, "nd.md", md)
		code, out, errOut := runCLI(path)
		if code != 0 {
			t.Fatalf("Run() code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}
	})

	t.Run("comparative text matrix without numeric columns", func(t *testing.T) {
		md := `Tabela 1. Comparação de motores de fila para eventos clínicos.

| Critério | SQS FIFO | Kafka |
|---|---|---|
| Ordenação por chave | sim | sim |
| Replay histórico | não | sim |
| Operação gerenciada | sim | parcial: MSK |
`
		path := writeFixture(t, "comparativa.md", md)
		code, out, errOut := runCLI(path)
		if code != 0 {
			t.Fatalf("Run() code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}
	})

	t.Run("HTML with inline text-align:right and border:none or 0px", func(t *testing.T) {
		doc := `<style>
  /* border: 2px solid red; inside comment must be ignored */
  table { font-variant-numeric: tabular-nums; border: none; border-left: 0; border-right: 0px; }
</style>
<table>
  <caption>Tabela 1. Tempo de resposta em ms</caption>
  <thead><tr><th>Serviço</th><th>p95</th></tr></thead>
  <tbody>
    <tr><td>api</td><td style="text-align: right">120,5</td></tr>
    <tr><td>auth</td><td style="text-align:right;">85,0</td></tr>
  </tbody>
</table>`
		path := writeFixture(t, "inline.html", doc)
		code, out, errOut := runCLI(path)
		if code != 0 {
			t.Fatalf("Run() code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}
	})

	t.Run("HTML Total bold variants b, th, and markdown asterisks satisfy T6", func(t *testing.T) {
		for _, cellHTML := range []string{
			"<td><b>Total</b></td>",
			"<th>Total</th>",
			"<td>**Total**</td>",
		} {
			doc := `<style>table { font-variant-numeric: tabular-nums; }</style>
<table><thead><tr><th>Serviço</th><th>p50 (ms)</th></tr></thead>
<tbody>
  <tr><td>api</td><td class="num">10,0</td></tr>
  <tr>` + cellHTML + `<td class="num">10,0</td></tr>
</tbody></table>`
			path := writeFixture(t, "bold_variant.html", doc)
			code, out, _ := runCLI(path)
			if code != 1 {
				t.Fatalf("for %s: code = %d, want 1 (missing tfoot only); out=%q", cellHTML, code, out)
			}
			if !strings.Contains(out, "OK T6\n") {
				t.Fatalf("for %s: expected OK T6, got:\n%s", cellHTML, out)
			}
		}
	})

	t.Run("help flag prints usage and exits 0", func(t *testing.T) {
		code, out, errOut := runCLI("--help")
		if code != 0 {
			t.Fatalf("Run(--help) code = %d, want 0", code)
		}
		if errOut != "" || !strings.Contains(out, "vizctl lint-table") {
			t.Fatalf("unexpected help output: stdout=%q stderr=%q", out, errOut)
		}
	})
}

func TestRunMarkdownFailures(t *testing.T) {
	tests := []struct {
		name     string
		markdown string
		args     []string
		wantRule string
		wantText string
	}{
		{
			name: "T1 left-aligned numeric column",
			markdown: `| Serviço | p50 (ms) |
|---|---|
| api | 120,0 |
| web | 85,5 |
`,
			wantRule: "FALHA T1:",
			wantText: "[Schwabish G3]",
		},
		{
			name: "T1 center-aligned numeric column rejected",
			markdown: `| Serviço | p50 (ms) |
|---|:---:|
| api | 120,0 |
| web | 85,5 |
`,
			wantRule: "FALHA T1:",
			wantText: "'p50 (ms)'",
		},
		{
			name: "T2 missing unit including accented Portuguese words ending in s",
			markdown: `| Serviço | Mês | País |
|---|---:|---:|
| api | 10 | 20 |
| web | 11 | 22 |
`,
			wantRule: "FALHA T2:",
			wantText: "['Mês', 'País'] [Schwabish G7]",
		},
		{
			name: "T3 exceeds default 7 columns",
			markdown: `| S | C1 (un) | C2 (un) | C3 (un) | C4 (un) | C5 (un) | C6 (un) | C7 (un) |
|---|---:|---:|---:|---:|---:|---:|---:|
| a | 1 | 2 | 3 | 4 | 5 | 6 | 7 |
`,
			wantRule: "FALHA T3:",
			wantText: "8 colunas, máximo 7 [Few cap. 9, heurística]",
		},
		{
			name: "T4 inconsistent decimal precision in column",
			markdown: `| Serviço | p50 (ms) |
|---|---:|
| api | 385 |
| web | 610,2 |
`,
			wantRule: "FALHA T4:",
			wantText: "['p50 (ms)'] [Schwabish G5; Few cap. 9]",
		},
		{
			name: "T4 thousands separator 0 decimals mixed with 1 decimal",
			markdown: `| Serviço | p50 (ms) |
|---|---:|
| api | 1.240 |
| web | 610,2 |
`,
			wantRule: "FALHA T4:",
			wantText: "['p50 (ms)']",
		},
		{
			name: "T5 empty cells with and without space between pipes",
			markdown: `| Serviço | p50 (ms) | p95 (ms) |
|---|---:|---:|
| api |  | 200,0 |
| web | 50,0 ||
`,
			wantRule: "FALHA T5:",
			wantText: "[(1, 2), (2, 3)]; use n/d [Datawrapper]",
		},
		{
			name: "T6 Total row is not last",
			markdown: `| Serviço | p50 (ms) |
|---|---:|
| **Total** | **205,5** |
| api | 120,0 |
`,
			wantRule: "FALHA T6:",
			wantText: "linha Total não é a última [Few cap. 9]",
		},
		{
			name: "T6 Total row without bold",
			markdown: `| Serviço | p50 (ms) |
|---|---:|
| api | 120,0 |
| Total | 120,0 |
`,
			wantRule: "FALHA T6:",
			wantText: "linha Total sem negrito [Few cap. 9]",
		},
		{
			name:     "T7 em-dash in table cell",
			markdown: "| Serviço | Faixa (ms) |\n|---|---|\n| api | 10 \u2014 20 |\n",
			wantRule: "FALHA T7:",
			wantText: "[convenção Alex]",
		},
		{
			name:     "T7 en-dash in numbered caption separated by blank line",
			markdown: "Tabela 1. Latência 2025\u20132026.\n\n| Serviço | p50 (ms) |\n|---|---:|\n| api | 10,0 |\n",
			wantRule: "FALHA T7:",
			wantText: "em-dash ou en-dash na tabela",
		},
		{
			name: "T8 dot decimal separator in default pt locale",
			markdown: `| Serviço | p50 (ms) |
|---|---:|
| api | 385.0 |
| web | 120.5 |
`,
			wantRule: "FALHA T8:",
			wantText: "separador decimal fora do locale pt: ['385.0', '120.5'] [Datawrapper]",
		},
		{
			name: "T8 comma decimal separator in en locale",
			markdown: `| Service | p50 (ms) |
|---|---:|
| api | 385,0 |
| web | 120,5 |
`,
			args:     []string{"--locale", "en"},
			wantRule: "FALHA T8:",
			wantText: "separador decimal fora do locale en: ['385,0', '120,5'] [Datawrapper]",
		},
		{
			name: "T13 numeric Total in p50/p95 columns",
			markdown: `| Serviço | Requisições (mil/dia) | p50 (ms) | p95 (ms) |
|---|---:|---:|---:|
| ms-documents | 1.240,5 | 385,0 | 5.300,0 |
| ms-signature | 312,0 | 610,2 | 6.010,4 |
| api (monólito) | 98,7 | 120,0 | 890,0 |
| **Total** | **1.651,2** | **371,7** | **4.066,8** |
`,
			wantRule: "FALHA T13:",
			wantText: "linha Total não deve agregar percentil por soma/média; use n/a ou percentil global [Few cap. 9]",
		},
		{
			name: "T13 numeric Total in Percentil and P99 case-insensitive headers",
			markdown: `| Serviço | P99 (ms) | Percentil 90 (ms) |
|---|---:|---:|
| api | 120,0 | 80,0 |
| web | 240,0 | 100,0 |
| **Total** | **180,0** | **90,0** |
`,
			wantRule: "FALHA T13:",
			wantText: "linha Total não deve agregar percentil por soma/média; use n/a ou percentil global [Few cap. 9]",
		},
		{
			name: "T13 numeric Total in English percentile header",
			markdown: `| Service | 95th Percentile (ms) |
|---|---:|
| api | 120.0 |
| web | 240.0 |
| **Total** | **180.0** |
`,
			args:     []string{"--locale", "en"},
			wantRule: "FALHA T13:",
			wantText: "linha Total não deve agregar percentil por soma/média; use n/a ou percentil global [Few cap. 9]",
		},
		{
			name: "T14 additive column sum mismatch in pt locale",
			markdown: `| Serviço | Requisições (mil/dia) |
|---|---:|
| ms-documents | 1.240,5 |
| ms-signature | 312,0 |
| api | 98,7 |
| **Total** | **1.700,0** |
`,
			wantRule: "FALHA T14:",
			wantText: "soma da linha Total diverge da coluna Requisições (mil/dia)",
		},
		{
			name: "T14 additive column sum mismatch in en locale",
			markdown: `| Service | Requests (M/qtr) | Infra Cost (USD k) |
|---|---:|---:|
| api | 100.0 | 40.0 |
| web | 200.0 | 60.0 |
| **Total** | **300.0** | **110.0** |
`,
			args:     []string{"--locale", "en"},
			wantRule: "FALHA T14:",
			wantText: "soma da linha Total diverge da coluna Infra Cost (USD k)",
		},
		{
			name: "T14 small additive drift exceeds absolute tolerance",
			markdown: `| Domínio | Incidentes P1/P2 (un) |
|---|---:|
| Prescrição | 2 |
| Assinatura | 3 |
| **Total** | **6** |
`,
			wantRule: "FALHA T14:",
			wantText: "soma da linha Total diverge da coluna Incidentes P1/P2 (un)",
		},
		{
			name: "T14 mismatch with signed values",
			markdown: `| Conta | Ajuste (R$ mil) |
|---|---:|
| Crédito | 100,0 |
| Estorno | -25,0 |
| **Total** | **125,0** |
`,
			wantRule: "FALHA T14:",
			wantText: "soma da linha Total diverge da coluna Ajuste (R$ mil)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeFixture(t, "case.md", tt.markdown)
			cliArgs := append([]string{path}, tt.args...)
			code, out, errOut := runCLI(cliArgs...)
			if code != 1 {
				t.Fatalf("Run() code = %d, want 1; stdout=%q stderr=%q", code, out, errOut)
			}
			if !strings.Contains(out, tt.wantRule) || !strings.Contains(out, tt.wantText) {
				t.Fatalf("stdout = %q, want substring %q and %q", out, tt.wantRule, tt.wantText)
			}
		})
	}
}

func TestRunHTMLFailures(t *testing.T) {
	tests := []struct {
		name       string
		html       string
		wantSubstr []string
	}{
		{
			name: "T9 CSS shorthand border property",
			html: `<style>table { font-variant-numeric: tabular-nums; } td { border: 1px solid #ccc; }</style>
<table><thead><tr><th>Serviço</th><th>p50 (ms)</th></tr></thead>
<tbody><tr><td>api</td><td class="num">10,0</td></tr></tbody></table>`,
			wantSubstr: []string{"FALHA T9: borda vertical ou atributo border; só regras horizontais [Schwabish G2; Tufte Envisioning cap. 3]"},
		},
		{
			name: "T9 CSS border-left and fractional 0.5pt border-right",
			html: `<style>table { font-variant-numeric: tabular-nums; } td { border-right: 0.5pt solid #ccc; }</style>
<table><thead><tr><th>Serviço</th><th>p50 (ms)</th></tr></thead>
<tbody><tr><td>api</td><td class="num">10,0</td></tr></tbody></table>`,
			wantSubstr: []string{"FALHA T9:"},
		},
		{
			name: "T9 HTML border attribute on table",
			html: `<style>table { font-variant-numeric: tabular-nums; }</style>
<table border="1"><thead><tr><th>Serviço</th><th>p50 (ms)</th></tr></thead>
<tbody><tr><td>api</td><td class="num">10,0</td></tr></tbody></table>`,
			wantSubstr: []string{"FALHA T9:"},
		},
		{
			name: "T10 missing tabular-nums in CSS",
			html: `<style>table { border-collapse: collapse; }</style>
<table><thead><tr><th>Serviço</th><th>p50 (ms)</th></tr></thead>
<tbody><tr><td>api</td><td class="num">10,0</td></tr></tbody></table>`,
			wantSubstr: []string{"FALHA T10: falta font-variant-numeric: tabular-nums [Butterick]"},
		},
		{
			name: "T11 numeric td missing class num token",
			html: `<style>table { font-variant-numeric: tabular-nums; }</style>
<table><thead><tr><th>Serviço</th><th>p50 (ms)</th></tr></thead>
<tbody>
  <tr><td>api</td><td class="number">10,0</td></tr>
  <tr><td>web</td><td>20,5</td></tr>
</tbody></table>`,
			wantSubstr: []string{`FALHA T11: <td> numérico sem class="num" (linha, coluna): [(1, 2), (2, 2)] [Schwabish G3]`},
		},
		{
			name: "T12 missing thead",
			html: `<style>table { font-variant-numeric: tabular-nums; }</style>
<table>
  <tr><th>Serviço</th><th>p50 (ms)</th></tr>
  <tr><td>api</td><td class="num">10,0</td></tr>
</table>`,
			wantSubstr: []string{"FALHA T12: falta ['thead'] [Schwabish G1]"},
		},
		{
			name: "T6 passes with strong tag while T12 flags missing tfoot",
			html: `<style>table { font-variant-numeric: tabular-nums; }</style>
<table><thead><tr><th>Serviço</th><th>p50 (ms)</th></tr></thead>
<tbody>
  <tr><td>api</td><td class="num">10,0</td></tr>
  <tr><td><strong>Total</strong></td><td class="num">10,0</td></tr>
</tbody></table>`,
			wantSubstr: []string{
				"OK T6",
				"FALHA T12: falta ['tfoot'] [Schwabish G1]",
			},
		},
		{
			name: "T6 and T12 both fail when Total row in tbody is unbolded",
			html: `<style>table { font-variant-numeric: tabular-nums; }</style>
<table><thead><tr><th>Serviço</th><th>p50 (ms)</th></tr></thead>
<tbody>
  <tr><td>api</td><td class="num">10,0</td></tr>
  <tr><td>Total</td><td class="num">10,0</td></tr>
</tbody></table>`,
			wantSubstr: []string{
				"FALHA T6: linha Total sem negrito [Few cap. 9]",
				"FALHA T12: falta ['tfoot'] [Schwabish G1]",
			},
		},
		{
			name: "HTML entities nbsp empty cell and mdash detected",
			html: `<style>table { font-variant-numeric: tabular-nums; }</style>
<table>
  <caption>Tabela 1 &mdash; Latência</caption>
  <thead><tr><th>Serviço</th><th>p50 (ms)</th></tr></thead>
  <tbody>
    <tr><td>api</td><td class="num">&nbsp;</td></tr>
    <tr><td>web</td><td class="num">10,0</td></tr>
  </tbody>
</table>`,
			wantSubstr: []string{
				"FALHA T5: células vazias (linha, coluna): [(1, 2)]; use n/d [Datawrapper]",
				"FALHA T7: em-dash ou en-dash na tabela; use vírgula, dois-pontos ou hífen [convenção Alex]",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := writeFixture(t, "case.html", tt.html)
			code, out, errOut := runCLI(path)
			if code != 1 {
				t.Fatalf("Run() code = %d, want 1; stdout=%q stderr=%q", code, out, errOut)
			}
			for _, sub := range tt.wantSubstr {
				if !strings.Contains(out, sub) {
					t.Fatalf("stdout = %q, missing expected %q", out, sub)
				}
			}
		})
	}
}

func TestRunT13T14AndNA(t *testing.T) {
	t.Run("T13 allows n/a and n/d in Total for percentile columns", func(t *testing.T) {
		md := `Tabela 1. Latência por serviço.

| Serviço | Requisições (mil/dia) | p50 (ms) | p90 (ms) | p95 (ms) | p99 (ms) |
|---|---:|---:|---:|---:|---:|
| ms-documents | 1.240,5 | 385,0 | 3.100,0 | 5.300,0 | 8.100,0 |
| ms-signature | 312,0 | 610,2 | 3.800,0 | 6.010,4 | 9.200,0 |
| **Total** | **1.552,5** | **n/a** | **n/d** | **n/a** | **n/d** |
`
		path := writeFixture(t, "t13_ok.md", md)
		code, out, errOut := runCLI(path)
		if code != 0 {
			t.Fatalf("Run() code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}
		if !strings.Contains(out, "OK T13\n") || !strings.Contains(out, "OK T14\n") {
			t.Fatalf("expected OK T13 and OK T14, got:\n%s", out)
		}
	})

	t.Run("T14 passes within absolute and relative rounding tolerances", func(t *testing.T) {
		mdAbs := `Tabela 1. Volume pequeno (un).

| Item | Quantidade (un) |
|---|---:|
| A | 10,0 |
| B | 20,0 |
| **Total** | **30,1** |
`
		code, out, errOut := runCLI(writeFixture(t, "t14_abs.md", mdAbs))
		if code != 0 {
			t.Fatalf("abs tolerance code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}

		mdRel := `Tabela 1. Volume grande (un).

| Item | Quantidade (un) |
|---|---:|
| A | 1.000,0 |
| B | 2.000,0 |
| **Total** | **3.010,0** |
`
		code, out, errOut = runCLI(writeFixture(t, "t14_rel.md", mdRel))
		if code != 0 {
			t.Fatalf("rel tolerance code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}
	})

	t.Run("T14 excludes non-additive headers", func(t *testing.T) {
		md := `Tabela 1. Indicadores não aditivos por serviço.

| Serviço | Erro (%) | Latência (ms) | Variação (un) | Média (un) | Taxa (un) | Budget (un) | MTTR (min) | Cobertura (un) |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| api | 0,4 | 120,0 | 10 | 5,0 | 1,2 | 60,0 | 24,0 | 82,0 |
| web | 0,2 | 80,0 | 5 | 3,0 | 0,8 | 40,0 | 18,0 | 78,0 |
| **Total** | **0,3** | **100,0** | **7** | **4,0** | **1,0** | **50,0** | **21,0** | **80,0** |
`
		path := writeFixture(t, "t14_non_additive.md", md)
		code, out, errOut := runCLI(path, "--max-cols", "9")
		if code != 0 {
			t.Fatalf("non-additive code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}
		if !strings.Contains(out, "OK T14\n") {
			t.Fatalf("expected OK T14, got:\n%s", out)
		}
	})

	t.Run("T14 skips n/a rows as zero and skips column when n/d row exists", func(t *testing.T) {
		md := `Tabela 1. Incidentes e custo por serviço.

| Serviço | Incidentes (un) | Custo (R$ mil) |
|---|---:|---:|
| api | 2 | 40,0 |
| posology | n/a | n/d |
| auth | 1 | 60,0 |
| **Total** | **3** | **120,0** |
`
		path := writeFixture(t, "t14_na_nd.md", md)
		code, out, errOut := runCLI(path)
		if code != 0 {
			t.Fatalf("na/nd code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}
		if !strings.Contains(out, "OK T14\n") {
			t.Fatalf("expected OK T14, got:\n%s", out)
		}

		// When n/a is skipped, a wrong Total in Incidentes still fails T14.
		mdBad := `Tabela 1. Incidentes por serviço.

| Serviço | Incidentes (un) |
|---|---:|
| api | 2 |
| posology | n/a |
| auth | 1 |
| **Total** | **5** |
`
		code, out, errOut = runCLI(writeFixture(t, "t14_na_bad.md", mdBad))
		if code != 1 || !strings.Contains(out, "FALHA T14:") {
			t.Fatalf("na bad Total: code=%d stdout=%q stderr=%q", code, out, errOut)
		}
	})

	t.Run("T14 accepts matching signed values", func(t *testing.T) {
		md := `Tabela 1. Ajustes financeiros (R$ mil).

| Conta | Ajuste (R$ mil) |
|---|---:|
| Crédito | 100,0 |
| Estorno | -25,0 |
| **Total** | **75,0** |
`
		code, out, errOut := runCLI(writeFixture(t, "t14_signed.md", md))
		if code != 0 {
			t.Fatalf("signed code = %d, want 0; stdout=%q stderr=%q", code, out, errOut)
		}
	})

	t.Run("HTML T13 failure on percentile Total", func(t *testing.T) {
		doc := `<style>table { font-variant-numeric: tabular-nums; }</style>
<table>
  <thead><tr><th>Serviço</th><th class="num">p95 (ms)</th></tr></thead>
  <tbody>
    <tr><td>api</td><td class="num">120,0</td></tr>
    <tr><td>web</td><td class="num">240,0</td></tr>
  </tbody>
  <tfoot>
    <tr><td>Total</td><td class="num">180,0</td></tr>
  </tfoot>
</table>`
		code, out, errOut := runCLI(writeFixture(t, "t13.html", doc))
		if code != 1 || !strings.Contains(out, "FALHA T13: linha Total não deve agregar percentil por soma/média; use n/a ou percentil global [Few cap. 9]") {
			t.Fatalf("HTML T13: code=%d stdout=%q stderr=%q", code, out, errOut)
		}
	})

	t.Run("HTML T14 failure on additive Total mismatch", func(t *testing.T) {
		doc := `<style>table { font-variant-numeric: tabular-nums; }</style>
<table>
  <thead><tr><th>Serviço</th><th class="num">Requisições (mil/dia)</th></tr></thead>
  <tbody>
    <tr><td>api</td><td class="num">100,0</td></tr>
    <tr><td>web</td><td class="num">200,0</td></tr>
  </tbody>
  <tfoot>
    <tr><td>Total</td><td class="num">350,0</td></tr>
  </tfoot>
</table>`
		code, out, errOut := runCLI(writeFixture(t, "t14.html", doc))
		if code != 1 || !strings.Contains(out, "FALHA T14: soma da linha Total diverge da coluna Requisições (mil/dia)") {
			t.Fatalf("HTML T14: code=%d stdout=%q stderr=%q", code, out, errOut)
		}
	})
}

func TestRunUsageAndFileErrors(t *testing.T) {
	validPath := writeFixture(t, "valid.md", canonicalMarkdown)
	noTableMD := writeFixture(t, "prose.md", "Apenas texto corrido sem tabela.\n")
	emptyHTML := writeFixture(t, "empty.html", "<table></table>\n")

	tests := []struct {
		name       string
		args       []string
		wantStderr string
	}{
		{
			name:       "missing arguments",
			args:       nil,
			wantStderr: "missing table file path",
		},
		{
			name:       "unknown flag",
			args:       []string{validPath, "--bogus"},
			wantStderr: "unknown flag",
		},
		{
			name:       "missing --max-cols value",
			args:       []string{validPath, "--max-cols"},
			wantStderr: "requires a value",
		},
		{
			name:       "non-positive --max-cols",
			args:       []string{validPath, "--max-cols", "0"},
			wantStderr: "invalid --max-cols",
		},
		{
			name:       "non-numeric --max-cols",
			args:       []string{validPath, "--max-cols=abc"},
			wantStderr: "invalid --max-cols",
		},
		{
			name:       "invalid --locale",
			args:       []string{validPath, "--locale", "fr"},
			wantStderr: "invalid --locale",
		},
		{
			name:       "extra positional file",
			args:       []string{validPath, noTableMD},
			wantStderr: "unexpected extra argument",
		},
		{
			name:       "non-existent file",
			args:       []string{filepath.Join(t.TempDir(), "missing.md")},
			wantStderr: "lint-table:",
		},
		{
			name:       "markdown file with no table",
			args:       []string{noTableMD},
			wantStderr: "nenhuma tabela markdown encontrada",
		},
		{
			name:       "HTML file with empty table",
			args:       []string{emptyHTML},
			wantStderr: "nenhuma <table> encontrada",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out, errOut := runCLI(tt.args...)
			if code != 2 {
				t.Fatalf("Run(%v) code = %d, want 2; stdout=%q stderr=%q", tt.args, code, out, errOut)
			}
			if !strings.Contains(errOut, tt.wantStderr) {
				t.Fatalf("stderr = %q, want substring %q", errOut, tt.wantStderr)
			}
		})
	}
}
