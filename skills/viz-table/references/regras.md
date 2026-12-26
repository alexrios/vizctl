# Table rules

Each rule cites its source in short form (full citations in `bibliografia.md`) and states whether `vizctl lint-table` checks it (`lint: Tx`) or whether it is a judgment call (`manual`). `T1` runs on Markdown only; `T2` to `T8`, `T13`, and `T14` run on both Markdown and HTML; `T9` to `T12` run on HTML only. CLI text output is PT-BR (`OK Tx` / `FALHA Tx: motivo [fonte]`). Schwabish numbering follows the ten guidelines in "Ten Guidelines for Better Tables" (2020). Few refers to "Show Me the Numbers", 2nd edition: ch. 3 "Differing roles of tables and graphs", ch. 4 "Fundamental variations of tables", ch. 9 "Table design". Thresholds marked `heuristic` are choices of this skill, not numbers from the cited authors.

See `SKILL.md` for language localization guidance.

## A. Before designing

| Id | Rule | Source | Check |
|---|---|---|---|
| A1 | Use a table when the reader needs exact values, compares individual items, or looks up a specific value. Use a chart when the message is shape, trend, or distribution. | Few ch. 3 | manual |
| A2 | Up to 3 numbers belong in prose; a table does not repay its reading cost. Heuristic. | Few ch. 3 | manual |
| A3 | More than about 30 rows with no useful sort order becomes a chart or splits into smaller tables by group. Heuristic. | Few ch. 9; Datawrapper | manual |
| A4 | Write the question the reader asks the table before picking columns. Every column helps answer that question or gets cut. | Few ch. 9; Tufte Envisioning ch. 3 | manual |
| A5 | Sort rows by the question: by value for "which is largest", alphabetically for lookup, chronologically for trends. Never by arrival order. | Schwabish G9; Few ch. 9 | manual |

## B. Columns and header

| Id | Rule | Source | Check |
|---|---|---|---|
| B1 | Up to 7 columns. Beyond that, split the table or move columns into a second table. Heuristic. | Few ch. 9 | lint: T3 |
| B2 | Put unit and scale in the header (e.g., `(ms)`, `(R$ mil)`, `(%)`), never repeated in each cell. Counts carry `(un)` or `(n)` (or `(count)`). `T2` also falls back to a unit found in the caption (`<caption>` in HTML, or the line immediately above / numbered `Tabela`/`Table` line separated by one blank line in Markdown). | Schwabish G7 | lint: T2 |
| B3 | Align each header with its column content: right over numbers, left over text. | Schwabish G3, G4; Bringhurst 3.2 | lint: T1 (md), T11 (HTML, `td` only; `th` manual) |
| B4 | Visually separate the header from the body: `#F1F5F9` fill and bottom rule, or bold, never both plus all caps. `T12` checks only `<thead>` (and `<tfoot>` when a Total row is present) tag presence in HTML, not visual styling. | Schwabish G1 | lint: T12 (HTML tag presence only); manual (styling) |
| B5 | The first column is the row identifier, in text, left-aligned. | Few ch. 9 | manual |

## C. Numbers

| Id | Rule | Source | Check |
|---|---|---|---|
| C1 | Right-align numbers, with `---:` in Markdown and `class="num"` in HTML. | Schwabish G3; Bringhurst 3.2 | lint: T1 (md), T11 (HTML, `td` only) |
| C2 | Use tabular figures (`font-variant-numeric: tabular-nums`) so columns stack cleanly. In Markdown the destination handles it; in HTML it is required. | Butterick, "alternate figures"; Bringhurst 3.2 | lint: T10 |
| C3 | Keep the same precision down the entire column. Pick the lowest precision that answers the question. | Schwabish G5; Few ch. 9 | lint: T4 |
| C4 | Localization: `--locale pt` (default) enforces PT-BR decimal comma and thousands dot (e.g., `1.240,5`) and currency like `R$`. Pass `--locale en` only when the entire document is in English. | Datawrapper; project convention | lint: T8 |
| C5 | Empty cells are forbidden. Distinguish `n/d` (data not collected) from `n/a` (not applicable, e.g., 0 incidents) and explain the distinction in the footnote when it matters. | Datawrapper | lint: T5 |
| C6 | Use a plain hyphen-minus for negatives; attach the percent sign directly to the number (`12,5%` / `12.5%`). | Butterick | manual |

