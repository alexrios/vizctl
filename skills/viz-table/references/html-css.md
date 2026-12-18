# Tabela HTML para artifacts

Use HTML só quando o destino for um artifact (página publicada). Vault, GitLab e Google Docs
recebem markdown; doc exporter aplica o DSM no post-pass. O snippet abaixo passa em
`vizctl lint-table` (T2 a T12) e reproduz o mesmo visual que doc exporter dá às tabelas no Docs:
header com fundo `#F5F5FF`, borda `#E0E4F0` de 1pt, Outfit 11pt, padding 6pt por 8pt.

## Diferença consciente em relação ao Google Docs

doc exporter desenha a grade completa (as quatro bordas de cada célula) porque a API do Docs
só oferece borda por célula e a grade uniforme é o que o Docs renderiza sem artefatos.
No HTML temos controle total, então seguimos o cânone: só regras horizontais, e apenas
três delas, abaixo do header, acima do total e no fim [Schwabish G2; Tufte Envisioning cap. 3].
Cores, fonte, tamanho e padding são idênticos.

## Snippet

```html
<style>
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
    <tr><td>Total</td><td class="num">1.651,2</td><td class="num">371,7</td><td class="num">4.066,8</td></tr>
  </tfoot>
</table>
</div>
```

## Regras embutidas no snippet

| Regra | Onde no CSS ou HTML |
|---|---|
| T9 sem regras verticais | só `border-bottom`; nenhum `border`, `border-left` ou `border-right` |
| T10 algarismos tabulares | `font-variant-numeric: tabular-nums` em `table.viz` |
| T11 número à direita | `class="num"` em cada `td` e `th` numérico |
| T12 estrutura | `<thead>` sempre; `<tfoot>` quando há linha Total |
| T2 unidade no header | `(mil/dia)`, `(ms)` |
| T5 vazio explícito | escreva `n/d`, nunca uma célula `td` sem conteúdo |
| Destaque | só `.estado-ok`, `.estado-alerta`, `.estado-erro` (cores `_FG` do DSM), nunca fundo colorido em série |

## Tema escuro

Os valores dark seguem `table_dark` do perfil ativo (`vizctl tokens --scope table`),
300 texto secundário). O JSON canônico do DSM não publica tokens dark; quando publicar,
troque aqui e em `~/dev/vizctl/internal/tokens/tokens.go` (`vizctl tokens --scope table`). O padrão de três blocos (`:root`, `@media` guardado
por `:not([data-theme="light"])`, `:root[data-theme="dark"]`) segue o contrato dos artifacts,
onde o leitor pode forçar o tema.

## Fontes

Outfit não é fonte de sistema. Em artifact, carregue via
`<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Outfit:wght@400;600&display=swap">`
e mantenha o fallback do snippet. Sem a fonte, `tabular-nums` continua funcionando na
maioria das fontes de sistema, mas a largura dos algarismos muda; confira o alinhamento
no render.
