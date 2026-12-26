# Rules R1 to R25

Each rule cites its source and states whether `vizctl lint-chart` checks it
(`lint: Lx`) or whether it is manual judgment (`manual`). CLI output uses PT-BR
tags (`[AVISO]`, `[FALHA]`, `OK`, `FALHA: N regra(s) violada(s)`). Lint failures
block rendering; warnings (`[AVISO]`) allow exit 0; manual rules are checked
when inspecting the PNG before delivery.

Numeric thresholds marked `heuristic` are choices made by this skill, not
numbers from the cited authors.

## Integrity

- R1. Bars and areas start at zero; length is the encoding, and a truncated
  axis lies. [Tufte VDQI ch. 2; Wilke ch. 17] lint: L3
- R2. Single y-axis. Two measures with different scales become two charts or a
  common index. [Few ch. 12; Wilke ch. 21] lint: L2
- R3. No 3D, shadows, gradients, or perspective: they distort length and area.
  [Tufte VDQI ch. 5; Few ch. 14; Wilke ch. 26] manual
- R4. Lie factor equal to 1: visual variation is proportional to data
  variation. Areas and bubbles encode by area, not radius. [Tufte VDQI ch. 2;
  Wilke ch. 17] manual
- R5. Linear, continuous time axis without skipping empty periods. Add padding
  to the X domain so boundary ticks and points are not clipped or cramped.
  [Wilke ch. 13] manual
- R6. Source and date of the data in `subtitle`. [Wilke ch. 22; Few ch. 12]
  manual

## Data-ink

- R7. No vertical gridlines; horizontal gridlines only if the reader needs to
  read values, in dashed `#E5E7EB` (`default_theme.json`). Avoid redundant
  horizontal gridlines behind horizontal bars that have direct labels. The theme
  already enforces this; do not re-enable `axisX.grid`. [Tufte VDQI ch. 4; Few
  ch. 11; Wilke ch. 23] manual
- R8. No outer frame or border around the chart (`view.stroke: "transparent"` in
  the theme). [Tufte VDQI ch. 4; Wilke ch. 23] manual
- R9. Do not put a value label on every mark; label directly only the point(s)
  that support the title. [Knaflic ch. 3 and 4; Wilke ch. 20] manual
- R10. Legend only with 2 or more series; with 1 series, the title names it.
  Prefer direct labels at the end of the line or inside the slice (never rely
  solely on color plus an external legend for multi-series charts or `arc`).
  [Wilke ch. 20; Knaflic ch. 3] lint: L7, L12 (warning / `"aviso"`)
- R11. Axis labels in `#4B5563` and ticks in `#CBD5E1` (`default_theme.json`);
  never make an axis darker than the data. [Tufte VDQI ch. 4; Few ch. 11]
  manual

## Encoding

- R12. Channel effectiveness: position on a common scale > length > angle > area
  > color. Use the most effective channel the chart form allows. [Munzner ch. 5;
  Bertin] manual
- R13. Nominal color up to 6 values, always from `CATEGORICAL` in fixed order.
  No `scale.scheme` outside the theme. The limit of 6 is a heuristic of this
  skill aligned with the authors' "few categories". [Munzner ch. 10; Wilke ch.
  19] lint: L4
- R14. Quantitative color uses the theme ramp, single hue, light to dark. No
  rainbow scales. [Wilke ch. 4 and 19; Munzner ch. 10] lint: L8
- R15. Diverging scale only with a meaningful zero or target and a hue-free
  neutral center. [Wilke ch. 4; Munzner ch. 10] manual
- R16. State colors (`#166534`, `#854D0E`, `#991B1B`) only for state semantics,
  paired with a label; never as a data series. [Wilke ch. 19; token profile
  convention] manual
- R17. Pie or donut only with up to 3 slices and a large, visible difference;
  otherwise use bars. The limit of 3 is a heuristic. [Few ch. 14; Wilke ch. 10]
  lint: L6
- R18. Emphasis through contrast: one series in primary, the rest in `EMPHASIS`.
  Do not highlight two things. [Knaflic ch. 4] manual
- R19. Never encode identity by color alone: pair with direct labels, shape, or
  texture in multi-series lines, `arc`/pie charts, or 4+ series. [Wilke ch. 20;
  Munzner ch. 10] lint: L12 (warning)

