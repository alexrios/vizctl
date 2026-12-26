# HTML table for artifacts

Use HTML only when the destination is an artifact (published page). Vault, GitLab, and Google Docs receive Markdown; an external document exporter (outside `vizctl`) converts Markdown to Google Docs and applies the active token profile in a post-pass. The snippet below passes `vizctl lint-table` (`T2` to `T14`; `T1` applies only to Markdown) and matches the visual style applied to Docs tables: `#F1F5F9` header background, `1pt` `#E5E7EB` border, system sans `11pt` (embedded default tokens, inspectable via `vizctl tokens --scope table`), and `6pt` by `8pt` padding.

Write all table headers, captions, and notes in the language of the user's request. The snippet below keeps Portuguese sample text and numbers to demonstrate `--locale pt` formatting (decimal comma, thousands dot, `n/a`).

## Intentional difference from Google Docs

The exporter draws a full grid (all four borders on every cell) because the Docs API only exposes per-cell borders, and a uniform grid is what Docs renders without artifacts. In HTML we have full control, so we follow the canon: horizontal rules only, and only three of them, under the header, above the total, and at the bottom [Schwabish G2; Tufte Envisioning ch. 3]. Colors, font, size, and padding are identical.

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
  .viz-note { font-size: 9.5pt; color: var(--tbl-muted); margin: 4pt 0 0 0; }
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
    <tr><td>svc-billing</td><td class="num">312,0</td><td class="num">610,2</td><td class="num estado-erro"><strong>6.010,4</strong>*</td></tr>
    <tr><td>api (monólito)</td><td class="num">98,7</td><td class="num">120,0</td><td class="num">890,0</td></tr>
  </tbody>
  <tfoot>
    <tr><td>Total</td><td class="num">1.651,2</td><td class="num">n/a</td><td class="num">n/a</td></tr>
  </tfoot>
</table>
<p class="viz-note">* svc-billing acima do SLO (&gt; 5.000 ms).</p>
</div>
```

## Rules built into the snippet

| Rule | Where in CSS or HTML |
|---|---|
| `T9` no vertical rules | `border-bottom` only; no `border`, `border-left`, or `border-right` |
| `T10` tabular figures | `font-variant-numeric: tabular-nums` on `table.viz` |
| `T11` right-aligned numbers | `class="num"` on every numeric `td` and `th` (`td` checked automatically; `th` manual) |
| `T12` structure | always `<thead>`; `<tfoot>` whenever there is a Total row (tag presence only) |
| `T2` unit in header | `(mil/dia)`, `(ms)` (caption fallback accepted by `tablelint`) |
| `T5` explicit empty | write `n/d` or `n/a`, never an empty `td` cell |
| `T13` non-aggregable percentile | `n/a` in `p50 (ms)` and `p95 (ms)` on the Total row |
| `T14` additive sum | `1.240,5 + 312,0 + 98,7 = 1.651,2` in `Requisições (mil/dia)` |
| Highlighting | only `.estado-ok`, `.estado-alerta`, `.estado-erro` (Portuguese `"estado"` = status; profile status colors) with non-chromatic redundancy (`<strong>` + footnote threshold note, keeping the `<td>` value cleanly numeric so `tablelint` parses the column), never a colored background across a series |

## Dark theme

Dark values follow `table_dark` in the active profile (`vizctl tokens --scope table`). The three-block pattern (`:root`, `@media` guarded by `:not([data-theme="light"])`, `:root[data-theme="dark"]`) matches the artifact contract, allowing the reader to override the theme.

## Fonts

The snippet uses the same system sans stack as `vizctl tokens` (`-apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif`), requiring no external font. If a custom profile selects a webfont for an HTML artifact, the CDN `<link>` requires network access (unlike `vizctl` offline rendering); verify `tabular-nums` alignment in the final render.
