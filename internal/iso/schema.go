package iso

import (
	"encoding/json/v2"
	"fmt"
	"strings"
)

// Spec is the declarative 2.5D architecture diagram specification.
// Version 1 describes a single-state Scene; Version 2 describes multi-state Steps[].
type Spec struct {
	Version int          `json:"version"`
	Lang    string       `json:"lang,omitempty"`   // "en" (default) | "pt-BR"
	Layout  string       `json:"layout,omitempty"` // "" | "manual" | "auto"
	Title   string       `json:"title"`
	Summary string       `json:"summary,omitempty"`
	Metrics []Metric     `json:"metrics,omitempty"`
	Legend  []LegendItem `json:"legend,omitempty"`
	Scene   Scene        `json:"scene,omitzero"`
	Steps   []Step       `json:"steps,omitempty"`
}

// Step represents one architectural state inside a Version 2 evolution spec.
type Step struct {
	ID      string       `json:"id"`
	Label   string       `json:"label,omitempty"`
	Title   string       `json:"title"`
	Summary string       `json:"summary,omitempty"`
	Metrics []Metric     `json:"metrics,omitempty"`
	Legend  []LegendItem `json:"legend,omitempty"`
	Changes []string     `json:"changes,omitempty"`
	Scene   Scene        `json:"scene"`
}

// ResolvedStep is a normalized, layout-resolved architectural state ready for rendering.
// Version 1 specs resolve into a single ResolvedStep; Version 2 specs resolve one per Step.
type ResolvedStep struct {
	Index   int          `json:"index"`
	ID      string       `json:"id"`
	Label   string       `json:"label"`
	Title   string       `json:"title"`
	Summary string       `json:"summary,omitempty"`
	Metrics []Metric     `json:"metrics,omitempty"`
	Legend  []LegendItem `json:"legend,omitempty"`
	Changes []string     `json:"changes,omitempty"`
	Scene   Scene        `json:"scene"`
}

type Metric struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Tone  string `json:"tone,omitempty"` // neutral | ok | warn | danger
}

type LegendItem struct {
	Kind  string `json:"kind"` // sync | async | added | modified | removed | fault | primary | secondary | danger
	Label string `json:"label"`
}

type Scene struct {
	Zones    []Zone   `json:"zones,omitempty"`
	Entities []Entity `json:"entities"`
	Links    []Link   `json:"links,omitempty"`
	Flows    []Flow   `json:"flows,omitempty"`
}

type Zone struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	Members []string `json:"members"`
}

// EntityBadge attaches a floating status pill above an entity's top face.
type EntityBadge struct {
	Text string `json:"text"`
	Tone string `json:"tone,omitempty"` // neutral | ok | warn | danger | primary | secondary
}

type Entity struct {
	ID       string       `json:"id"`
	Kind     string       `json:"kind"` // client | lb | service | db | cache | queue | external
	Label    string       `json:"label"`
	Sublabel string       `json:"sublabel,omitempty"`
	Badge    *EntityBadge `json:"badge,omitempty"`
	X        *float64     `json:"x,omitempty"`
	Y        *float64     `json:"y,omitempty"`
	Replicas int          `json:"replicas,omitempty"`
	Delta    string       `json:"delta,omitempty"` // none | added | modified | removed | fault
	Detail   string       `json:"detail,omitempty"`
}

type Link struct {
	ID        string       `json:"id"`
	From      string       `json:"from"`
	To        string       `json:"to"`
	Protocol  string       `json:"protocol,omitempty"`
	Style     string       `json:"style,omitempty"` // sync | async
	Bend      string       `json:"bend,omitempty"`  // x-first | y-first
	Waypoints [][2]float64 `json:"waypoints,omitempty"`
	Detail    string       `json:"detail,omitempty"`
}

type Flow struct {
	ID     string   `json:"id"`
	Label  string   `json:"label"`
	Route  []string `json:"route"`
	Tone   string   `json:"tone,omitempty"` // primary | secondary | ok | warn | danger
	Rate   float64  `json:"rate,omitempty"` // proportional packet frequency (0.1..1.0)
	Bounce bool     `json:"bounce,omitempty"`
}

// FloatPtr returns a pointer to v for populating Entity.X and Entity.Y coordinates.
func FloatPtr(v float64) *float64 {
	return &v
}

func entX(e Entity) float64 {
	if e.X == nil {
		return 0
	}
	return *e.X
}

