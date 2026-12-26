# Chart palette (accessible default + custom profile)

Derived from the active token profile (neutral default: primary `#0072B2`, or a
custom profile in `~/.config/vizctl/tokens.json`) and frozen only after
`vizctl validate-palette` passes in both modes (validator output is PT-BR).
Inspect the embedded neutral defaults with `vizctl tokens --format json`;
`~/.config/vizctl/theme.json` (and any optional `.mplstyle` in the user/org
profile) mirror the same hex values, except for the known ordinal ramp
divergence documented under `ORDINAL` below (the embedded `default_tokens.json`,
`default_theme.json`, and `default_theme_dark.json` currently fail `--ordinal`
`Delta L adjacente`). If you change a hex value, re-run the validator;
`vizctl` maintainers also paste updated reports here.

## Surfaces

| Mode | Surface | Text | Secondary text | Lines and grid |
|---|---|---|---|---|
| light | `#FFFFFF` | `#1F2937` | `#4B5563` | `#E5E7EB` |
| dark | `#0F172A` | `#F8FAFC` | `#CBD5E1` | `#334155` |

## CATEGORICAL (identity, up to 6 series, fixed order)

| Slot | Hue | Hex |
|---|---|---|
| 1 | blue | `#0072B2` |
| 2 | orange | `#D55E00` |
| 3 | teal | `#009E73` |
| 4 | magenta | `#C026D3` |
| 5 | amber | `#A16207` |
| 6 | cyan | `#0284C7` |

One set serves both modes: every hex falls inside the intersection of the light
(OKLCH — perceptual lightness `L`, chroma `C`, hue `H` — `L` 0.43 to 0.77) and
dark (0.48 to 0.67) lightness bands. Order is the color-vision-deficiency
safety mechanism: assign in sequence, never cycle, and never reorder by value.
A 7th series becomes "Other" or small multiples. Scatter plots, bubble charts,
and maps use only the first 3 slots (`--pairs all`).

```
Paleta (light, superfície #FFFFFF, categórica, pares adjacent): 6 cores
  [PASS] Banda de luminosidade      6 dentro de L 0.43..0.77
  [PASS] Croma mínimo               todos >= 0.1
  [PASS] Separação CVD              pior par adjacent #D55E00 x #009E73 dE 11.0 (deutan); alvo >= 8.0, piso 6.0
  [PASS] Piso visão normal          pior par adjacent #D55E00 x #009E73 dE 25.8; piso 15.0
  [PASS] Contraste vs superfície    todos >= 3.0:1
  -> OK
Paleta (dark, superfície #0F172A, categórica, pares adjacent): 6 cores
  [PASS] Banda de luminosidade      6 dentro de L 0.48..0.67
  [PASS] Croma mínimo               todos >= 0.1
  [PASS] Separação CVD              pior par adjacent #D55E00 x #009E73 dE 11.0 (deutan); alvo >= 8.0, piso 6.0
  [PASS] Piso visão normal          pior par adjacent #D55E00 x #009E73 dE 25.8; piso 15.0
  [PASS] Contraste vs superfície    todos >= 3.0:1
  -> OK
```

## SEQUENTIAL (continuous magnitude)

Sequential scale of the neutral profile (`default_tokens.json`):
`#DBEAFE #BFDBFE #93C5FD #60A5FA #3B82F6 #2563EB #1D4ED8`. Use for heatmaps,
choropleths, and any continuous scale; the light end may recede toward the
surface because it represents "near zero". In dark mode, reverse the direction
(lighter = higher) so the highest value remains the most visible.

When the ramp becomes discrete marks, trim the ends per the `ORDINAL` section
below and validate with `--ordinal`.

## ORDINAL (ordered categories as discrete marks)

Funnels, bands, tiers: one trimmed ramp per mode so the end closest to the
surface maintains >= 2:1 contrast.

