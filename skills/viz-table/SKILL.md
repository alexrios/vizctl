---
name: viz-table
description: Build data tables (markdown for vault, GitLab and Google Docs; HTML for artifacts) that follow the table canon (Schwabish, Few, Bringhurst, Butterick, Tufte, Datawrapper) and the active token profile, then lint them. Use when the user asks for a table, comparison matrix or "tabela", says "monta uma tabela com isso", "tabela comparativa", "coloca isso numa tabela", or when data has more than about 7 categories with exact values that a chart would blur. Do not use for charts (viz-chart) or architecture diagrams (viz-arch).
---

# viz-table

Produce tables that answer a specific reader question, with right-aligned numbers, units in headers, no gridlines, and no empty cells, and verify them with `vizctl lint-table` before delivery.

Write all table headers, captions, and notes in the language of the user's request.

## Table vs. chart

Use a table when the reader needs exact values, compares items one-to-one, or looks up a specific value [Few ch. 3]. Use a chart (skill `viz-chart`) when the message is trend, shape, or distribution. Two quick cutoffs:

- Up to 3 numbers: write them in prose, without a table (heuristic) [Few ch. 3].
- More than about 30 rows with no useful sort order: convert to a chart or split into smaller tables by group (heuristic) [Few ch. 9; Datawrapper].

## Format by destination

Markdown is the default. Use HTML only when the destination is an artifact.

| Destination | Format | How |
|---|---|---|
| Google Docs / Slides | Markdown | external exporter (outside `vizctl`) applies the active token profile in a post-pass |
| Obsidian / GitLab | Markdown | render `---:` natively |
| HTML Artifact | `<table class="viz">` with CSS from `references/html-css.md` | `class="num"` on every numeric `<td>`; dark mode via `prefers-color-scheme` |

Ask for the destination when it is not obvious from context (open file, explicit request, or calling skill).

## Procedure

1. Write the reader's question in one sentence (for example, "which service has the worst p95?") and sort rows to answer it: by value for ranking, alphabetical for lookup, chronological for trends [Schwabish G9; Few ch. 9]. Drop any column that does not help answer it.
2. Define the columns: up to 7, first column is the text identifier, and each numeric column puts its unit and scale in the header, such as `(ms)`, `(R$ mil)` / `($K)`, `(%)`, or `(count)` / `(un)` [Schwabish G7; Few ch. 9]. Fix one precision per column and use the lowest precision that answers the question [Schwabish G5].
3. Pick the format from the destination table above. In Markdown, align numbers with `---:` and text with `---`. In HTML, copy the snippet from `references/html-css.md` and replace only the content.
4. Write the table with a numbered caption above ("Table 1. What, where, when.") and a source note below. Distinguish `n/d` (data not collected) from `n/a` (not applicable, e.g., 0 incidents) [Datawrapper], while honoring the ban on em-dashes and en-dashes (`T7`). If there is a Total row, put it last and bold it [Few ch. 9]: **never** aggregate percentile columns (`p50`, `p95`, `p99`) by sum or weighted average (use `n/a` or the measured global percentile, `T13`), and verify additive sums (`T14`).
5. Run the linter until exit 0:

   ```bash
   vizctl lint-table table.md
   vizctl lint-table table.html
   vizctl lint-table table.md --max-cols 9 --locale en --format json
   ```

   The linter switches to HTML mode whenever the lowercased file content contains the substring `<table` (even inside prose or code), returning exit `2` if no valid table rows are found; otherwise it runs Markdown mode and skips CommonMark §4.5 fenced code blocks (up to 3 leading spaces, no leading tabs). It prints PT-BR output `OK Tx` or `FALHA Tx: motivo [fonte]` (or JSON with `--format json`), and exits `1` on any failure. Fix the table, never the linter. Relax `--max-cols` only when the reader explicitly asked for a wide table and understands the tradeoff.

### Localization note (PT-BR)

For Portuguese tables, run `--locale pt` (the linter default): use a decimal comma and thousands dot (e.g., `1.240,5`), currency units like `(R$ mil)`, range word `"a"` instead of en-dash/em-dash (`10 a 20`), and distinguish `n/d` (not collected) from `n/a` (not applicable). Use `--locale en` only when the entire document is in English.

## Pre-delivery checklist

Rules the linter cannot check (the rest are listed in `references/regras.md` with `lint: Tx`):

