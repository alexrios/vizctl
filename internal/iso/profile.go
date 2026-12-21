package iso

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/alexrios/vizctl/internal/tokens"
)

// colorProfile maps built-in colors to replacements for one render only.
type colorProfile map[string]string

var hexColor = regexp.MustCompile("#[0-9a-fA-F]{6}\\b")

func loadProfile(name string) (colorProfile, error) {
	if name == "" {
		name = tokens.ActiveProfileName()
	}
	if name != "" && !tokens.IsValidProfileName(name) {
		return nil, fmt.Errorf("invalid profile name %q", name)
	}
	path := tokens.ResolveConfigFile("iso.json", "VIZCTL_ISO_FILE", name)
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw map[string]string
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if raw == nil {
		return nil, fmt.Errorf("%s: expected a color map", path)
	}
	colors := make(colorProfile, len(raw))
	for src, dst := range raw {
		if len(src) != 7 || len(dst) != 7 || !hexColor.MatchString(src) || !hexColor.MatchString(dst) {
			return nil, fmt.Errorf("%s: expected #RRGGBB keys and values", path)
		}
		key := strings.ToUpper(src)
		if _, exists := colors[key]; exists {
			return nil, fmt.Errorf("%s: duplicate color %s", path, key)
		}
		colors[key] = strings.ToUpper(dst)
	}
	return colors, nil
}

func (p colorProfile) color(s string) string {
	if c, ok := p[strings.ToUpper(s)]; ok {
		return c
	}
	return s
}

// Only process static templates, never serialized user content.
func (p colorProfile) applyTemplate(s string) string {
	if len(p) == 0 {
		return s
	}
	return hexColor.ReplaceAllStringFunc(s, p.color)
}

func (p colorProfile) canvas(step ResolvedStep) *VectorCanvas {
	vc := BuildStepCanvas(step)
	if len(p) > 0 {
		vc.colors = p
		vc.Bg = p.color(vc.Bg)
		for i := range vc.Items {
			item := &vc.Items[i]
			// Built-in SVG gradients mask the solid fill used by the PNG renderer.
			if fill, ok := p[strings.ToUpper(item.Fill)]; ok {
				item.Fill = fill
				item.SVGFill = ""
			}
			item.Stroke = p.color(item.Stroke)
		}
	}
	return vc
}
