# Third-party notices

`vizctl` embeds offline pure-Go rendering engines as Go libraries so all diagram
and chart commands execute locally without runtime network requests, headless
browsers, JavaScript bundles, or external Python/CLI toolchains.

## godraw (`v0.1.0`)

`internal/excalidraw` embeds `github.com/alexrios/godraw` directly as an
in-process Go library (including its embedded core Excalidraw font assets and
transitive Go rendering packages declared in `go.mod` / `go.sum`) to parse and
rasterize `.excalidraw` JSON v2 scenes to SVG and PNG.

- Upstream project: https://github.com/alexrios/godraw
- Version: `v0.1.0`
- Copyright: Alex Rios
- SPDX license identifier: `MIT`
- Upstream license notice: https://github.com/alexrios/godraw/blob/v0.1.0/LICENSE

## vego (`v0.1.1`)

`internal/chartrender` embeds `github.com/alexrios/vego` directly as an
in-process pure-Go (`CGO_ENABLED=0`) library to parse, validate, compile, and
render Vega-Lite v5 specifications directly to SVG and PNG with zero Chrome and
zero JavaScript runtime dependencies.

- Upstream project: https://github.com/alexrios/vego
- Version: `v0.1.1`
- Copyright: Alex Rios
- SPDX license identifier: `MIT`
- Upstream license notice: https://github.com/alexrios/vego/blob/v0.1.1/LICENSE
- Embedded fallback fonts: Go Font Family (`golang.org/x/image/font/gofont`, `BSD-3-Clause`)

## d2 (`v0.9.0`)

`internal/d2render` embeds `github.com/d2lang/d2` directly as an in-process
pure-Go (`CGO_ENABLED=0`) library (including its native TALA, ELK via `elk-go`,
and Dagre via `dagro` layout engines, SVG renderer, and `d2raster` PNG
rasterizer) to compile, lay out, and render `.d2` diagrams locally without an
external `d2` CLI binary, headless browser, or JavaScript runtime.
`internal/iso` also reuses `github.com/d2lang/d2` packages (`d2fonts`,
`d2raster`, `d2scene`, and `lib/textmeasure`) to measure labels and rasterize
`<= 700 px` `1x` PNG verification previews in pure Go.

- Upstream project: https://github.com/d2lang/d2
- Version: `v0.9.0`
- Copyright: Terrastruct Inc.
- SPDX license identifier: `MPL-2.0`
- Upstream license notice: https://github.com/d2lang/d2/blob/v0.9.0/LICENSE.txt