## D. Rows, rules, and spacing

| Id | Rule | Source | Check |
|---|---|---|---|
| D1 | No vertical rules. No gridlines. Horizontal rules only under the header, above the total, and at the bottom. | Schwabish G2; Tufte Envisioning ch. 3 | lint: T9 (HTML); manual (md) |
| D2 | Group rows with whitespace or a blank line, not rules or zebra striping. | Schwabish G6, G9; Tufte Envisioning ch. 3 | manual |
| D3 | A Total row, when present, goes last and in bold. | Few ch. 9 | lint: T6 |
| D3a | Never aggregate percentile columns (`p50`, `p90`, `p95`, `p99`, `percentil`, `percentile`, matched case-insensitively with `(?i)\b(p50\|p90\|p95\|p99\|percentil\|percentile)\b`) by sum or weighted average in the Total row; use `n/a` or the measured global percentile. | Few ch. 9 | lint: T13 |
| D3b | Sums of additive columns in the Total row must match the sum of the preceding rows (within rounding tolerance). Cell unit suffixes are case-sensitive: `k`/`K`/`KB` (`1e3`), `M`/`MB` (`1e6`), `bn`/`G`/`GB` (`1e9`), `T`/`TB` (`1e12`), `KiB`/`MiB`/`GiB`/`TiB` (powers of `1024`), and bare `B` (accepted by the numeric matcher but unscaled during summation). | Few ch. 9 | lint: T14 |
| D4 | No em-dashes or en-dashes in cells. For ranges use `"a"` (PT-BR, e.g., `10 a 20`) or `"to"` (EN); for not-collected data use `n/d`; for not-applicable use `n/a`. Project convention. Butterick recommends en-dashes for ranges; this skill intentionally diverges. In HTML, `T7` scans the entire unescaped file (including prose, comments, and `<style>`/`<script>`); in Markdown, it scans only the table block and its extracted caption. | project convention | lint: T7 |
| D5 | Font size `11pt` per active profile (`vizctl tokens --scope table`, `size_table_pt`); padding `6pt` vertical, `8pt` horizontal in the HTML snippet (`references/html-css.md`). | token profile / snippet | manual |

## E. Highlighting and layering

| Id | Rule | Source | Check |
|---|---|---|---|
| E1 | Highlight only with the active profile's status colors and only when the value carries status semantics. Never use color only to draw attention. In HTML, include non-chromatic redundancy (bold + threshold note, e.g., `> 20%`). | Schwabish G8; token profile | manual |
| E2 | At most one highlight per table. Two highlights compete; three are noise. | Schwabish G8; Tufte Envisioning ch. 3 | manual |
| E3 | Layering: data in the foreground, structure (rules, header background) in the background, nearly invisible. If structure reads before data, remove it. | Tufte Envisioning ch. 3 | manual |
| E4 | No emojis, decorative icons, or arrows in cells. Sparklines, mini bars, or graduated backgrounds (heatmaps) are welcome when the reader's question is trend or ranking inside the table; in Markdown use a numeric delta column, in HTML use inline `<svg>` in the cell. | Schwabish G10; Few ch. 9; Datawrapper | manual |

## F. Surrounding text

| Id | Rule | Source | Check |
|---|---|---|---|
| F1 | Numbered caption above the table ("Table 1. ...") stating what, where, and when. | Few ch. 9; Wilke ch. 22 | manual |
| F2 | Data source and cutoff date in a note immediately below the table. | Datawrapper; Wilke ch. 22 | manual |
| F3 | Surrounding prose states the finding; the table proves it. Never write "see the table below" without saying what to look for. | Few ch. 16 | manual |
