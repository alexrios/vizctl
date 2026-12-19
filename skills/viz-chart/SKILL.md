---
name: viz-chart
description: Create charts (bar, line, area, scatter, heatmap, sparkline, small multiples) as Vega-Lite specs rendered to SVG or PNG, or matplotlib/plotnine figures, following the chart canon (Tufte, Wilkinson, Munzner, Wilke, Few, Knaflic, Bertin, FT Visual Vocabulary) and a CVD-validated token profile, then lint them. Use when the user asks for a chart, graph, plot, figure or "gráfico", says "visualizar esses dados", "faz um gráfico disso", "plota isso", "mostra a tendência", or needs a figure for Google Docs, Slides, Obsidian, GitLab markdown or an HTML artifact. Do not use for tables (viz-table) or architecture diagrams (viz-arch).
---

# viz-chart

Generate charts that readers interpret accurately at a glance and that belong to
a single visual system: active token profile, color-vision-deficiency
(CVD)-validated palette, and canon rules checked with `vizctl` before rendering.

Write all chart titles, labels, subtitles, and captions in the language of the
user's request.

## When not to use a chart

- Up to 3 numbers: write a sentence.
- Exact lookup values or more than 7 meaningful categories: use the `viz-table`
  skill.
- A single current value with a delta: callout number, plus a sparkline only if
  there is a time series.
- Architecture, service flow, or sequence: use the `viz-arch` skill.

## Procedure

Follow in order. Color comes last and comes from the theme, not from the spec.

### 1. State the task

Write in one line what the reader needs to do and why: compare magnitude, track
a trend, spot deviation from target, inspect part-to-whole, inspect
distribution, or inspect correlation [Munzner ch. 2 and 3]. Note the audience
and destination (Docs, Slides, vault, GitLab, artifact). If the destination is
not obvious, ask.

### 2. Choose the form

Consult `references/forma.md` and pick the default form for the task. Note the
anti-pattern you are avoiding. Fixed rules: sorted horizontal bars to compare
categories; lines for time series; no pie charts with more than 3 slices; no
dual y-axis; more than 6 series becomes small multiples or "Other".

### 3. Map channels

Position on a common scale > length > angle > area > color [Munzner ch. 5;
Bertin]. The most important variable gets the most effective channel. Color does
exactly one job per chart: identity (`CATEGORICAL`), magnitude (`SEQUENTIAL`),
order (`ORDINAL`), polarity (`DIVERGING`), or state (`STATE`). Never two at
once.

### 4. Write the Vega-Lite spec

Save as `name.vl.json` alongside the data. Authoring rules:

- No inline colors in `mark` or `scale.range`: the embedded theme
  (`default_theme.json`) provides the neutral palette and can be overridden by
  `$VIZCTL_THEME_FILE`, `$XDG_CONFIG_HOME/vizctl/theme.json`, or
  `~/.config/vizctl/theme.json`. Semantic exceptions: `STATE` and `EMPHASIS`,
  with explicit `scale.domain` and `scale.range` and a brief note in the title
  explaining why.
- Declarative `title.text` with a verb stating the finding [Knaflic ch. 1 and
  7]. `title.subtitle` with what is being measured, source, and date.
- Put the unit in the quantitative axis title using tokens recognized by
  `speclint.go` (`ms`, `s`, `min`, `h`, `dia`, `dias`, `meses`, `un`),
  substrings (`%`, `R$`, `(`, `/`), or an `axis.format` that already formats
  the value [Few ch. 12]. For `mil` (thousands), wrap it in parentheses (e.g.,
  `(mil)`) so it does not trigger `L5`.
- ISO dates in CSV: declare `"format": {"parse": {"field": "date:'%Y-%m-%d'"}}`
  in `data`; otherwise Vega parses dates as UTC and month labels shift back one
  day in UTC-3.
- `data.url` with a relative path is allowed: `vizctl render-chart` embeds the
  CSV or JSON file next to the spec.
- Series with 2 or more nominal values: prefer **direct labels at the end of the
  line or inside the slice** (never rely solely on color plus an external legend
  in multi-series line charts or `arc`/pie charts).
- Units mentioned in `title.subtitle` (e.g., `R$ mi`) must actually appear in
  the rendered values, axis titles, or formats.
- Scatter plots whose title claims a trend or correlation should include a
  regression line and label notable outliers.
