# Choosing the form

Decide the form before color. The reader's task chooses the chart, and
sometimes the right answer is not a chart. Synthesized from FT Visual
Vocabulary, Munzner (ch. 5 and 7), and Few (ch. 3, 6, and 11).

## When it is not a chart

| Your data is... | Use | Instead of |
|---|---|---|
| A single current value, maybe with change | Callout number with delta and, if there is a series, a sparkline | Single bar |
| Up to 3 numbers | Sentence or bullets | 3-bar chart |
| More than 7 categories that the reader must read accurately | Table (`viz-table` skill) | More colors |
| Exact lookup values, not comparison | Table (`viz-table`) | Bars with labels on every bar |
| One ratio against a threshold | Progress bar or bullet graph | 2-slice pie chart |

## Task to form

| Reader task | Default form | Alternative | Anti-pattern | Color |
|---|---|---|---|---|
| Compare magnitude across categories | Horizontal bars, sorted by value | Lollipop if > 12 categories | Pie, 3D bars, non-zero baseline | 1 hue (slot 1) |
| View ranking | Sorted horizontal bars | Dumbbell for before and after | Pie | 1 hue, emphasis on item of interest |
| Trend over time (1 series) | Line | Area if cumulative volume matters; bars for few discrete periods | Smoothed line, area y-axis not starting at zero | 1 hue |
| Trend over time (2 to 6 series) | Lines with direct end labels | Small multiples if lines cross heavily | Dual y-axis, legend far from data | `CATEGORICAL` in order |
| Change between two periods per item | Dumbbell or slope chart | Grouped bars if few items | Grouped bars with many items | 2 shades of 1 hue |
| Part-to-whole, 1 snapshot | Single stacked bar or sorted simple bars | Pie only with up to 3 slices and large difference | 8-slice donut, exploded pie | `CATEGORICAL` |
| Part-to-whole over time | 100% stacked area or stacked bars | Percentage lines if parts matter more than total | Side-by-side pies | `CATEGORICAL` |
| Distribution of 1 variable | Histogram | Density if continuous with many points; boxplot for summary | Mean bars without spread | 1 hue |
| Distribution across groups | Boxplot or violin per group | Strip plot for few points; ridgeline for many groups | Mean bars hiding error | 1 hue or `CATEGORICAL` |
| Correlation between 2 variables | Scatter | Faceted scatter by group; trend line if requested | Line connecting unordered points | 1 hue; up to 3 groups with `--pairs all` |
| Deviation from reference or target | Diverging bars from zero | Line with target `rule` | Two bars (actual and target) per item | `DIVERGING` |
| Ordered scale (Likert, sentiment) | Diverging stacked bar centered on neutral | Simple bars per level | Pie | `DIVERGING` |
| Magnitude on a grid (day x hour, service x metric) | Heatmap | Color-filled table if exact values matter | 3D bars, bubbles in a grid | `SEQUENTIAL` |
| Flow between states or stages | Funnel bars (horizontal, ordered) | Sankey only if branching between paths is the point | Trapezoidal funnel, pyramid | `ORDINAL` |
| Geographic space | Choropleth by region | Proportional bubbles if values are absolute | Heatmap not normalized by population | `SEQUENTIAL` |
| One series matters, the rest is context | Emphasis: 1 hue and the rest in `EMPHASIS` | Small multiples highlighting the focus series in each panel | 6 equally bright lines | 1 hue + gray |
| Many series (> 6) | Small multiples with shared scale | Group tail into "Other" | Generating extra hues | 1 hue per panel |

## Rules behind the table

- Position on a common scale is the most accurate channel; length comes next;
  angle, area, and color rank last [Munzner ch. 5; Bertin]. That is why bars
  beat pies and scatter plots beat bubble charts.
- Sort nominal categories by value, never alphabetically, unless the reader will
  look items up by name [Few ch. 11].
- Use horizontal layout when labels are long or there are more than 6
  categories; vertical when the x-axis is time [Few ch. 6; Wilke ch. 13].
- Bars and areas encode length and must start at zero; lines and points encode
  position and may use a truncated axis if variation is the point, provided the
  title says so [Tufte VDQI ch. 2; Wilke ch. 17].
- Two metrics with different scales: use two aligned charts or index both to a
  common baseline. Never use a dual y-axis [Few ch. 12; Wilke ch. 21].
- Sequential is the safe default for magnitude; categorical only when series
  are the subject; diverging only when a meaningful zero or target exists
  [Wilke ch. 4; Munzner ch. 10].
- More than 6 series: group, facet, or switch chart forms. Never generate a 7th
  hue.