| Mode | Hexes |
|---|---|
| light | `#60A5FA #3B82F6 #2563EB #1E40AF #172554` |
| dark | `#DBEAFE #93C5FD #60A5FA #3B82F6 #2563EB` |

```
Paleta (light, superfície #FFFFFF, rampa ordinal): 5 cores
  [PASS] L monótona                 degraus em ordem
  [PASS] Delta L adjacente          todos >= 0.06
  [PASS] Contraste do extremo claro #60A5FA a 2.54:1 vs superfície; piso 2.0:1
  [PASS] Matiz único                amplitude de matiz 13 graus; limite 40
  -> OK
Paleta (dark, superfície #0F172A, rampa ordinal): 5 cores
  [PASS] L monótona                 degraus em ordem
  [PASS] Delta L adjacente          todos >= 0.06
  [PASS] Contraste do extremo claro #2563EB a 3.45:1 vs superfície; piso 2.0:1
  [PASS] Matiz único                amplitude de matiz 11 graus; limite 40
  -> OK
```

> **Known divergence note:** the values currently embedded in `vizctl`
> (`vizctl tokens --format json`, `default_theme.json`, and
> `default_theme_dark.json`:
> `["#60A5FA", "#3B82F6", "#2563EB", "#1D4ED8", "#1E40AF"]` in light and
> `["#DBEAFE", "#BFDBFE", "#93C5FD", "#60A5FA", "#3B82F6"]` in dark) **diverge**
> from the approved ramps above and fail `"Delta L adjacente"` in
> `vizctl validate-palette --ordinal --format json` (`#2563EB` vs `#1D4ED8`:
> `0.058 < 0.06` light; `#DBEAFE` vs `#BFDBFE`: `0.05 < 0.06` dark).

More than 5 ordinal levels: group them. Do not extend the ramp.

## DIVERGING (polarity)

Warm pole `#D55E00` (slot 2), cool pole `#0072B2` (slot 1), hue-free neutral
center. Midpoints are interpolated in OKLab at 50% between each pole and the
neutral.

| Mode | Hexes (warm to cool) |
|---|---|
| light | `#D55E00 #EBB194 #E5E7EB #8BB8D9 #0072B2` |
| dark | `#D55E00 #9E5C3E #475569 #3B6E94 #0072B2` |

The neutral is always zero or the target; never put a hue in the middle. Keep
the same number of steps on each arm.

## STATE (reserved, never a data series)

| Role | Hex | Use |
|---|---|---|
| success | `#166534` | target met, healthy |
| warning | `#854D0E` | degradation, caution |
| error | `#991B1B` | failure, incident |

A series that encodes good or bad (error rate, SLO) uses `STATE`; a series that
is "the 4th series" uses `CATEGORICAL`; never mix both in the same chart.
Always pair state colors with a label or icon, never color alone.

## EMPHASIS

One series in primary `#0072B2`, the rest in `#CBD5E1` (light) or `#334155`
(dark). This is usually the honest answer to "make this chart clearer".

## Run the validator

```bash
vizctl validate-palette "#0072B2,#D55E00,#009E73,#C026D3,#A16207,#0284C7" --mode light [--format text|json]
vizctl validate-palette "#0072B2,#D55E00,#009E73,#C026D3,#A16207,#0284C7" --mode dark --surface "#0F172A" [--format text|json]
vizctl validate-palette "#60A5FA,#3B82F6,#2563EB,#1E40AF,#172554" --ordinal [--format text|json]
```

Thresholds: OKLCH lightness `L` 0.43 to 0.77 light and 0.48 to 0.67 dark; chroma
>= 0.10; adjacent delta E (`dE`) under protanopia and deuteranopia (Machado
2009) >= 8.0 (6.0 to 8.0 is WARN and requires direct labels); normal-vision
`dE` >= 15.0; contrast >= 3.0:1 (WARN below, requires labels). `--ordinal`:
monotonic `L`, delta `L` >= 0.06, light end >= 2.0:1, single hue. `--tritan`
adds tritanopia simulation.
