# Tabela HTML para artifacts

Use HTML só quando o destino for um artifact (página publicada). Vault, GitLab e Google Docs
recebem markdown; o exportador aplica o perfil ativo no post-pass. O snippet abaixo passa em
`vizctl lint-table` (T2 a T14; T1 se aplica só a Markdown) e reproduz o mesmo visual que o exportador aplica às tabelas no Docs:
header com fundo `#F1F5F9`, borda `#E5E7EB` de 1pt, fonte sans do sistema 11pt (`default_tokens.json`), padding 6pt por 8pt.

## Diferença consciente em relação ao Google Docs

O exportador desenha a grade completa (as quatro bordas de cada célula) porque a API do Docs
só oferece borda por célula e a grade uniforme é o que o Docs renderiza sem artefatos.
No HTML temos controle total, então seguimos o cânone: só regras horizontais, e apenas
três delas, abaixo do header, acima do total e no fim [Schwabish G2; Tufte Envisioning cap. 3].
Cores, fonte, tamanho e padding são idênticos.

## Snippet

```html
<style>
  :root {
    --tbl-fg: #1F2937;
    --tbl-muted: #4B5563;
    --tbl-border: #E5E7EB;
    --tbl-head-bg: #F1F5F9;
    --tbl-bg: #FFFFFF;
  }
  @media (prefers-color-scheme: dark) {
    :root:not([data-theme="light"]) {
      --tbl-fg: #F8FAFC;
      --tbl-muted: #CBD5E1;
      --tbl-border: #334155;
      --tbl-head-bg: #1E293B;
      --tbl-bg: #0F172A;
    }
  }
  :root[data-theme="dark"] {
    --tbl-fg: #F8FAFC;
    --tbl-muted: #CBD5E1;
    --tbl-border: #334155;
    --tbl-head-bg: #1E293B;
    --tbl-bg: #0F172A;
  }
  .viz-table-wrap { overflow-x: auto; }
  table.viz {
    border-collapse: collapse;
    font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif;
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
  table.viz .estado-ok { color: #166534; }
  table.viz .estado-alerta { color: #854D0E; }
  table.viz .estado-erro { color: #991B1B; }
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
    <tr><td>svc-orders</td><td class="num">1.240,5</td><td class="num">385,0</td><td class="num">5.300,0</td></tr>
    <tr><td>svc-billing</td><td class="num">312,0</td><td class="num">610,2</td><td class="num estado-erro"><strong>6.010,4</strong> (SLO &gt; 5.000 ms)</td></tr>
    <tr><td>api (monólito)</td><td class="num">98,7</td><td class="num">120,0</td><td class="num">890,0</td></tr>
  </tbody>
  <tfoot>
    <tr><td>Total</td><td class="num">1.651,2</td><td class="num">n/a</td><td class="num">n/a</td></tr>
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
| T13 percentil não agregável | `n/a` em `p50 (ms)` e `p95 (ms)` na linha Total |
| T14 soma aditiva | `1.240,5 + 312,0 + 98,7 = 1.651,2` em `Requisições (mil/dia)` |
| Destaque | só `.estado-ok`, `.estado-alerta`, `.estado-erro` (cores de estado do perfil) com redundância não cromática (`<strong>` + limiar explícito), nunca fundo colorido em série |

## Tema escuro

Os valores dark seguem `table_dark` do perfil ativo (`vizctl tokens --scope table`).
O padrão de três blocos (`:root`, `@media` guardado por `:not([data-theme="light"])`,
`:root[data-theme="dark"]`) segue o contrato dos artifacts, onde o leitor pode forçar o tema.

## Fontes

O snippet usa a mesma pilha sans de sistema de `internal/tokens/default_tokens.json`
(`-apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif`), sem exigir
fonte externa. Caso um perfil customizado opte por uma webfont em artifact HTML, o `<link>`
de CDN exige rede (diferente da renderização offline do `vizctl`); confira o alinhamento de
`tabular-nums` no render final.