func entY(e Entity) float64 {
	if e.Y == nil {
		return 0
	}
	return *e.Y
}

func sceneNeedsAutoLayout(scene *Scene) bool {
	if scene == nil {
		return false
	}
	for _, e := range scene.Entities {
		if e.X == nil || e.Y == nil {
			return true
		}
	}
	return false
}

var validEntityKinds = map[string]bool{
	"client":   true,
	"lb":       true,
	"service":  true,
	"db":       true,
	"cache":    true,
	"queue":    true,
	"external": true,
}

var validDeltas = map[string]bool{
	"":         true,
	"none":     true,
	"added":    true,
	"modified": true,
	"removed":  true,
	"fault":    true,
}

var validLinkStyles = map[string]bool{
	"":      true,
	"sync":  true,
	"async": true,
}

var validBends = map[string]bool{
	"":        true,
	"x-first": true,
	"y-first": true,
}

var validTones = map[string]bool{
	"":          true,
	"neutral":   true,
	"primary":   true,
	"secondary": true,
	"ok":        true,
	"warn":      true,
	"danger":    true,
}

var validLangs = map[string]bool{
	"":      true,
	"en":    true,
	"pt-BR": true,
}

var validLayouts = map[string]bool{
	"":       true,
	"manual": true,
	"auto":   true,
}

// ParseSpec decodes and normalizes a scene JSON document (Version 1 or 2).
func ParseSpec(data []byte) (*Spec, error) {
	var spec Spec
	if err := json.Unmarshal(data, &spec); err != nil {
		return nil, fmt.Errorf("invalid iso JSON: %w", err)
	}
	spec.normalize()
	return &spec, nil
}

func (s *Spec) normalize() {
	s.Title = strings.TrimSpace(s.Title)
	s.Summary = strings.TrimSpace(s.Summary)
	s.Layout = strings.ToLower(strings.TrimSpace(s.Layout))

	lang := strings.TrimSpace(s.Lang)
	switch strings.ToLower(lang) {
	case "", "en":
		s.Lang = "en"
	case "pt-br":
		s.Lang = "pt-BR"
	default:
		s.Lang = lang
	}

	normalizeScene(&s.Scene)
	for i := range s.Steps {
		st := &s.Steps[i]
		st.ID = strings.TrimSpace(st.ID)
		st.Label = strings.TrimSpace(st.Label)
		st.Title = strings.TrimSpace(st.Title)
		st.Summary = strings.TrimSpace(st.Summary)
		for j := range st.Changes {
			st.Changes[j] = strings.TrimSpace(st.Changes[j])
		}
		normalizeScene(&st.Scene)
	}
}

func normalizeScene(scene *Scene) {
	for i := range scene.Entities {
		e := &scene.Entities[i]
		e.ID = strings.TrimSpace(e.ID)
		e.Kind = strings.ToLower(strings.TrimSpace(e.Kind))
		e.Sublabel = strings.TrimSpace(e.Sublabel)
		e.Delta = strings.ToLower(strings.TrimSpace(e.Delta))
		if e.Delta == "" {
			e.Delta = "none"
		}
		if e.Replicas <= 0 {
			e.Replicas = 1
		}
		if e.Badge != nil {
			e.Badge.Text = strings.TrimSpace(e.Badge.Text)
			e.Badge.Tone = strings.ToLower(strings.TrimSpace(e.Badge.Tone))
			if e.Badge.Tone == "" {
				e.Badge.Tone = "neutral"
			}
		}
	}
	for i := range scene.Links {
		l := &scene.Links[i]
		l.ID = strings.TrimSpace(l.ID)
		l.From = strings.TrimSpace(l.From)
		l.To = strings.TrimSpace(l.To)
		l.Style = strings.ToLower(strings.TrimSpace(l.Style))
		if l.Style == "" {
			l.Style = "sync"
		}
		l.Bend = strings.ToLower(strings.TrimSpace(l.Bend))
		if l.Bend == "" {
			l.Bend = "x-first"
		}
	}
	for i := range scene.Flows {
		f := &scene.Flows[i]
		f.ID = strings.TrimSpace(f.ID)
		f.Tone = strings.ToLower(strings.TrimSpace(f.Tone))
		if f.Tone == "" {
			f.Tone = "primary"
		}
		if f.Rate <= 0 {
			f.Rate = 0.5
		}
		if f.Rate > 1.0 {
			f.Rate = 1.0
		}
	}
}

