package chartrender

import (
	_ "embed"
	"runtime/debug"

	"github.com/alexrios/vego"
)

//go:embed assets/default_theme.json
var defaultThemeJSON []byte

//go:embed assets/default_theme_dark.json
var defaultThemeDarkJSON []byte

// VegoVersion returns the module version of github.com/alexrios/vego from
// runtime/debug.ReadBuildInfo(), falling back to "v"+vego.Version when build
// info is unavailable or uses a local replace without a version tag.
func VegoVersion() string {
	info, ok := debug.ReadBuildInfo()
	if ok && info != nil {
		for _, dep := range info.Deps {
			if dep == nil || dep.Path != "github.com/alexrios/vego" {
				continue
			}
			v := dep.Version
			if dep.Replace != nil && dep.Replace.Version != "" {
				v = dep.Replace.Version
			}
			if v != "" && v != "(devel)" {
				return v
			}
		}
	}
	if vego.Version != "" {
		return "v" + vego.Version
	}
	return "embedded"
}
