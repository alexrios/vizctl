package chartrender

import _ "embed"

// Embedded Vega v5, Vega-Lite v5, and neutral default chart theme assets
// for 100% offline rendering with zero runtime network access.
const (
	VegaVersion     = "5.33.1"
	VegaLiteVersion = "5.23.0"
)

//go:embed assets/vega.min.js
var vegaJS []byte

//go:embed assets/vega-lite.min.js
var vegaLiteJS []byte

//go:embed assets/default_theme.json
var defaultThemeJSON []byte

//go:embed assets/default_theme_dark.json
var defaultThemeDarkJSON []byte
