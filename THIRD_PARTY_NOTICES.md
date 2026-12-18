# Third-party notices

`vizctl` embeds offline rendering engines as Go libraries and static JavaScript
bundles so all diagram and chart commands execute locally without runtime
network requests or external Python/CLI toolchains.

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

## Vega (`v5.33.1`)

`internal/chartrender` embeds the official minified Vega v5 client bundle for
offline headless compilation and rendering.

- Upstream project: https://github.com/vega/vega
- Version: `5.33.1`
- Copyright: University of Washington Interactive Data Lab
- SPDX license identifier: `BSD-3-Clause`
- Upstream license notice: https://github.com/vega/vega/blob/v5.33.1/LICENSE
- Embedded asset: `internal/chartrender/assets/vega.min.js`

## Vega-Lite (`v5.23.0`)

`internal/chartrender` embeds the official minified Vega-Lite v5 compiler bundle
for offline spec compilation.

- Upstream project: https://github.com/vega/vega-lite
- Version: `5.23.0`
- Copyright: University of Washington Interactive Data Lab
- SPDX license identifier: `BSD-3-Clause`
- Upstream license notice: https://github.com/vega/vega-lite/blob/v5.23.0/LICENSE
- Embedded asset: `internal/chartrender/assets/vega-lite.min.js`