func (s *Spec) isMultiStep() bool {
	return s.Version == 2 || len(s.Steps) > 0
}

// ResolveSteps returns a deep-copied, layout-resolved list of steps for both
// Version 1 (single step) and Version 2 (multi-step) specifications.
func (s *Spec) ResolveSteps() []ResolvedStep {
	if s == nil {
		return nil
	}
	lang := s.Lang
	if lang == "" {
		lang = "en"
	}

	if s.isMultiStep() {
		out := make([]ResolvedStep, 0, len(s.Steps))
		for i, st := range s.Steps {
			id := st.ID
			if id == "" {
				id = fmt.Sprintf("step-%d", i+1)
			}
			label := st.Label
			if label == "" {
				label = st.Title
			}
			if label == "" {
				if lang == "pt-BR" {
					label = fmt.Sprintf("Passo %d", i+1)
				} else {
					label = fmt.Sprintf("Step %d", i+1)
				}
			}
			legend := cloneSlice(st.Legend)
			if len(legend) == 0 {
				legend = cloneSlice(s.Legend)
			}
			scene := cloneScene(st.Scene)
			if s.Layout == "auto" || sceneNeedsAutoLayout(&scene) {
				ApplyAutoLayout(&scene)
			}
			out = append(out, ResolvedStep{
				Index:   i,
				ID:      id,
				Label:   label,
				Title:   st.Title,
				Summary: st.Summary,
				Metrics: cloneSlice(st.Metrics),
				Legend:  legend,
				Changes: cloneSlice(st.Changes),
				Scene:   scene,
			})
		}
		return out
	}

	defaultLabel := "Overview"
	if lang == "pt-BR" {
		defaultLabel = "Visão geral"
	}
	scene := cloneScene(s.Scene)
	if s.Layout == "auto" || sceneNeedsAutoLayout(&scene) {
		ApplyAutoLayout(&scene)
	}
	return []ResolvedStep{
		{
			Index:   0,
			ID:      "step-1",
			Label:   defaultLabel,
			Title:   s.Title,
			Summary: s.Summary,
			Metrics: cloneSlice(s.Metrics),
			Legend:  cloneSlice(s.Legend),
			Scene:   scene,
		},
	}
}

// ToSpec adapts a ResolvedStep back into a single-state Version 1 Spec for rendering.
func (r ResolvedStep) ToSpec(lang string) *Spec {
	if lang == "" {
		lang = "en"
	}
	return &Spec{
		Version: 1,
		Lang:    lang,
		Title:   r.Title,
		Summary: r.Summary,
		Metrics: cloneSlice(r.Metrics),
		Legend:  cloneSlice(r.Legend),
		Scene:   cloneScene(r.Scene),
	}
}

func cloneSlice[T any](in []T) []T {
	if len(in) == 0 {
		return nil
	}
	out := make([]T, len(in))
	copy(out, in)
	return out
}

func cloneScene(in Scene) Scene {
	out := Scene{
		Zones:    make([]Zone, len(in.Zones)),
		Entities: make([]Entity, len(in.Entities)),
		Links:    make([]Link, len(in.Links)),
		Flows:    make([]Flow, len(in.Flows)),
	}
	for i, z := range in.Zones {
		z.Members = cloneSlice(z.Members)
		out.Zones[i] = z
	}
	for i, e := range in.Entities {
		if e.X != nil {
			v := *e.X
			e.X = &v
		}
		if e.Y != nil {
			v := *e.Y
			e.Y = &v
		}
		if e.Badge != nil {
			b := *e.Badge
			e.Badge = &b
		}
		out.Entities[i] = e
	}
	for i, l := range in.Links {
		l.Waypoints = cloneSlice(l.Waypoints)
		out.Links[i] = l
	}
	for i, f := range in.Flows {
		f.Route = cloneSlice(f.Route)
		out.Flows[i] = f
	}
	return out
}

// KindPalette defines top, left, right face fills and stroke for an entity kind.
type KindPalette struct {
	Top    string
	Left   string
	Right  string
	Stroke string
}

// ThemePalette holds closed semantic colors for light and dark surfaces.
// All foreground/background pairs are statically tested for WCAG contrast.
type ThemePalette struct {
	CanvasBg    string
	GridStroke  string
	Shadow      string
	Ink         string
	InkMuted    string
	Border      string
	ZoneFill    string
	ZoneStroke  string
	LinkSync    string
	LinkAsync   string
	PillBg      string
	PillBorder  string
	Primary     string
	Secondary   string
	Ok          string
	Warn        string
	Danger      string
	DeltaAdded  string
	DeltaMod    string
	DeltaRem    string
	DeltaFault  string
	EntityKinds map[string]KindPalette
}