- Add padding to the X domain/scale so boundary ticks and points are not
  clipped or cramped; avoid redundant horizontal gridlines behind horizontal
  bars that already have direct labels.

> **PT-BR localization note:** `vizctl render-chart` injects offline PT-BR
> numeric and time locales via `vego.PtBRFormat()` and `vego.PtBRTimeFormat()`
> (decimal comma, thousands dot, `R$` prefix from `$,.2f`, lowercase
> abbreviated months). Use standard d3 formats (`,.0f`, `.1%`, `$,.2f`) and do
> not rely on `config.locale` in the spec. Always declare
> `"date:'%Y-%m-%d'"` for ISO dates in CSV to avoid the UTC-3 off-by-one-day
> shift.

Minimal template:

```json
{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": {"text": "MAU grew 13% from March to August",
            "subtitle": "Monthly active users. Source: analytics.mau, 2026-09-08"},
  "data": {"url": "mau.csv", "format": {"parse": {"month": "date:'%Y-%m-%d'"}}},
  "mark": "bar",
  "encoding": {
    "x": {"field": "month", "type": "ordinal", "timeUnit": "yearmonth",
          "axis": {"title": null, "format": "%b/%y"}},
    "y": {"field": "mau", "type": "quantitative",
          "axis": {"title": "Active users (un)", "format": ",.0f"}}
  }
}
```

### 5. Run the lint until exit 0

To validate only the spec without rendering (`vizctl render-chart` runs this
lint automatically in-process by default):

```bash
vizctl lint-chart name.vl.json [--format text|json]
```

Rules summary: `L1` declarative title; `L2` no dual y-axis; `L3` bar and area
start at zero; `L4` nominal color up to 6 values and no `scheme` outside the
theme; `L5` unit on axis (warning / `"aviso"`); `L6` pie up to 3 slices; `L7`
legend with multiple series (warning); `L8` quantitative color without `scheme`;
`L9` relative `data.url` (warning); `L10` currency unit from `subtitle` missing
from axes, formats, or `text` layer (warning); `L11` scatter with
trend/correlation title missing regression line or outlier labels (warning);
`L12` multi-series nominal line or `arc` missing a `text` layer for direct
labels (warning). Each rule and its citation are in `references/regras.md`. Fix
the spec, never the lint.

### 6. Render

```bash
# Single command: runs lint-chart (L1..L12) + leak-check in-process and exports SVG and 2x PNG in one pass
vizctl render-chart name.vl.json -o name.svg -o name.png --scale 2

# Single output or dark surface (--dark)
vizctl render-chart name.vl.json -o name.svg
vizctl render-chart name.vl.json -o name.png --scale 2 --dark
```

`vizctl render-chart` (alias: `render`) accepts repeatable `-o`/`--out` flags to
generate multiple `.svg` and `.png` targets in a single pure-Go pass (no Chrome
and no JavaScript, via embedded `vego`) and runs **`lint-chart` (`L1`..`L12`) and
`leak-check` in-process by default** (aborting with `exit 1` before rendering on
any `L1`..`L8` failure or any leak in the spec or SVGs; `--no-lint` and
`--no-leak-check` disable them when needed, and `--deny-list FILE` /
`--allow-host HOST` are forwarded to `leak-check`). The binary embeds the
offline pure-Go Vega-Lite v5 engine (`vego`): merges the embedded `theme.json`
under the spec's `config` (the spec wins), embeds local `data.url` files (`.csv`
or `.json`), loads fonts from `~/Library/Fonts` on macOS (falling back to the
embedded Go Font Family on Linux/CI with no tofu), and injects PT-BR numeric and
time locales with no external dependencies. `--dark` switches the surface to
`#0F172A` by default and text to light tones (`theme-dark.json` can override;
`--no-theme` disables the default theme and `--theme FILE` applies a custom
JSON file).

`vizctl` replaces all local scripts in this skill. Theme profiles and optional
stylesheets (for example, a `.mplstyle` for matplotlib or plotnine) belong to
the org profile or user configuration outside this repository; in
matplotlib/plotnine, set the color cycle to `CATEGORICAL` and save at 200 dpi
(`ax.bar` and `ax.plot` have separate cycles in matplotlib, so pass `color=`
when mixing marks).

### 7. Inspect the output