- The table answers the question written in step 1 and rows follow the order that question implies [Schwabish G9].
- Numbers right-aligned, text left-aligned, headers aligned to match column content [Schwabish G3, G4; Bringhurst 3.2].
- Tabular figures in HTML (`tabular-nums`) [Butterick]; in Markdown, the destination renderer handles it.
- No vertical rules, no grid, no zebra striping. Horizontal rules only under the header, above the total, and at the bottom [Schwabish G2; Tufte Envisioning ch. 3]. In Markdown the renderer provides this; do not simulate rules with characters.
- Row groups separated by whitespace, not lines [Tufte Envisioning ch. 3].
- Highlight only with profile status colors (`#166534`, `#854D0E`, `#991B1B`), one per table, and only when the value carries status semantics [Schwabish G8]. On highlighted HTML cells, include **non-chromatic redundancy** (bold + threshold note, e.g., `> 20%`). No emojis, decorative icons, or arrows in cells; sparklines or mini bars only when the question is trend or ranking inside the table [Schwabish G10; Few ch. 9].
- No em-dashes or en-dashes anywhere: write ranges with `"a"` (PT-BR) or `"to"` (EN), not-collected data with `n/d`, and not-applicable with `n/a`. This is a project convention; Butterick recommends en-dashes for ranges and this skill intentionally diverges.
- Surrounding prose states what to see in the table; the table proves it [Few ch. 16].

## Minimal example (Markdown, `--locale pt`, passes lint)

```markdown
Tabela 1. Latência por serviço, produção, agosto de 2026.

| Serviço | Requisições (mil/dia) | p50 (ms) | p95 (ms) |
|---|---:|---:|---:|
| svc-orders | 1.240,5 | 385,0 | 5.300,0 |
| svc-billing | 312,0 | 610,2 | 6.010,4 |
| api (monólito) | 98,7 | 120,0 | 890,0 |
| **Total** | **1.651,2** | **n/a** | **n/a** |

Fonte: Datadog APM, corte em 31/08/2026. Percentis não são aditivos nem ponderáveis por média; `n/a` indica ausência de percentil global medido.
```

Typical lint failures: `T1` (Markdown only) numeric column using `---` instead of `---:`; `T2` header and caption missing unit; `T3` more than 7 columns; `T4` `385` and `610,2` in the same column; `T5` empty cell; `T7` em-dash or en-dash (in HTML, scanned across the full unescaped file including prose, comments, and `<style>`/`<script>`); `T8` `385.0` in a PT-BR (`--locale pt`) document; `T13` aggregated percentile in a Total row; `T14` Total row sum diverging from preceding rows.

## Comparison matrix (text cells)

When a table compares options against criteria (tool A vs. B, "tabela comparativa"), numeric rules do not apply, but everything else holds:

- Criteria in rows, options in columns; the first column is the text criterion.
- Cell holds a short word or phrase (`"yes"`, `"no"`, `"partial: read-only"`), never emojis, checkmarks, or dashes [Few ch. 9]. Missing information is `n/d`.
- Include a "Decision" or "Recommendation" column only if the table itself supports the decision; otherwise put the decision in prose and let the table prove it.
- The linter still runs and checks `T3`, `T5`, and `T7` (plus `T6`/`T13` if a Total row appears). When no column is detected as numeric, `T1`, `T2`, `T4`, `T8`, `T11`, and `T14` pass vacuously.

## Tokens

`vizctl tokens --scope table` reads `$XDG_CONFIG_HOME/vizctl/tokens.json` or `~/.config/vizctl/tokens.json` (or `$VIZCTL_TOKENS_FILE` / `--profile`), falling back to the neutral profile embedded in `vizctl` (inspectable via `vizctl tokens`). Dark-mode values come from `table_dark` in the active profile.

## References

- `references/regras.md`: rules `A1` to `F3` with source and `lint: Tx` or `manual`.
- `references/html-css.md`: `<table class="viz">` snippet with light and dark CSS.
- `references/bibliografia.md`: sources and what each contributed.
- `vizctl lint-table`: `T1` for Markdown only; `T2` to `T8` and `T13` to `T14` for Markdown and HTML; `T9` to `T12` for HTML only. Output is PT-BR (`OK Tx` / `FALHA Tx`).
- `vizctl tokens --scope table`: table tokens from the active profile (`~/.config/vizctl/tokens.json` or neutral default).