## Text

- R20. Declarative title: state the finding in one sentence with a verb. Never
  use a field name or "X by Y". (`L1` checks only that the title is non-empty,
  not equal to a field name, and at least 2 words; it does not check for a
  verb.) On scatter plots, titles claiming a trend or correlation require a
  regression line and labeled outliers (`L11` matches PT-BR-only keywords:
  `cresce`, `correlacion`, `correlação`, `tendência`, `tendencia`, `tendem`,
  `sobe`, `aumenta`, `quanto maior`). [Knaflic ch. 1 and 7; Wilke ch. 29] lint:
  L1, L11 (warning)
- R21. Unit in the quantitative axis title using tokens recognized by
  `vizctl lint-chart` (`ms`, `s`, `min`, `h`, `dia`, `dias`, `meses`, `un`),
  substrings (`%`, case-sensitive `R$`, `(`, `/`), or an applied `axis.format`
  (`L5` is skipped whenever the `axis.format` key is present); for `mil`
  (thousands), wrap it in parentheses `(mil)`. Any currency unit promised in
  `subtitle` (`R$ mi`, `R$`, `US$`, `BRL`) must appear in the rendered values
  or axes. [Few ch. 12; Wilke ch. 22] lint: L5, L10 (warning)
- R22. Write all chart titles, labels, subtitles, and captions in the language
  of the user's request. For PT-BR charts, use decimal comma, thousands dot,
  `R$` before the value, and lowercase abbreviated months (`vizctl render-chart`
  injects the offline PT-BR locale via `vego.PtBRFormat()` and
  `vego.PtBRTimeFormat()`). [Few ch. 9; project convention] manual
- R23. Horizontal labels; an x-axis with long labels becomes a horizontal chart.
  Keep `labelAngle: 0` explicit when needed (`default_theme.json` does not set
  `labelAngle`). [Few ch. 12; Wilke ch. 24] manual

## Composition and grammar

- R24. Small multiples share scale and ordering; one panel per category, same
  chart form. [Tufte VDQI ch. 8; Tufte Envisioning ch. 4; Wilke ch. 21] manual
- R25. A spec follows the grammar of graphics: data, transform, scale, mark,
  encoding, and guides, in that order of decision. Do not put color on the mark
  when theme `config` already supplies it through the scale. Exception: semantic
  state and emphasis. [Wilkinson ch. 2; Munzner ch. 5] lint: L4 (warning for
  inline `range`)

## Deliberate divergences from the canon

- The embedded theme (`default_theme.json`) uses a 3 px rounded bar end
  (`"cornerRadiusEnd": 3`). Line point markers are off by default (`line` sets
  only `color` and `strokeWidth: 2.2`; enable `"point": true` in the spec when
  needed). Tufte would treat rounded caps as non-data ink [VDQI ch. 4]; Wilke
  tolerates markers that help read discrete points [ch. 13]. This is an
  aesthetic choice of the token profile, not a rule from the authors.
- No em-dashes or en-dashes in titles, subtitles, or labels. This is a project
  convention for all authored text, not a typographic rule from the authors.

## Lint-to-rule map

| Lint | Rule | Severity |
|---|---|---|
| L1 | R20 | fail (non-empty, not a field name, >= 2 words; no verb check) |
| L2 | R2 | fail |
| L3 | R1 | fail |
| L4 | R13, R25 | fail (16 hardcoded `scheme` names incl. object form `{"name": "..."}`, > 6 values), warning (array-form inline `range`) |
| L5 | R21 | warning (skipped when `axis.format` key present; case-sensitive `R$`) |
| L6 | R17 | fail |
| L7 | R10 | warning (only when `legend: null` with > 1 nominal series in `data.values`) |
| L8 | R14 | fail |
| L9 | top-level relative `data.url` | warning (render embeds local URLs, including nested ones) |
| L10 | R21 | warning (`R$ mi`, `R$`, `US$`, `BRL` in `subtitle` missing from axes/formats/`text`) |
| L11 | R20 | warning (scatter with PT-BR-only trend/correlation keywords missing regression or labeled outliers) |
| L12 | R10, R19 | warning (multi-series nominal line or `arc` missing direct-label `text` layer) |