Inspect the PNG via `read_file`. Check for: colliding or clipped labels, title
fitting on one line, readable x-axis without rotation, bars starting at zero,
legend close to the data, color doing a single job, no vertical gridlines. The
palette validator checks color; only the human eye checks layout. If anything
collides, adjust `width`, `height`, or `labelLimit`, or switch to horizontal,
and return to step 5.

## Pre-delivery checklist

1. Title states the finding instead of describing axes [Knaflic ch. 1 and 7].
2. Source and date in `subtitle` [Wilke ch. 22].
3. Bars and areas start at zero [Tufte VDQI ch. 2].
4. Single y-axis [Few ch. 12; Wilke ch. 21].
5. Categories sorted by value, not alphabetically [Few ch. 11; Wilke ch. 6].
6. Up to 6 series (heuristic), colors from `CATEGORICAL` in fixed order
   [Munzner ch. 10; Wilke ch. 19].
7. Sequential uses one hue, light to dark; diverging has a neutral center
   [Wilke ch. 4].
8. No vertical gridlines, no outer frame, no 3D [Tufte VDQI ch. 4 and 5; Wilke
   ch. 26].
9. Direct label only on the point(s) that support the title [Knaflic ch. 4].
10. Locale-appropriate numbers (for PT-BR: decimal comma) and visible unit
    [Few ch. 12].

## Destinations

| Destination | Format | How |
|---|---|---|
| Google Docs / Slides | 2x PNG, white background | image in markdown or slide |
| Obsidian / GitLab markdown | SVG alongside the note, `![alt](./name.svg)`; keep `.vl.json` next to it | GitLab and Obsidian render SVG |
| HTML artifact | Vega-Embed via cdnjs (pinned versions; requires network, unlike `vizctl` offline rendering) with inline `theme.json`, or inline SVG | respect `prefers-color-scheme` using `SURFACE["dark"]` |

Details in `references/destinos.md`.

## Palette

Single source of truth (SSOT) in `internal/tokens/default_tokens.json`
(inspectable with `vizctl tokens`); `~/.config/vizctl/theme.json` (and any
optional user-profile `.mplstyle`) mirror the same hex values.

| Role | Hexes |
|---|---|
| CATEGORICAL | `#0072B2 #D55E00 #009E73 #C026D3 #A16207 #0284C7` |
| SEQUENTIAL | profile sequential scale |
| ORDINAL light / dark | active profile ordinal ramp (light / dark) |
| DIVERGING light | `#D55E00 #EBB194 #E5E7EB #8BB8D9 #0072B2` |
| STATE | `#166534 #854D0E #991B1B`, never used as a data series |
| SURFACE | `#FFFFFF` / `#0F172A` |

If you change a hex value in `internal/tokens/default_tokens.json` (or
`~/.config/vizctl/tokens.json`), run:

```bash
vizctl validate-palette "#hex,#hex,..." --mode light [--format text|json]
vizctl validate-palette "#hex,#hex,..." --mode dark --surface "#0F172A" [--format text|json]
vizctl validate-palette "#hex,#hex,..." --ordinal [--format text|json]
```

until exit 0 in both modes, replicate the values into
`~/.config/vizctl/theme.json` (and `vizctl`'s embedded asset) and any
user-profile stylesheets, and paste the reports into `references/paleta.md`.
Ramps use `--ordinal`; scatter plots, bubble charts, and maps require
`--pairs all` and are restricted to the first 3 slots (`--tritan` adds
tritanopia simulation).

## Fonts

The embedded theme (`internal/chartrender/assets/default_theme.json`) uses the
system sans stack
(`-apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif`),
falling back to the embedded Go Font Family on Linux/CI. Only when a custom
`theme.json` requests `Outfit` and it is missing from `~/Library/Fonts` does
`vizctl render-chart` emit a warning (`MissingOutfitWarning`) and fall back to
the embedded Go Font Family; in SVGs, `font-family` depends on the fonts
installed for whoever opens the file.

## References

- `references/forma.md`: task-to-form mapping, alternatives, and anti-patterns;
  when not to use a chart.
- `references/regras.md`: `R1` to `R25` with verified citations, `lint: Lx` or
  `manual`, and deliberate divergences from the canon.
- `references/paleta.md`: palettes, validator reports, and how to derive them.
- `references/destinos.md`: details by destination.
- `references/bibliografia.md`: sources and what each contributed.