// LightPalette is the neutral default light theme derived from vizctl tokens.
var LightPalette = ThemePalette{
	CanvasBg:   "#F6F1E9",
	GridStroke: "#E4DCCE",
	Shadow:     "#6B5236",
	Ink:        "#231F1B",
	InkMuted:   "#5C554C",
	Border:     "#D6CCB9",
	ZoneFill:   "#FDFBF7",
	ZoneStroke: "#7A7063",
	LinkSync:   "#3B352E",
	LinkAsync:  "#0060A8",
	PillBg:     "#FFFDF9",
	PillBorder: "#C9BFB0",
	Primary:    "#0060A8",
	Secondary:  "#CB5200",
	Ok:         "#007C5F",
	Warn:       "#9A5400",
	Danger:     "#B42318",
	DeltaAdded: "#007C5F",
	DeltaMod:   "#0060A8",
	DeltaRem:   "#6B6359",
	DeltaFault: "#B42318",
	EntityKinds: map[string]KindPalette{
		"client":   {Top: "#FDF3D7", Left: "#EBD5A7", Right: "#DEC08A", Stroke: "#2A2520"},
		"lb":       {Top: "#DCEBFF", Left: "#B2CEF2", Right: "#8FB5E8", Stroke: "#2A2520"},
		"service":  {Top: "#DDF1FC", Left: "#AED8F2", Right: "#84BFE5", Stroke: "#2A2520"},
		"db":       {Top: "#ECE5FA", Left: "#D3C4F0", Right: "#B9A4E6", Stroke: "#2A2520"},
		"cache":    {Top: "#D4F5E9", Left: "#9FE0C8", Right: "#72CBA9", Stroke: "#2A2520"},
		"queue":    {Top: "#FFEAD5", Left: "#F7CBA0", Right: "#EEB078", Stroke: "#2A2520"},
		"external": {Top: "#F1ECE4", Left: "#E0D9CE", Right: "#CFC7BA", Stroke: "#5C544B"},
	},
}

// DarkPalette is the paired dark theme used by the HTML player on [data-theme="dark"].
var DarkPalette = ThemePalette{
	CanvasBg:   "#11161D",
	GridStroke: "#1E2631",
	Shadow:     "#020408",
	Ink:        "#F4F0EA",
	InkMuted:   "#C9C1B6",
	Border:     "#333B46",
	ZoneFill:   "#1A212B",
	ZoneStroke: "#6B7280",
	LinkSync:   "#CFC8BE",
	LinkAsync:  "#63B8E8",
	PillBg:     "#1C232D",
	PillBorder: "#444D5A",
	Primary:    "#63B8E8",
	Secondary:  "#F59E0B",
	Ok:         "#34D399",
	Warn:       "#FBBF24",
	Danger:     "#F87171",
	DeltaAdded: "#34D399",
	DeltaMod:   "#63B8E8",
	DeltaRem:   "#94A3B8",
	DeltaFault: "#F87171",
	EntityKinds: map[string]KindPalette{
		"client":   {Top: "#6F4E1E", Left: "#553A14", Right: "#3F2A0C", Stroke: "#F6DF9F"},
		"lb":       {Top: "#244A7E", Left: "#1B375F", Right: "#142947", Stroke: "#9CC5F4"},
		"service":  {Top: "#1C4F6E", Left: "#143A52", Right: "#0F2C3F", Stroke: "#8FD0F0"},
		"db":       {Top: "#4B3577", Left: "#39275C", Right: "#2B1D46", Stroke: "#D9CDF6"},
		"cache":    {Top: "#165E4B", Left: "#104738", Right: "#0B362B", Stroke: "#9DE2C7"},
		"queue":    {Top: "#7A421B", Left: "#5D3112", Right: "#46230B", Stroke: "#F8C89B"},
		"external": {Top: "#242B35", Left: "#1A2028", Right: "#14181F", Stroke: "#9BA3AE"},
	},
}

func toneColor(p ThemePalette, tone string) string {
	switch tone {
	case "secondary":
		return p.Secondary
	case "ok":
		return p.Ok
	case "warn":
		return p.Warn
	case "danger":
		return p.Danger
	default:
		return p.Primary
	}
}
