package iso

import (
	"fmt"
	"html"
	"math"
	"strings"
	"sync"

	"github.com/d2lang/d2/lib/textmeasure"
)

// VectorItem represents a single drawing primitive emitted identically to SVG and d2scene.
type VectorItem struct {
	Kind         string // polygon | polyline | ellipse | rect | text
	ID           string
	Class        string
	GroupKind    string // entity | link | zone | overlay | ""
	GroupID      string
	IsEntityBody bool // true for 3D body primitives wrapped in <g class="iso-entity-body">
	AriaLabel    string
	Points       []pt
	CornerRadius float64 // smooth quadratic corner rounding for polygon/polyline
	Transform    string  // optional SVG matrix(a,b,c,d,e,f)
	MatrixVals   [6]float64
	HasMatrix    bool
	CX, CY       float64
	RX, RY       float64
	X, Y, W, H   float64
	Radius       float64
	Fill         string
	SVGFill      string // optional gradient URL override for SVG only (d2raster uses Fill)
	SVGFilter    string // optional filter URL override for SVG only (d2raster ignores)
	FillOp       float64
	Stroke       string
	StrokeW      float64
	StrokeOp     float64
	Dash         []float64
	Text         string
	FontSize     float64
	LetterSpace  float64
	Bold         bool
	Mono         bool
	Anchor       string // start | middle | end
	Strike       bool
}

// VectorCanvas holds the complete projected scene ready for both SVG and PNG rasterization.
type VectorCanvas struct {
	colors  colorProfile
	ViewBox rect
	Bg      string
	Items   []VectorItem
}

// BuildSceneCanvas projects a validated Spec (or its first resolved step) into a dual-output VectorCanvas.
func BuildSceneCanvas(spec *Spec) *VectorCanvas {
	steps := spec.ResolveSteps()
	if len(steps) > 0 {
		return BuildStepCanvas(steps[0])
	}
	return BuildStepCanvas(ResolvedStep{Scene: spec.Scene})
}

var (
	sharedRulerOnce sync.Once
	sharedRuler     *textmeasure.Ruler
	sharedRulerMu   sync.Mutex
)

func getSharedRuler() *textmeasure.Ruler {
	sharedRulerOnce.Do(func() {
		sharedRuler, _ = textmeasure.NewRuler()
	})
	return sharedRuler
}

// BuildStepCanvas projects a single ResolvedStep into a dual-output VectorCanvas.
func BuildStepCanvas(step ResolvedStep) *VectorCanvas {
	scene := cloneScene(step.Scene)
	if sceneNeedsAutoLayout(&scene) {
		ApplyAutoLayout(&scene)
	}
	p := LightPalette
	ruler := getSharedRuler()

	entityByID := make(map[string]Entity, len(scene.Entities))
	for _, e := range scene.Entities {
		entityByID[e.ID] = e
	}

	vc := &VectorCanvas{
		ViewBox: emptyRect(),
		Bg:      p.CanvasBg,
	}

	add := func(it VectorItem) {
		vc.Items = append(vc.Items, it)
		switch it.Kind {
		case "polygon", "polyline":
			for _, q := range it.Points {
				vc.ViewBox.include(q.X, q.Y)
			}
		case "ellipse":
			vc.ViewBox.include(it.CX-it.RX, it.CY-it.RY)
			vc.ViewBox.include(it.CX+it.RX, it.CY+it.RY)
		case "rect":
			vc.ViewBox.include(it.X, it.Y)
			vc.ViewBox.include(it.X+it.W, it.Y+it.H)
		case "text":
			if it.HasMatrix {
				// Transform local text bounds crudely for viewBox inclusion.
				w := measureTextWidth(ruler, it.Text, int(math.Round(it.FontSize)), it.Bold)
				m := it.MatrixVals
				for _, lp := range []pt{{0, 0}, {w, 0}, {0, -it.FontSize}, {w, -it.FontSize}} {
					tx := m[0]*lp.X + m[2]*lp.Y + m[4]
					ty := m[1]*lp.X + m[3]*lp.Y + m[5]
					vc.ViewBox.include(tx, ty)
				}
			} else {
				w := measureTextWidth(ruler, it.Text, int(math.Round(it.FontSize)), it.Bold)
				switch it.Anchor {
				case "middle":
					vc.ViewBox.include(it.X-w/2-4, it.Y-it.FontSize)
					vc.ViewBox.include(it.X+w/2+4, it.Y+4)
				case "end":
					vc.ViewBox.include(it.X-w-4, it.Y-it.FontSize)
					vc.ViewBox.include(it.X+4, it.Y+4)
				default:
					vc.ViewBox.include(it.X-4, it.Y-it.FontSize)
					vc.ViewBox.include(it.X+w+4, it.Y+4)
				}
			}
		}
	}

	// 0. Subtle isometric ground plane grid anchored to entity extents (bounded to prevent
	// non-termination or OOM on huge/non-finite coordinates).
	if len(scene.Entities) > 0 {
		minGX, minGY := math.Inf(1), math.Inf(1)
		maxGX, maxGY := math.Inf(-1), math.Inf(-1)
		for _, e := range scene.Entities {
			ex, ey := entX(e), entY(e)
			if math.IsNaN(ex) || math.IsInf(ex, 0) || math.IsNaN(ey) || math.IsInf(ey, 0) {
				continue
			}
			minGX = min(minGX, ex)
			minGY = min(minGY, ey)
			maxGX = max(maxGX, ex)
			maxGY = max(maxGY, ey)
		}
		if !math.IsInf(minGX, 1) && !math.IsInf(minGY, 1) {
			const maxGridLines = 128
			gx0, gx1 := math.Floor(minGX)-1.5, math.Ceil(maxGX)+1.5
			gy0, gy1 := math.Floor(minGY)-1.5, math.Ceil(maxGY)+1.5
			spanX, spanY := gx1-gx0, gy1-gy0
			c00, c10 := project(gx0, gy0, 0), project(gx1, gy0, 0)
			c01, c11 := project(gx0, gy1, 0), project(gx1, gy1, 0)
			finitePt := func(q pt) bool {
				return !math.IsNaN(q.X) && !math.IsInf(q.X, 0) && !math.IsNaN(q.Y) && !math.IsInf(q.Y, 0)
			}
			if !math.IsNaN(spanX) && !math.IsInf(spanX, 0) && !math.IsNaN(spanY) && !math.IsInf(spanY, 0) &&
				finitePt(c00) && finitePt(c10) && finitePt(c01) && finitePt(c11) {
				stepX := max(1.0, math.Ceil(spanX/maxGridLines))
				stepY := max(1.0, math.Ceil(spanY/maxGridLines))
				var prevX float64
				for i := 0; i <= maxGridLines; i++ {
					x := gx0 + float64(i)*stepX
					if math.IsNaN(x) || x > gx1+1e-9 || (i > 0 && x == prevX) {
						break
					}
					prevX = x
					p0, p1 := project(x, gy0, 0), project(x, gy1, 0)
					if !finitePt(p0) || !finitePt(p1) {
						continue
					}
					vc.Items = append(vc.Items, VectorItem{
						Kind:     "polyline",
						Class:    "iso-grid",
						Points:   []pt{p0, p1},
						Fill:     "none",
						Stroke:   p.GridStroke,
						StrokeW:  0.85,
						StrokeOp: 0.48,
					})
				}
				var prevY float64
				for i := 0; i <= maxGridLines; i++ {
					y := gy0 + float64(i)*stepY
					if math.IsNaN(y) || y > gy1+1e-9 || (i > 0 && y == prevY) {
						break
					}
					prevY = y
					p0, p1 := project(gx0, y, 0), project(gx1, y, 0)
					if !finitePt(p0) || !finitePt(p1) {
						continue
					}
					vc.Items = append(vc.Items, VectorItem{
						Kind:     "polyline",
						Class:    "iso-grid",
						Points:   []pt{p0, p1},
						Fill:     "none",
						Stroke:   p.GridStroke,
						StrokeW:  0.85,
						StrokeOp: 0.48,
					})
				}
			}
		}
	}

	// 1. Zones on ground plane (z = 0) with rounded corners & affine isometric title.
	zones := computeZoneBounds(scene.Zones, entityByID)
	for _, zb := range zones {
		corners := []pt{
			project(zb.MinX, zb.MinY, 0),
			project(zb.MaxX, zb.MinY, 0),
			project(zb.MaxX, zb.MaxY, 0),
			project(zb.MinX, zb.MaxY, 0),
		}
		add(VectorItem{
			Kind:         "polygon",
			Class:        "iso-zone-fill",
			GroupKind:    "zone",
			GroupID:      zb.Zone.ID,
			Points:       corners,
			CornerRadius: 12,
			Fill:         p.ZoneFill,
			SVGFill:      "url(#iso-zone-grad)",
			FillOp:       0.72,
			Stroke:       p.ZoneStroke,
			StrokeW:      1.5,
			StrokeOp:     0.62,
			Dash:         []float64{6, 5},
		})
		// Affine transform lying flat just outside the open lower-left (+X) ground edge.
		o := project(zb.MinX+0.32, zb.MaxY+0.24, 0)
		// +X unit vector scaled to ~1px text space: (0.8944, 0.4472); +Y: (-0.8944, 0.4472)
		m := [6]float64{0.894, 0.447, -0.894, 0.447, o.X, o.Y}
		add(VectorItem{
			Kind:        "text",
			Class:       "iso-zone-label",
			GroupKind:   "zone",
			GroupID:     zb.Zone.ID,
			X:           0,
			Y:           0,
			Text:        strings.ToUpper(zb.Zone.Label),
			Fill:        p.InkMuted,
			FillOp:      1,
			FontSize:    10.5,
			LetterSpace: 1.5,
			Bold:        true,
			Anchor:      "start",
			HasMatrix:   true,
			MatrixVals:  m,
			Transform:   fmt.Sprintf("matrix(%.3f %.3f %.3f %.3f %.1f %.1f)", m[0], m[1], m[2], m[3], m[4], m[5]),
		})
	}

	// 2. Ground links with soft curved elbows, subtle halo casing, and arrowheads.
	routed := routeLinks(scene.Links, entityByID)
	var linkLabels []VectorItem
	for i, l := range scene.Links {
		pts := routed[i]
		if len(pts) < 2 {
			continue
		}
		stroke := p.LinkSync
		cls := "iso-link iso-link-sync"
		var dash []float64
		if l.Style == "async" {
			stroke = p.LinkAsync
			cls = "iso-link iso-link-async"
			dash = []float64{6.5, 4.5}
		}
		// Subtle warm casing under link so it reads cleanly across zone borders and grid lines.
		add(VectorItem{
			Kind:         "polyline",
			Class:        "iso-link-casing",
			GroupKind:    "link",
			GroupID:      l.ID,
			Points:       pts,
			CornerRadius: 12,
			Fill:         "none",
			Stroke:       p.CanvasBg,
			StrokeW:      5.2,
			StrokeOp:     0.82,
		})
		add(VectorItem{
			Kind:         "polyline",
			ID:           "link-" + l.ID,
			Class:        cls,
			GroupKind:    "link",
			GroupID:      l.ID,
			AriaLabel:    fmt.Sprintf("%s to %s (%s)", l.From, l.To, l.Protocol),
			Points:       pts,
			CornerRadius: 12,
			Fill:         "none",
			Stroke:       stroke,
			StrokeW:      2.2,
			StrokeOp:     0.92,
			Dash:         dash,
		})

		arrow := arrowheadPolygon(pts[len(pts)-2], pts[len(pts)-1], 9.5, 5.2)
		add(VectorItem{
			Kind:         "polygon",
			Class:        "iso-arrowhead iso-arrowhead-" + l.Style,
			GroupKind:    "link",
			GroupID:      l.ID,
			Points:       arrow,
			CornerRadius: 1.0,
			Fill:         stroke,
			FillOp:       0.95,
		})

		if strings.TrimSpace(l.Protocol) != "" {
			mid := longestSegmentMidpoint(pts)
			tw := measureTextWidth(ruler, l.Protocol, 10, false)
			pw := tw + 12
			ph := 17.0
			linkLabels = append(linkLabels,
				VectorItem{
					Kind:      "rect",
					Class:     "iso-pill-bg",
					GroupKind: "link",
					GroupID:   l.ID,
					X:         mid.X - pw/2,
					Y:         mid.Y - ph/2 - 1,
					W:         pw,
					H:         ph,
					Radius:    5.5,
					Fill:      p.PillBg,
					SVGFilter: "url(#iso-pill-shadow)",
					FillOp:    0.98,
					Stroke:    p.PillBorder,
					StrokeW:   1.0,
					StrokeOp:  0.95,
				},
				VectorItem{
					Kind:      "text",
					Class:     "iso-pill-text",
					GroupKind: "link",
					GroupID:   l.ID,
					X:         mid.X,
					Y:         mid.Y + 3,
					Text:      l.Protocol,
					Fill:      p.Ink,
					FillOp:    1,
					FontSize:  10.0,
					Mono:      true,
					Anchor:    "middle",
				},
			)
		}
	}

	// 3. Entities sorted back-to-front (Painter's Algorithm).
	var overlays []VectorItem
	for _, e := range sortedEntities(scene.Entities) {
		ex, ey := entX(e), entY(e)
		kp, ok := p.EntityKinds[e.Kind]
		if !ok {
			kp = p.EntityKinds["service"]
		}
		hx, hy, hz := entityFootprint(e)

		// Warm double shadow: wide soft ambient shadow + tighter contact shadow.
		drawEntityShadows(add, e, hx, hy, p.Shadow)

		strokeColor := kp.Stroke
		var strokeDash []float64
		if e.Kind == "external" {
			strokeDash = []float64{5, 3.5}
		}
		switch e.Delta {
		case "added":
			strokeColor = p.DeltaAdded
		case "modified":
			strokeColor = p.DeltaMod
			strokeDash = []float64{6, 3.5}
		case "removed":
			strokeColor = p.DeltaRem
			strokeDash = []float64{4, 4}
		case "fault":
			strokeColor = p.DeltaFault
		}

		addBody := func(it VectorItem) {
			it.IsEntityBody = true
			add(it)
		}
		switch e.Kind {
		case "db":
			drawIsoCylinder(addBody, e, hx, hy, hz, kp, strokeColor, strokeDash)
		case "service":
			drawIsoServiceStack(addBody, e, hx, hy, hz, kp, strokeColor, strokeDash)
		case "client":
			drawIsoClient(addBody, e, hx, hy, hz, kp, strokeColor, strokeDash)
		case "lb":
			drawIsoLB(addBody, e, hx, hy, hz, kp, strokeColor, strokeDash)
		case "cache":
			drawIsoCache(addBody, e, hx, hy, hz, kp, strokeColor, strokeDash)
		case "queue":
			drawIsoQueue(addBody, e, hx, hy, hz, kp, strokeColor, strokeDash)
		default:
			drawIsoExternal(addBody, e, hx, hy, hz, kp, strokeColor, strokeDash)
		}

		// Entity label pill with real 12x12 mini vector icon + optional sublabel + subtle elevation shadow.
		labelText := e.Label
		if e.Replicas > 1 && !hasReplicaSuffix(labelText) {
			labelText = fmt.Sprintf("%s (x%d)", e.Label, e.Replicas)
		}
		if glyph := deltaGlyph(e.Delta); glyph != "" {
			labelText = glyph + " " + labelText
		}
		subText := strings.TrimSpace(e.Sublabel)
		frontBottom := project(ex+hx, ey+hy, 0)
		lblY := frontBottom.Y + 18
		tw := measureTextWidth(ruler, labelText, 12, true)
		subW := 0.0
		if subText != "" {
			subW = measureTextWidth(ruler, subText, 10, false)
		}
		contentW := max(tw, subW)
		iconSpace := 18.0
		pw := contentW + 14 + iconSpace
		ph := 22.0
		if subText != "" {
			ph = 34.0
		}
		pillLeft := frontBottom.X - pw/2
		pillTop := lblY - 15.0
		textCX := pillLeft + iconSpace + 5 + contentW/2
		overlays = append(overlays,
			VectorItem{
				Kind:      "rect",
				Class:     "iso-label-bg",
				GroupKind: "entity",
				GroupID:   e.ID,
				X:         pillLeft,
				Y:         pillTop,
				W:         pw,
				H:         ph,
				Radius:    7,
				Fill:      p.PillBg,
				SVGFilter: "url(#iso-pill-shadow)",
				FillOp:    0.98,
				Stroke:    p.PillBorder,
				StrokeW:   1.0,
				StrokeOp:  0.9,
			},
		)
		overlays = append(overlays, miniKindIcon(e.Kind, e.ID, pillLeft+11.5, pillTop+ph/2, strokeColor, kp.Right)...)
		overlays = append(overlays,
			VectorItem{
				Kind:      "text",
				Class:     "iso-label-text",
				GroupKind: "entity",
				GroupID:   e.ID,
				X:         textCX,
				Y:         lblY,
				Text:      labelText,
				Fill:      p.Ink,
				FillOp:    1,
				FontSize:  12,
				Bold:      true,
				Anchor:    "middle",
				Strike:    e.Delta == "removed",
			},
		)
		if subText != "" {
			overlays = append(overlays, VectorItem{
				Kind:      "text",
				Class:     "iso-sublabel-text",
				GroupKind: "entity",
				GroupID:   e.ID,
				X:         textCX,
				Y:         lblY + 12.5,
				Text:      subText,
				Fill:      p.InkMuted,
				FillOp:    1,
				FontSize:  9.5,
				Anchor:    "middle",
			})
		}

		// Delta corner badge on top of entity with crisp ring.
		hasDeltaBadge := false
		deltaBadgeTopY := 0.0
		if glyph := deltaGlyph(e.Delta); glyph != "" {
			hasDeltaBadge = true
			badgePos := project(ex-hx*0.62, ey-hy*0.62, hz+0.18)
			deltaBadgeTopY = badgePos.Y - 10.5
			badgeFill := deltaColor(p, e.Delta)
			overlays = append(overlays,
				VectorItem{
					Kind:      "ellipse",
					Class:     "iso-delta-badge iso-delta-" + e.Delta,
					GroupKind: "entity",
					GroupID:   e.ID,
					CX:        badgePos.X,
					CY:        badgePos.Y,
					RX:        10.5,
					RY:        10.5,
					Fill:      badgeFill,
					SVGFilter: "url(#iso-pill-shadow)",
					FillOp:    1,
					Stroke:    p.CanvasBg,
					StrokeW:   2.0,
					StrokeOp:  1,
				},
				VectorItem{
					Kind:      "text",
					Class:     "iso-delta-glyph",
					GroupKind: "entity",
					GroupID:   e.ID,
					X:         badgePos.X,
					Y:         badgePos.Y + 4,
					Text:      glyph,
					Fill:      "#FFFFFF",
					FillOp:    1,
					FontSize:  12,
					Bold:      true,
					Anchor:    "middle",
				},
			)
		}

		// Floating status/metric badge above the top face, avoiding collision with any delta corner badge.
		if e.Badge != nil && strings.TrimSpace(e.Badge.Text) != "" {
			bText := strings.TrimSpace(e.Badge.Text)
			bTone := strings.ToLower(strings.TrimSpace(e.Badge.Tone))
			if bTone == "" {
				bTone = "neutral"
			}
			bBg, bBorder, bInk := badgeLightColors(bTone)
			bW := max(measureTextWidth(ruler, bText, 10, true), measureMonoWidth(ruler, bText, 10)) + 14
			bH := 16.5
			topAnchor := project(ex, ey, hz)
			bBottomY := topAnchor.Y - 13.0
			if e.Kind == "client" || e.Kind == "queue" {
				bBottomY = topAnchor.Y - 18.0
			}
			if hasDeltaBadge {
				bBottomY = min(bBottomY, deltaBadgeTopY-4.5)
			}
			bTopY := bBottomY - bH
			overlays = append(overlays,
				VectorItem{
					Kind:      "rect",
					Class:     "iso-badge-bg iso-badge-tone-" + bTone,
					GroupKind: "entity",
					GroupID:   e.ID,
					X:         topAnchor.X - bW/2,
					Y:         bTopY,
					W:         bW,
					H:         bH,
					Radius:    8.25,
					Fill:      bBg,
					SVGFilter: "url(#iso-pill-shadow)",
					FillOp:    0.98,
					Stroke:    bBorder,
					StrokeW:   1.1,
					StrokeOp:  0.95,
				},
				VectorItem{
					Kind:      "text",
					Class:     "iso-badge-text iso-badge-tone-" + bTone,
					GroupKind: "entity",
					GroupID:   e.ID,
					X:         topAnchor.X,
					Y:         bTopY + 11.7,
					Text:      bText,
					Fill:      bInk,
					FillOp:    1,
					FontSize:  9.5,
					Bold:      true,
					Mono:      true,
					Anchor:    "middle",
				},
			)
		}
	}

	// 4. Add link protocol pills and entity labels on top layer so nothing occludes text.
	for _, it := range linkLabels {
		add(it)
	}
	for _, it := range overlays {
		add(it)
	}

	if math.IsInf(vc.ViewBox.MinX, 1) ||
		math.IsInf(vc.ViewBox.MaxX-vc.ViewBox.MinX, 0) ||
		math.IsInf(vc.ViewBox.MaxY-vc.ViewBox.MinY, 0) {
		vc.ViewBox = rect{MinX: -120, MinY: -80, MaxX: 120, MaxY: 80}
	} else {
		pad := 36.0
		vc.ViewBox.MinX -= pad
		vc.ViewBox.MinY -= pad
		vc.ViewBox.MaxX += pad
		vc.ViewBox.MaxY += pad
	}

	return vc
}

func drawEntityShadows(add func(VectorItem), e Entity, hx, hy float64, shadowHex string) {
	ex, ey := entX(e), entY(e)
	if e.Kind == "db" {
		amb := project(ex+0.07, ey+0.11, 0)
		add(VectorItem{
			Kind:      "ellipse",
			Class:     "iso-shadow iso-shadow-ambient",
			GroupKind: "entity",
			GroupID:   e.ID,
			CX:        amb.X,
			CY:        amb.Y + 4,
			RX:        hx * tileW * 0.72,
			RY:        hy * tileH * 0.64,
			Fill:      shadowHex,
			SVGFilter: "url(#iso-shadow-md)",
			FillOp:    0.18,
		})
		con := project(ex+0.02, ey+0.03, 0)
		add(VectorItem{
			Kind:      "ellipse",
			Class:     "iso-shadow iso-shadow-contact",
			GroupKind: "entity",
			GroupID:   e.ID,
			CX:        con.X,
			CY:        con.Y + 1.5,
			RX:        hx * tileW * 0.60,
			RY:        hy * tileH * 0.54,
			Fill:      shadowHex,
			SVGFilter: "url(#iso-shadow-sm)",
			FillOp:    0.20,
		})
		return
	}
	shOffX, shOffY := 0.09, 0.12
	ambPts := []pt{
		project(ex-hx+shOffX, ey-hy+shOffY, 0),
		project(ex+hx+shOffX, ey-hy+shOffY, 0),
		project(ex+hx+shOffX, ey+hy+shOffY, 0),
		project(ex-hx+shOffX, ey+hy+shOffY, 0),
	}
	add(VectorItem{
		Kind:         "polygon",
		Class:        "iso-shadow iso-shadow-ambient",
		GroupKind:    "entity",
		GroupID:      e.ID,
		Points:       ambPts,
		CornerRadius: 6,
		Fill:         shadowHex,
		SVGFilter:    "url(#iso-shadow-md)",
		FillOp:       0.17,
	})
	conOffX, conOffY := 0.03, 0.04
	conPts := []pt{
		project(ex-hx+conOffX, ey-hy+conOffY, 0),
		project(ex+hx+conOffX, ey-hy+conOffY, 0),
		project(ex+hx+conOffX, ey+hy+conOffY, 0),
		project(ex-hx+conOffX, ey+hy+conOffY, 0),
	}
	add(VectorItem{
		Kind:         "polygon",
		Class:        "iso-shadow iso-shadow-contact",
		GroupKind:    "entity",
		GroupID:      e.ID,
		Points:       conPts,
		CornerRadius: 4,
		Fill:         shadowHex,
		SVGFilter:    "url(#iso-shadow-sm)",
		FillOp:       0.18,
	})
}

func drawIsoBox(add func(VectorItem), e Entity, hx, hy, z0, z1 float64, kp KindPalette, stroke string, dash []float64, kind string, cornerR float64, useGradients bool) {
	ex, ey := entX(e), entY(e)
	tN := project(ex-hx, ey-hy, z1)
	tE := project(ex+hx, ey-hy, z1)
	tS := project(ex+hx, ey+hy, z1)
	tW := project(ex-hx, ey+hy, z1)

	bE := project(ex+hx, ey-hy, z0)
	bS := project(ex+hx, ey+hy, z0)
	bW := project(ex-hx, ey+hy, z0)

	topGrad, leftGrad, rightGrad := "", "", ""
	if useGradients {
		topGrad = fmt.Sprintf("url(#iso-%s-top)", kind)
		leftGrad = fmt.Sprintf("url(#iso-%s-left)", kind)
		rightGrad = fmt.Sprintf("url(#iso-%s-right)", kind)
	}

	// Left face (facing +Y / southwest).
	add(VectorItem{
		Kind:         "polygon",
		Class:        "iso-face-left iso-kind-" + kind,
		GroupKind:    "entity",
		GroupID:      e.ID,
		Points:       []pt{tW, tS, bS, bW},
		CornerRadius: cornerR * 0.65,
		Fill:         kp.Left,
		SVGFill:      leftGrad,
		FillOp:       1,
		Stroke:       stroke,
		StrokeW:      1.75,
		StrokeOp:     1,
		Dash:         dash,
	})
	// Right face (facing +X / southeast).
	add(VectorItem{
		Kind:         "polygon",
		Class:        "iso-face-right iso-kind-" + kind,
		GroupKind:    "entity",
		GroupID:      e.ID,
		Points:       []pt{tS, tE, bE, bS},
		CornerRadius: cornerR * 0.65,
		Fill:         kp.Right,
		SVGFill:      rightGrad,
		FillOp:       1,
		Stroke:       stroke,
		StrokeW:      1.75,
		StrokeOp:     1,
		Dash:         dash,
	})
	// Top face with soft directional sheen gradient.
	add(VectorItem{
		Kind:         "polygon",
		Class:        "iso-face-top iso-kind-" + kind,
		GroupKind:    "entity",
		GroupID:      e.ID,
		AriaLabel:    e.Label,
		Points:       []pt{tN, tE, tS, tW},
		CornerRadius: cornerR,
		Fill:         kp.Top,
		SVGFill:      topGrad,
		FillOp:       1,
		Stroke:       stroke,
		StrokeW:      1.75,
		StrokeOp:     1,
		Dash:         dash,
	})
	// Specular white rim highlight along the front-top edges.
	if len(dash) == 0 {
		rimW := pt{X: tW.X + (tS.X-tW.X)*0.11, Y: tW.Y + (tS.Y-tW.Y)*0.11 - 1.1}
		rimS := pt{X: tS.X, Y: tS.Y - 1.4}
		rimE := pt{X: tE.X + (tS.X-tE.X)*0.11, Y: tE.Y + (tS.Y-tE.Y)*0.11 - 1.1}
		add(VectorItem{
			Kind:         "polyline",
			Class:        "iso-rim-highlight",
			GroupKind:    "entity",
			GroupID:      e.ID,
			Points:       []pt{rimW, rimS, rimE},
			CornerRadius: cornerR * 0.7,
			Fill:         "none",
			Stroke:       "#FFFFFF",
			StrokeW:      1.35,
			StrokeOp:     0.78,
		})
	}
}

func drawIsoServiceStack(add func(VectorItem), e Entity, hx, hy, hz float64, kp KindPalette, stroke string, dash []float64) {
	ex, ey := entX(e), entY(e)
	layers := min(max(e.Replicas, 1), 3)
	drawFrontServerDetails := func(zBot, zTop float64) {
		zMid := (zBot + zTop) / 2.0
		// Recessed dual rack vent slots on southwest face.
		v1 := project(ex-hx*0.64, ey+hy, zMid+0.03)
		v2 := project(ex+hx*0.24, ey+hy, zMid+0.03)
		add(VectorItem{
			Kind:      "polyline",
			Class:     "iso-detail-stroke",
			GroupKind: "entity",
			GroupID:   e.ID,
			Points:    []pt{v1, v2},
			Fill:      "none",
			Stroke:    stroke,
			StrokeW:   1.3,
			StrokeOp:  0.42,
		})
		v3 := project(ex-hx*0.64, ey+hy, zMid-0.05)
		v4 := project(ex+hx*0.10, ey+hy, zMid-0.05)
		add(VectorItem{
			Kind:      "polyline",
			Class:     "iso-detail-stroke",
			GroupKind: "entity",
			GroupID:   e.ID,
			Points:    []pt{v3, v4},
			Fill:      "none",
			Stroke:    stroke,
			StrokeW:   1.0,
			StrokeOp:  0.28,
		})
		// Status LED pair (green power + blue activity) on right side of face.
		led := project(ex+hx*0.68, ey+hy, zMid)
		ledFill := "#16A34A"
		if e.Delta == "fault" {
			ledFill = "#DC2626"
		}
		add(VectorItem{
			Kind:      "ellipse",
			Class:     "iso-led",
			GroupKind: "entity",
			GroupID:   e.ID,
			CX:        led.X,
			CY:        led.Y,
			RX:        2.2,
			RY:        2.2,
			Fill:      ledFill,
			FillOp:    0.95,
		})
		led2 := project(ex+hx*0.48, ey+hy, zMid)
		add(VectorItem{
			Kind:      "ellipse",
			Class:     "iso-led",
			GroupKind: "entity",
			GroupID:   e.ID,
			CX:        led2.X,
			CY:        led2.Y,
			RX:        1.5,
			RY:        1.5,
			Fill:      "#0284C7",
			FillOp:    0.75,
		})
	}

	if layers == 1 {
		drawIsoBox(add, e, hx, hy, 0, hz, kp, stroke, dash, "service", 3.5, true)
		drawFrontServerDetails(0.14, hz*0.54)
		drawFrontServerDetails(hz*0.54, hz-0.06)
		return
	}
	sliceH := 0.27
	gap := 0.045
	z := 0.0
	for i := 0; i < layers; i++ {
		zTop := z + sliceH
		if i == layers-1 {
			zTop = hz
		}
		// Subtle dark seam shadow between blades.
		if i > 0 {
			seam := []pt{
				project(ex-hx*0.95, ey+hy*0.95, z-gap*0.4),
				project(ex+hx*0.95, ey+hy*0.95, z-gap*0.4),
				project(ex+hx*0.95, ey-hy*0.95, z-gap*0.4),
			}
			add(VectorItem{
				Kind:      "polyline",
				Class:     "iso-seam",
				GroupKind: "entity",
				GroupID:   e.ID,
				Points:    seam,
				Fill:      "none",
				Stroke:    "#1F2937",
				StrokeW:   1.8,
				StrokeOp:  0.22,
			})
		}
		drawIsoBox(add, e, hx, hy, z, zTop, kp, stroke, dash, "service", 3.0, true)
		drawFrontServerDetails(z, zTop)
		z = zTop + gap
	}
}

func drawIsoCylinder(add func(VectorItem), e Entity, hx, hy, hz float64, kp KindPalette, stroke string, dash []float64) {
	ex, ey := entX(e), entY(e)
	rx := hx * tileW * 0.62
	ry := hy * tileH * 0.56
	topC := project(ex, ey, hz)
	botC := project(ex, ey, 0.06)

	body := make([]pt, 0, 22)
	body = append(body, pt{X: topC.X - rx, Y: topC.Y})
	for i := 0; i <= 18; i++ {
		ang := math.Pi - math.Pi*float64(i)/18.0
		body = append(body, pt{
			X: botC.X + rx*math.Cos(ang),
			Y: botC.Y + ry*math.Sin(ang),
		})
	}
	body = append(body, pt{X: topC.X + rx, Y: topC.Y})

	add(VectorItem{
		Kind:      "polygon",
		Class:     "iso-face-left iso-kind-db",
		GroupKind: "entity",
		GroupID:   e.ID,
		Points:    body,
		Fill:      kp.Left,
		SVGFill:   "url(#iso-db-side)",
		FillOp:    1,
		Stroke:    stroke,
		StrokeW:   1.85,
		StrokeOp:  1,
		Dash:      dash,
	})
	// Subtle specular sheen overlay strip on left side of cylinder.
	sheenX := topC.X - rx*0.36
	add(VectorItem{
		Kind:      "polyline",
		Class:     "iso-rim-highlight",
		GroupKind: "entity",
		GroupID:   e.ID,
		Points:    []pt{{X: sheenX, Y: topC.Y + ry*0.95}, {X: sheenX, Y: botC.Y + ry*0.72}},
		Fill:      "none",
		Stroke:    "#FFFFFF",
		StrokeW:   5.0,
		StrokeOp:  0.22,
	})
	// Two curved storage platter rings.
	for _, frac := range []float64{0.34, 0.67} {
		midC := project(ex, ey, hz*frac)
		ring := make([]pt, 0, 19)
		for i := 0; i <= 18; i++ {
			ang := math.Pi - math.Pi*float64(i)/18.0
			ring = append(ring, pt{
				X: midC.X + rx*math.Cos(ang),
				Y: midC.Y + ry*math.Sin(ang),
			})
		}
		add(VectorItem{
			Kind:      "polyline",
			Class:     "iso-accent-stroke",
			GroupKind: "entity",
			GroupID:   e.ID,
			Points:    ring,
			Fill:      "none",
			Stroke:    stroke,
			StrokeW:   1.1,
			StrokeOp:  0.34,
		})
	}
	// Elliptical top cap with radial sheen gradient.
	add(VectorItem{
		Kind:      "ellipse",
		Class:     "iso-face-top iso-kind-db",
		GroupKind: "entity",
		GroupID:   e.ID,
		AriaLabel: e.Label,
		CX:        topC.X,
		CY:        topC.Y,
		RX:        rx,
		RY:        ry,
		Fill:      kp.Top,
		SVGFill:   "url(#iso-db-top)",
		FillOp:    1,
		Stroke:    stroke,
		StrokeW:   1.85,
		StrokeOp:  1,
		Dash:      dash,
	})
	// Specular white inner rim arc on the front edge of the cap.
	if len(dash) == 0 {
		arc := make([]pt, 0, 13)
		for i := 1; i <= 13; i++ {
			ang := math.Pi * float64(i) / 14.0
			arc = append(arc, pt{
				X: topC.X + (rx-3.2)*math.Cos(ang),
				Y: topC.Y + (ry-2.2)*math.Sin(ang),
			})
		}
		add(VectorItem{
			Kind:      "polyline",
			Class:     "iso-rim-highlight",
			GroupKind: "entity",
			GroupID:   e.ID,
			Points:    arc,
			Fill:      "none",
			Stroke:    "#FFFFFF",
			StrokeW:   1.6,
			StrokeOp:  0.80,
		})
	}
}

func drawIsoClient(add func(VectorItem), e Entity, hx, hy, hz float64, kp KindPalette, stroke string, dash []float64) {
	ex, ey := entX(e), entY(e)
	// Studio rounded pedestal slab.
	slabKP := KindPalette{Top: "#EFEAE2", Left: "#DDD5C9", Right: "#CBC2B4", Stroke: stroke}
	drawIsoBox(add, e, hx*1.12, hy*1.12, 0, 0.14, slabKP, stroke, dash, "client", 5.0, false)

	// Laptop aluminum base deck on top of slab.
	deckKP := KindPalette{Top: "#FBF8F3", Left: "#E3DCD2", Right: "#D1C8BC", Stroke: stroke}
	drawIsoBox(add, e, hx*0.86, hy*0.78, 0.14, 0.24, deckKP, stroke, dash, "client", 2.8, false)

	// Keyboard key rows + trackpad on deck top.
	for _, fy := range []float64{-0.36, -0.10, 0.16} {
		k1 := project(ex-hx*0.58, ey+hy*fy, 0.25)
		k2 := project(ex+hx*0.58, ey+hy*fy, 0.25)
		add(VectorItem{
			Kind:      "polyline",
			Class:     "iso-detail-stroke",
			GroupKind: "entity",
			GroupID:   e.ID,
			Points:    []pt{k1, k2},
			Fill:      "none",
			Stroke:    "#9B9388",
			StrokeW:   1.3,
			StrokeOp:  0.65,
			Dash:      []float64{3.2, 2.0},
		})
	}
	// Recessed trackpad.
	add(VectorItem{
		Kind:         "polygon",
		Class:        "iso-detail-stroke",
		GroupKind:    "entity",
		GroupID:      e.ID,
		CornerRadius: 1.2,
		Points: []pt{
			project(ex-hx*0.22, ey+hy*0.36, 0.25),
			project(ex+hx*0.22, ey+hy*0.36, 0.25),
			project(ex+hx*0.22, ey+hy*0.64, 0.25),
			project(ex-hx*0.22, ey+hy*0.64, 0.25),
		},
		Fill:     "#EDE7DE",
		FillOp:   0.9,
		Stroke:   "#A39B90",
		StrokeW:  0.85,
		StrokeOp: 0.75,
	})

	// Upright dark anodized bezel along back edge (-Y).
	yBack := ey - hy*0.74
	b1 := project(ex-hx*0.86, yBack, 0.24)
	b2 := project(ex+hx*0.86, yBack, 0.24)
	b3 := project(ex+hx*0.86, yBack, hz+0.14)
	b4 := project(ex-hx*0.86, yBack, hz+0.14)
	add(VectorItem{
		Kind:         "polygon",
		Class:        "iso-client-bezel",
		GroupKind:    "entity",
		GroupID:      e.ID,
		AriaLabel:    e.Label,
		CornerRadius: 3.0,
		Points:       []pt{b1, b2, b3, b4},
		Fill:         "#35312D",
		FillOp:       1,
		Stroke:       stroke,
		StrokeW:      1.75,
		StrokeOp:     1,
		Dash:         dash,
	})

	// Bright inner browser viewport with soft diagonal glare in SVG.
	s1 := project(ex-hx*0.74, yBack, 0.34)
	s2 := project(ex+hx*0.74, yBack, 0.34)
	s3 := project(ex+hx*0.74, yBack, hz+0.04)
	s4 := project(ex-hx*0.74, yBack, hz+0.04)
	add(VectorItem{
		Kind:         "polygon",
		Class:        "iso-client-screen",
		GroupKind:    "entity",
		GroupID:      e.ID,
		CornerRadius: 1.5,
		Points:       []pt{s1, s2, s3, s4},
		Fill:         "#FFFDF9",
		SVGFill:      "url(#iso-screen-grad)",
		FillOp:       1,
	})

	// Traffic-light dots.
	for i, c := range []string{"#E5534B", "#EFB041", "#5BB25D"} {
		dot := project(ex-hx*0.58+float64(i)*0.11, yBack, hz-0.08)
		add(VectorItem{
			Kind:      "ellipse",
			Class:     "iso-browser-dot",
			GroupKind: "entity",
			GroupID:   e.ID,
			CX:        dot.X,
			CY:        dot.Y,
			RX:        1.5,
			RY:        1.5,
			Fill:      c,
			FillOp:    1,
		})
	}
	// Hero card block inside mini browser.
	add(VectorItem{
		Kind:      "polygon",
		Class:     "iso-browser-hero",
		GroupKind: "entity",
		GroupID:   e.ID,
		Points: []pt{
			project(ex-hx*0.58, yBack, hz-0.46),
			project(ex+hx*0.58, yBack, hz-0.46),
			project(ex+hx*0.58, yBack, hz-0.21),
			project(ex-hx*0.58, yBack, hz-0.21),
		},
		Fill:    "#F6D59B",
		SVGFill: "url(#iso-client-hero)",
		FillOp:  0.95,
	})
	// Content skeleton lines.
	for _, dz := range []float64{0.56, 0.67} {
		endX := ex + hx*0.42
		if dz > 0.6 {
			endX = ex + hx*0.22
		}
		add(VectorItem{
			Kind:      "polyline",
			Class:     "iso-detail-stroke",
			GroupKind: "entity",
			GroupID:   e.ID,
			Points:    []pt{project(ex-hx*0.58, yBack, hz-dz), project(endX, yBack, hz-dz)},
			Fill:      "none",
			Stroke:    "#C6BEB2",
			StrokeW:   2.0,
			StrokeOp:  0.9,
		})
	}
	// Diagonal screen glass glare.
	add(VectorItem{
		Kind:      "polygon",
		Class:     "iso-screen-glare",
		GroupKind: "entity",
		GroupID:   e.ID,
		Points: []pt{
			project(ex-hx*0.74, yBack, 0.34),
			project(ex-hx*0.05, yBack, 0.34),
			project(ex+hx*0.45, yBack, hz+0.04),
			project(ex-hx*0.22, yBack, hz+0.04),
		},
		Fill:   "#FFFFFF",
		FillOp: 0.24,
	})
}

func drawIsoLB(add func(VectorItem), e Entity, hx, hy, hz float64, kp KindPalette, stroke string, dash []float64) {
	ex, ey := entX(e), entY(e)
	drawIsoBox(add, e, hx, hy, 0, hz, kp, stroke, dash, "lb", 4.0, true)

	// Y-split routing chevrons on top face.
	c := project(ex-0.02, ey, hz)
	l := project(ex-hx*0.62, ey, hz)
	r1 := project(ex+hx*0.56, ey-hy*0.44, hz)
	r2 := project(ex+hx*0.56, ey+hy*0.44, hz)
	add(VectorItem{
		Kind:         "polyline",
		Class:        "iso-accent-stroke",
		GroupKind:    "entity",
		GroupID:      e.ID,
		CornerRadius: 2.0,
		Points:       []pt{l, c, r1},
		Fill:         "none",
		Stroke:       stroke,
		StrokeW:      1.75,
		StrokeOp:     0.85,
	})
	add(VectorItem{
		Kind:      "polyline",
		Class:     "iso-accent-stroke",
		GroupKind: "entity",
		GroupID:   e.ID,
		Points:    []pt{c, r2},
		Fill:      "none",
		Stroke:    stroke,
		StrokeW:   1.75,
		StrokeOp:  0.85,
	})
	for _, tip := range []pt{r1, r2} {
		add(VectorItem{
			Kind:      "polygon",
			Class:     "iso-accent-fill",
			GroupKind: "entity",
			GroupID:   e.ID,
			Points:    arrowheadPolygon(c, tip, 5.4, 3.0),
			Fill:      stroke,
			FillOp:    0.88,
		})
	}
	// Front status LEDs.
	for i, fx := range []float64{-0.26, 0.06, 0.38} {
		led := project(ex+hx*fx, ey+hy, hz*0.46)
		col := "#2563EB"
		if i == 0 {
			col = "#16A34A"
		}
		add(VectorItem{
			Kind:      "ellipse",
			Class:     "iso-led",
			GroupKind: "entity",
			GroupID:   e.ID,
			CX:        led.X,
			CY:        led.Y,
			RX:        2.2,
			RY:        2.2,
			Fill:      col,
			FillOp:    0.92,
		})
	}
}

func drawIsoCache(add func(VectorItem), e Entity, hx, hy, hz float64, kp KindPalette, stroke string, dash []float64) {
	ex, ey := entX(e), entY(e)
	drawIsoBox(add, e, hx, hy, 0, hz, kp, stroke, dash, "cache", 4.0, true)
	// Corner memory-module pin ticks on top face.
	for _, f := range []float64{-0.35, 0.0, 0.35} {
		add(VectorItem{
			Kind:      "polyline",
			Class:     "iso-detail-stroke",
			GroupKind: "entity",
			GroupID:   e.ID,
			Points:    []pt{project(ex+hx*f, ey-hy*0.72, hz), project(ex+hx*f, ey+hy*0.72, hz)},
			Fill:      "none",
			Stroke:    stroke,
			StrokeW:   1.0,
			StrokeOp:  0.28,
		})
	}
	// Recessed beveled chip socket in center.
	add(VectorItem{
		Kind:         "polygon",
		Class:        "iso-accent-stroke",
		GroupKind:    "entity",
		GroupID:      e.ID,
		CornerRadius: 2.2,
		Points: []pt{
			project(ex, ey-hy*0.54, hz),
			project(ex+hx*0.54, ey, hz),
			project(ex, ey+hy*0.54, hz),
			project(ex-hx*0.54, ey, hz),
		},
		Fill:     "#FFFFFF",
		FillOp:   0.52,
		Stroke:   stroke,
		StrokeW:  1.4,
		StrokeOp: 0.78,
	})
	// Inner metallic die core.
	center := project(ex, ey, hz)
	add(VectorItem{
		Kind:      "ellipse",
		Class:     "iso-accent-fill",
		GroupKind: "entity",
		GroupID:   e.ID,
		CX:        center.X,
		CY:        center.Y,
		RX:        4.2,
		RY:        2.6,
		Fill:      stroke,
		FillOp:    0.72,
	})
	add(VectorItem{
		Kind:      "ellipse",
		Class:     "iso-rim-highlight",
		GroupKind: "entity",
		GroupID:   e.ID,
		CX:        center.X - 1.0,
		CY:        center.Y - 0.6,
		RX:        1.6,
		RY:        0.9,
		Fill:      "#FFFFFF",
		FillOp:    0.65,
	})
}

func drawIsoQueue(add func(VectorItem), e Entity, hx, hy, hz float64, kp KindPalette, stroke string, dash []float64) {
	ex, ey := entX(e), entY(e)
	drawIsoBox(add, e, hx, hy, 0, hz, kp, stroke, dash, "queue", 4.0, true)

	// Darkened recessed conveyor trough across top face.
	add(VectorItem{
		Kind:         "polygon",
		Class:        "iso-queue-trough",
		GroupKind:    "entity",
		GroupID:      e.ID,
		CornerRadius: 2.0,
		Points: []pt{
			project(ex-hx*0.82, ey-hy*0.66, hz),
			project(ex+hx*0.82, ey-hy*0.66, hz),
			project(ex+hx*0.82, ey+hy*0.66, hz),
			project(ex-hx*0.82, ey+hy*0.66, hz),
		},
		Fill:     "#5C3818",
		FillOp:   0.18,
		Stroke:   stroke,
		StrokeW:  1.0,
		StrokeOp: 0.35,
	})

	// 3 extruded 3D rounded message cards riding inside the channel.
	msgPalettes := []KindPalette{
		{Top: "#FCD34D", Left: "#F59E0B", Right: "#D97706", Stroke: stroke},
		{Top: "#FDBA74", Left: "#F97316", Right: "#EA580C", Stroke: stroke},
		{Top: "#FB923C", Left: "#EA580C", Right: "#C2410C", Stroke: stroke},
	}
	if e.Delta == "fault" {
		msgPalettes = []KindPalette{
			{Top: "#FCA5A5", Left: "#EF4444", Right: "#DC2626", Stroke: stroke},
			{Top: "#F87171", Left: "#DC2626", Right: "#B91C1C", Stroke: stroke},
			{Top: "#EF4444", Left: "#B91C1C", Right: "#991B1B", Stroke: stroke},
		}
	}
	for i, fx := range []float64{-0.52, 0.0, 0.52} {
		me := Entity{ID: e.ID, X: FloatPtr(ex + hx*fx), Y: FloatPtr(ey), Kind: "queue"}
		drawIsoBox(add, me, hx*0.18, hy*0.50, hz, hz+0.14, msgPalettes[i], stroke, nil, "queue-msg", 1.8, false)
	}
}

func drawIsoExternal(add func(VectorItem), e Entity, hx, hy, hz float64, kp KindPalette, stroke string, dash []float64) {
	ex, ey := entX(e), entY(e)
	drawIsoBox(add, e, hx, hy, 0, hz, kp, stroke, dash, "external", 4.0, true)
	c := project(ex, ey, hz)
	// Subtle globe/ring emblem on top face.
	add(VectorItem{
		Kind:      "ellipse",
		Class:     "iso-accent-stroke",
		GroupKind: "entity",
		GroupID:   e.ID,
		CX:        c.X,
		CY:        c.Y,
		RX:        12.0,
		RY:        6.5,
		Fill:      "#FFFFFF",
		FillOp:    0.35,
		Stroke:    stroke,
		StrokeW:   1.3,
		StrokeOp:  0.65,
	})
	add(VectorItem{
		Kind:      "polyline",
		Class:     "iso-accent-stroke",
		GroupKind: "entity",
		GroupID:   e.ID,
		Points:    []pt{project(ex-hx*0.42, ey, hz), project(ex+hx*0.42, ey, hz)},
		Fill:      "none",
		Stroke:    stroke,
		StrokeW:   1.1,
		StrokeOp:  0.50,
	})
	add(VectorItem{
		Kind:      "polyline",
		Class:     "iso-accent-stroke",
		GroupKind: "entity",
		GroupID:   e.ID,
		Points:    []pt{project(ex, ey-hy*0.42, hz), project(ex, ey+hy*0.42, hz)},
		Fill:      "none",
		Stroke:    stroke,
		StrokeW:   1.1,
		StrokeOp:  0.50,
	})
}

// miniKindIcon draws a crisp 10x10 vector glyph inside the entity label pill.
func miniKindIcon(kind, entityID string, cx, cy float64, stroke, accent string) []VectorItem {
	switch kind {
	case "db":
		return []VectorItem{
			{
				Kind: "rect", Class: "iso-icon-fill", GroupKind: "entity", GroupID: entityID,
				X: cx - 4.2, Y: cy - 2.6, W: 8.4, H: 6.0, Radius: 1.5,
				Fill: accent, FillOp: 0.9, Stroke: stroke, StrokeW: 1.0, StrokeOp: 0.9,
			},
			{
				Kind: "ellipse", Class: "iso-icon-fill", GroupKind: "entity", GroupID: entityID,
				CX: cx, CY: cy - 2.6, RX: 4.2, RY: 1.7,
				Fill: "#FFFFFF", FillOp: 0.95, Stroke: stroke, StrokeW: 1.0, StrokeOp: 0.9,
			},
		}
	case "client":
		return []VectorItem{
			{
				Kind: "rect", Class: "iso-icon-fill", GroupKind: "entity", GroupID: entityID,
				X: cx - 4.5, Y: cy - 3.6, W: 9.0, H: 5.8, Radius: 1.3,
				Fill: accent, FillOp: 0.85, Stroke: stroke, StrokeW: 1.0, StrokeOp: 0.9,
			},
			{
				Kind: "polyline", Class: "iso-icon-stroke", GroupKind: "entity", GroupID: entityID,
				Points: []pt{{cx - 3.5, cy + 3.6}, {cx + 3.5, cy + 3.6}},
				Fill:   "none", Stroke: stroke, StrokeW: 1.2, StrokeOp: 0.9,
			},
		}
	case "lb":
		return []VectorItem{
			{
				Kind: "polyline", Class: "iso-icon-stroke", GroupKind: "entity", GroupID: entityID,
				Points: []pt{{cx - 4.2, cy}, {cx - 0.5, cy}, {cx + 3.8, cy - 3.2}},
				Fill:   "none", Stroke: stroke, StrokeW: 1.25, StrokeOp: 0.95,
			},
			{
				Kind: "polyline", Class: "iso-icon-stroke", GroupKind: "entity", GroupID: entityID,
				Points: []pt{{cx - 0.5, cy}, {cx + 3.8, cy + 3.2}},
				Fill:   "none", Stroke: stroke, StrokeW: 1.25, StrokeOp: 0.95,
			},
			{
				Kind: "ellipse", Class: "iso-icon-fill", GroupKind: "entity", GroupID: entityID,
				CX: cx - 0.5, CY: cy, RX: 1.4, RY: 1.4, Fill: accent, FillOp: 1, Stroke: stroke, StrokeW: 0.8, StrokeOp: 0.9,
			},
		}
	case "service":
		return []VectorItem{
			{
				Kind: "rect", Class: "iso-icon-fill", GroupKind: "entity", GroupID: entityID,
				X: cx - 4.2, Y: cy - 3.8, W: 8.4, H: 3.1, Radius: 0.8,
				Fill: accent, FillOp: 0.9, Stroke: stroke, StrokeW: 0.95, StrokeOp: 0.9,
			},
			{
				Kind: "rect", Class: "iso-icon-fill", GroupKind: "entity", GroupID: entityID,
				X: cx - 4.2, Y: cy + 0.7, W: 8.4, H: 3.1, Radius: 0.8,
				Fill: accent, FillOp: 0.9, Stroke: stroke, StrokeW: 0.95, StrokeOp: 0.9,
			},
		}
	case "cache":
		return []VectorItem{
			{
				Kind: "polygon", Class: "iso-icon-fill", GroupKind: "entity", GroupID: entityID,
				Points: []pt{{cx, cy - 4.4}, {cx + 4.4, cy}, {cx, cy + 4.4}, {cx - 4.4, cy}},
				Fill:   accent, FillOp: 0.95, Stroke: stroke, StrokeW: 1.0, StrokeOp: 0.9,
			},
		}
	case "queue":
		return []VectorItem{
			{
				Kind: "rect", Class: "iso-icon-fill", GroupKind: "entity", GroupID: entityID,
				X: cx - 4.2, Y: cy - 3.2, W: 2.2, H: 6.4, Radius: 0.6,
				Fill: accent, FillOp: 0.95, Stroke: stroke, StrokeW: 0.85, StrokeOp: 0.9,
			},
			{
				Kind: "rect", Class: "iso-icon-fill", GroupKind: "entity", GroupID: entityID,
				X: cx - 1.1, Y: cy - 3.2, W: 2.2, H: 6.4, Radius: 0.6,
				Fill: accent, FillOp: 0.95, Stroke: stroke, StrokeW: 0.85, StrokeOp: 0.9,
			},
			{
				Kind: "rect", Class: "iso-icon-fill", GroupKind: "entity", GroupID: entityID,
				X: cx + 2.0, Y: cy - 3.2, W: 2.2, H: 6.4, Radius: 0.6,
				Fill: accent, FillOp: 0.95, Stroke: stroke, StrokeW: 0.85, StrokeOp: 0.9,
			},
		}
	default:
		return []VectorItem{
			{
				Kind: "ellipse", Class: "iso-icon-fill", GroupKind: "entity", GroupID: entityID,
				CX: cx, CY: cy, RX: 4.0, RY: 4.0,
				Fill: accent, FillOp: 0.55, Stroke: stroke, StrokeW: 1.0, StrokeOp: 0.9,
			},
			{
				Kind: "polyline", Class: "iso-icon-stroke", GroupKind: "entity", GroupID: entityID,
				Points: []pt{{cx - 4.0, cy}, {cx + 4.0, cy}},
				Fill:   "none", Stroke: stroke, StrokeW: 0.9, StrokeOp: 0.85,
			},
		}
	}
}

func arrowheadPolygon(from, to pt, length, halfWidth float64) []pt {
	dx := to.X - from.X
	dy := to.Y - from.Y
	dist := math.Hypot(dx, dy)
	if dist < 1e-6 {
		return []pt{to, to, to}
	}
	ux, uy := dx/dist, dy/dist
	px, py := -uy, ux
	base := pt{X: to.X - ux*length, Y: to.Y - uy*length}
	return []pt{
		to,
		{X: base.X + px*halfWidth, Y: base.Y + py*halfWidth},
		{X: base.X - px*halfWidth, Y: base.Y - py*halfWidth},
	}
}

func longestSegmentMidpoint(pts []pt) pt {
	bestLen := -1.0
	mid := pts[0]
	for i := 0; i < len(pts)-1; i++ {
		d := math.Hypot(pts[i+1].X-pts[i].X, pts[i+1].Y-pts[i].Y)
		if d > bestLen {
			bestLen = d
			mid = pt{X: (pts[i].X + pts[i+1].X) / 2, Y: (pts[i].Y + pts[i+1].Y) / 2}
		}
	}
	return mid
}

func deltaGlyph(delta string) string {
	switch delta {
	case "added":
		return "+"
	case "modified":
		return "~"
	case "removed":
		return "-"
	case "fault":
		return "×"
	default:
		return ""
	}
}

// hasReplicaSuffix reports whether label already displays a multiplier like "(x3)" or "3x".
func hasReplicaSuffix(label string) bool {
	rs := []rune(strings.ToLower(label))
	for i, r := range rs {
		if r != 'x' && r != '\u00d7' {
			continue
		}
		if i+1 < len(rs) && rs[i+1] >= '0' && rs[i+1] <= '9' && (i == 0 || rs[i-1] == '(' || rs[i-1] == ' ' || rs[i-1] == '[') {
			return true
		}
		if i > 0 && rs[i-1] >= '0' && rs[i-1] <= '9' && (i+1 == len(rs) || rs[i+1] == ')' || rs[i+1] == ' ' || rs[i+1] == ']') {
			return true
		}
	}
	return false
}

func deltaColor(p ThemePalette, delta string) string {
	switch delta {
	case "added":
		return p.DeltaAdded
	case "modified":
		return p.DeltaMod
	case "removed":
		return p.DeltaRem
	case "fault":
		return p.DeltaFault
	default:
		return p.Primary
	}
}

func badgeLightColors(tone string) (bg, border, ink string) {
	switch tone {
	case "ok":
		return "#E4F5EE", "#007C5F", "#005A42"
	case "warn":
		return "#FEF3DC", "#9A5400", "#7C4300"
	case "danger":
		return "#FDECEC", "#B42318", "#912018"
	case "primary":
		return "#E5F2FA", "#0060A8", "#005585"
	case "secondary":
		return "#FDEEE3", "#CB5200", "#9E3F00"
	default:
		return "#EFE9DF", "#B8AEA0", "#231F1B"
	}
}

func badgeDarkColors(tone string) (bg, border, ink string) {
	switch tone {
	case "ok":
		return "#0D2B22", "#34D399", "#6EE7B7"
	case "warn":
		return "#2E210A", "#FBBF24", "#FCD34D"
	case "danger":
		return "#331515", "#F87171", "#FCA5A5"
	case "primary":
		return "#102638", "#63B8E8", "#8DD0F5"
	case "secondary":
		return "#331E0E", "#F59E0B", "#FBBF24"
	default:
		return "#222933", "#5A6370", "#E8E2D9"
	}
}

func measureMonoWidth(ruler *textmeasure.Ruler, text string, size int) float64 {
	if text == "" {
		return 0
	}
	return measureTextWidth(ruler, text, size, true) * 1.06
}

// walkRoundedPath emits quadratic-Bezier rounded-corner path segments shared by
// both the SVG path serializer and the pure-Go d2scene rasterizer.
func walkRoundedPath(pts []pt, radius float64, closed bool, moveTo, lineTo func(pt), quadTo func(ctrl, end pt)) {
	n := len(pts)
	if n < 2 {
		return
	}
	if radius <= 0 || n < 3 {
		moveTo(pts[0])
		for _, q := range pts[1:] {
			lineTo(q)
		}
		return
	}
	for i := range n {
		if !closed && (i == 0 || i == n-1) {
			if i == 0 {
				moveTo(pts[i])
			} else {
				lineTo(pts[i])
			}
			continue
		}
		prev := pts[(i-1+n)%n]
		curr := pts[i]
		next := pts[(i+1)%n]
		d1 := math.Hypot(curr.X-prev.X, curr.Y-prev.Y)
		d2 := math.Hypot(next.X-curr.X, next.Y-curr.Y)
		if d1 < 1e-4 || d2 < 1e-4 {
			if i == 0 {
				moveTo(curr)
			} else {
				lineTo(curr)
			}
			continue
		}
		r := min(radius, min(d1*0.42, d2*0.42))
		pStart := pt{X: curr.X - (curr.X-prev.X)/d1*r, Y: curr.Y - (curr.Y-prev.Y)/d1*r}
		pEnd := pt{X: curr.X + (next.X-curr.X)/d2*r, Y: curr.Y + (next.Y-curr.Y)/d2*r}
		if i == 0 {
			moveTo(pStart)
		} else {
			lineTo(pStart)
		}
		quadTo(curr, pEnd)
	}
}

// buildRoundedPathD generates an SVG path string with quadratic Bezier rounded corners.
func buildRoundedPathD(pts []pt, radius float64, closed bool) string {
	if len(pts) < 2 {
		return ""
	}
	var b strings.Builder
	walkRoundedPath(pts, radius, closed,
		func(p pt) { fmt.Fprintf(&b, "M%.1f,%.1f", p.X, p.Y) },
		func(p pt) { fmt.Fprintf(&b, " L%.1f,%.1f", p.X, p.Y) },
		func(c, e pt) { fmt.Fprintf(&b, " Q%.1f,%.1f %.1f,%.1f", c.X, c.Y, e.X, e.Y) },
	)
	if closed {
		b.WriteString(" Z")
	}
	return b.String()
}

// ToSVG serializes the VectorCanvas into a self-contained inline <svg> element
// with rich gradients, double shadows, rounded corners, and dark-mode class hooks.
func (vc *VectorCanvas) ToSVG() string {
	return vc.ToSVGScoped("viz-svg", "")
}

var isoDefsXML = buildISODefsXML()

func buildISODefsXML() string {
	type faceGrad struct{ name, x2, c0, c1 string }
	var b strings.Builder
	b.WriteString(`  <defs>
    <filter id="iso-shadow-md" x="-30%" y="-30%" width="160%" height="160%">
      <feGaussianBlur stdDeviation="4.8"/>
    </filter>
    <filter id="iso-shadow-sm" x="-25%" y="-25%" width="150%" height="150%">
      <feGaussianBlur stdDeviation="1.8"/>
    </filter>
    <filter id="iso-pill-shadow" x="-15%" y="-25%" width="130%" height="170%">
      <feDropShadow dx="0" dy="1.5" stdDeviation="1.8" flood-color="#5C4934" flood-opacity="0.16"/>
    </filter>
`)
	for _, g := range []faceGrad{
		{"iso-zone-grad", "100%", "#FFFDF9", "#F2ECE2"},
		{"iso-screen-grad", "0%", "#FFFDF8", "#F3ECE0"},
		{"iso-client-hero", "100%", "#FCE5B8", "#F0BA6B"},
		{"iso-service-top", "100%", "#EEF8FF", "#CFEAF9"},
		{"iso-service-left", "0%", "#BBE0F5", "#9CCCEB"},
		{"iso-service-right", "0%", "#8EC4E6", "#70B0DB"},
		{"iso-lb-top", "100%", "#EDF4FF", "#CCE0FA"},
		{"iso-lb-left", "0%", "#B9D3F5", "#9BBCEB"},
		{"iso-lb-right", "0%", "#97BAE8", "#7DA4DC"},
		{"iso-cache-top", "100%", "#E7FBF3", "#C0EEDC"},
		{"iso-cache-left", "0%", "#A8E5CE", "#84D4B6"},
		{"iso-cache-right", "0%", "#7FD0B1", "#5EBE9B"},
		{"iso-queue-top", "100%", "#FFF3E5", "#FADBBC"},
		{"iso-queue-left", "0%", "#F7CFA7", "#F0B984"},
		{"iso-queue-right", "0%", "#F0B680", "#E49F62"},
		{"iso-external-top", "100%", "#F7F4EE", "#E5DED3"},
		{"iso-external-left", "0%", "#E3DCD1", "#D2C9BC"},
		{"iso-external-right", "0%", "#D1C9BC", "#BEB5A7"},
	} {
		fmt.Fprintf(&b, "    <linearGradient id=%q x1=\"0%%\" y1=\"0%%\" x2=%q y2=\"100%%\">\n      <stop offset=\"0%%\" stop-color=%q/>\n      <stop offset=\"100%%\" stop-color=%q/>\n    </linearGradient>\n", g.name, g.x2, g.c0, g.c1)
	}
	b.WriteString(`    <linearGradient id="iso-db-side" x1="0%" y1="0%" x2="100%" y2="0%">
      <stop offset="0%" stop-color="#B59FE2"/>
      <stop offset="28%" stop-color="#ECE5FA"/>
      <stop offset="68%" stop-color="#D3C4F0"/>
      <stop offset="100%" stop-color="#A88FD9"/>
    </linearGradient>
    <linearGradient id="iso-db-top" x1="0%" y1="0%" x2="100%" y2="100%">
      <stop offset="0%" stop-color="#F8F5FE"/>
      <stop offset="100%" stop-color="#D8CBF3"/>
    </linearGradient>
  </defs>`)
	return b.String()
}

// ToSVGScoped serializes the VectorCanvas with a custom SVG element ID and optional
// prefix for internal defs/link/packet IDs so multiple step SVGs can coexist safely in one DOM.
func (vc *VectorCanvas) ToSVGScoped(svgID, idPrefix string) string {
	if svgID == "" {
		svgID = "viz-svg"
	}
	w := vc.ViewBox.MaxX - vc.ViewBox.MinX
	h := vc.ViewBox.MaxY - vc.ViewBox.MinY
	var b strings.Builder
	fmt.Fprintf(&b, `<svg id="%s" class="viz-svg" xmlns="http://www.w3.org/2000/svg" viewBox="%.1f %.1f %.1f %.1f" role="img" aria-label="2.5D Architecture Diagram">`,
		html.EscapeString(svgID), vc.ViewBox.MinX, vc.ViewBox.MinY, w, h)
	b.WriteByte('\n')
	b.WriteString(vc.colors.applyTemplate(isoDefsXML))
	b.WriteByte('\n')
	fmt.Fprintf(&b, `  <rect class="iso-canvas-bg" x="%.1f" y="%.1f" width="%.1f" height="%.1f" fill="%s"/>`,
		vc.ViewBox.MinX, vc.ViewBox.MinY, w, h, html.EscapeString(vc.Bg))
	b.WriteByte('\n')

	scopeID := func(id string) string {
		if idPrefix == "" || id == "" {
			return id
		}
		if strings.HasPrefix(id, "iso-") || strings.HasPrefix(id, "link-") {
			return idPrefix + id
		}
		return id
	}
	scopeRef := func(val string) string {
		if idPrefix == "" || !strings.Contains(val, "url(#iso-") {
			return val
		}
		return strings.ReplaceAll(val, "url(#iso-", "url(#"+idPrefix+"iso-")
	}

	defsStr := b.String()
	if idPrefix != "" {
		defsStr = strings.ReplaceAll(defsStr, `id="iso-`, `id="`+idPrefix+`iso-`)
		b.Reset()
		b.WriteString(defsStr)
	}

	for i := 0; i < len(vc.Items); {
		it := vc.Items[i]
		if it.IsEntityBody && it.GroupID != "" {
			eid := it.GroupID
			aria := eid
			j := i
			for j < len(vc.Items) && vc.Items[j].IsEntityBody && vc.Items[j].GroupID == eid {
				if vc.Items[j].AriaLabel != "" {
					aria = vc.Items[j].AriaLabel
				}
				j++
			}
			fmt.Fprintf(&b, `  <g class="iso-entity-body" data-entity-id="%s" tabindex="0" role="button" aria-label="%s">`,
				html.EscapeString(eid), html.EscapeString(aria))
			b.WriteByte('\n')
			for k := i; k < j; k++ {
				item := vc.Items[k]
				item.ID = scopeID(item.ID)
				item.SVGFill = scopeRef(item.SVGFill)
				item.SVGFilter = scopeRef(item.SVGFilter)
				b.WriteString("    ")
				writeSVGItem(&b, item)
				b.WriteByte('\n')
			}
			b.WriteString("  </g>\n")
			i = j
			continue
		}
		it.ID = scopeID(it.ID)
		it.SVGFill = scopeRef(it.SVGFill)
		it.SVGFilter = scopeRef(it.SVGFilter)
		b.WriteString("  ")
		writeSVGItem(&b, it)
		b.WriteByte('\n')
		i++
	}
	packetsID := "viz-packets"
	if idPrefix != "" {
		packetsID = idPrefix + "viz-packets"
	}
	fmt.Fprintf(&b, `  <g id="%s" class="iso-packets" aria-hidden="true"></g>`, html.EscapeString(packetsID))
	b.WriteByte('\n')
	b.WriteString("</svg>")
	return b.String()
}

func writeSVGItem(b *strings.Builder, it VectorItem) {
	attrs := func() {
		if it.ID != "" {
			fmt.Fprintf(b, ` id="%s"`, html.EscapeString(it.ID))
		}
		if it.Class != "" {
			fmt.Fprintf(b, ` class="%s"`, html.EscapeString(it.Class))
		}
		if it.GroupKind == "entity" && it.GroupID != "" {
			fmt.Fprintf(b, ` data-entity-id="%s"`, html.EscapeString(it.GroupID))
		} else if it.GroupKind == "link" && it.GroupID != "" {
			fmt.Fprintf(b, ` data-link-id="%s"`, html.EscapeString(it.GroupID))
		} else if it.GroupKind == "zone" && it.GroupID != "" {
			fmt.Fprintf(b, ` data-zone-id="%s"`, html.EscapeString(it.GroupID))
		}
		if it.AriaLabel != "" && !it.IsEntityBody {
			fmt.Fprintf(b, ` tabindex="0" role="button" aria-label="%s"`, html.EscapeString(it.AriaLabel))
		}
		if it.Transform != "" {
			fmt.Fprintf(b, ` transform="%s"`, html.EscapeString(it.Transform))
		}
		if it.SVGFilter != "" {
			fmt.Fprintf(b, ` filter="%s"`, html.EscapeString(it.SVGFilter))
		}
	}
	paint := func() {
		fillVal := it.Fill
		if it.SVGFill != "" {
			fillVal = it.SVGFill
		}
		if fillVal != "" {
			fmt.Fprintf(b, ` fill="%s"`, html.EscapeString(fillVal))
			if fillVal != "none" && it.FillOp > 0 && it.FillOp < 0.999 {
				fmt.Fprintf(b, ` fill-opacity="%.2f"`, it.FillOp)
			}
		}
		if it.Stroke != "" && it.StrokeW > 0 {
			fmt.Fprintf(b, ` stroke="%s" stroke-width="%.2f" stroke-linejoin="round" stroke-linecap="round"`, html.EscapeString(it.Stroke), it.StrokeW)
			if it.StrokeOp > 0 && it.StrokeOp < 0.999 {
				fmt.Fprintf(b, ` stroke-opacity="%.2f"`, it.StrokeOp)
			}
			if len(it.Dash) > 0 {
				parts := make([]string, len(it.Dash))
				for i, v := range it.Dash {
					parts[i] = fmt.Sprintf("%.1f", v)
				}
				fmt.Fprintf(b, ` stroke-dasharray="%s"`, strings.Join(parts, " "))
			}
		}
	}

	switch it.Kind {
	case "polygon":
		if it.CornerRadius > 0 {
			b.WriteString("<path")
			attrs()
			fmt.Fprintf(b, ` d="%s"`, buildRoundedPathD(it.Points, it.CornerRadius, true))
			paint()
			b.WriteString("/>")
		} else {
			b.WriteString("<polygon")
			attrs()
			b.WriteString(` points="`)
			for i, q := range it.Points {
				if i > 0 {
					b.WriteByte(' ')
				}
				fmt.Fprintf(b, "%.1f,%.1f", q.X, q.Y)
			}
			b.WriteByte('"')
			paint()
			b.WriteString("/>")
		}
	case "polyline":
		b.WriteString("<path")
		attrs()
		fmt.Fprintf(b, ` d="%s"`, buildRoundedPathD(it.Points, it.CornerRadius, false))
		paint()
		b.WriteString("/>")
	case "ellipse":
		b.WriteString("<ellipse")
		attrs()
		fmt.Fprintf(b, ` cx="%.1f" cy="%.1f" rx="%.1f" ry="%.1f"`, it.CX, it.CY, it.RX, it.RY)
		paint()
		b.WriteString("/>")
	case "rect":
		b.WriteString("<rect")
		attrs()
		fmt.Fprintf(b, ` x="%.1f" y="%.1f" width="%.1f" height="%.1f"`, it.X, it.Y, it.W, it.H)
		if it.Radius > 0 {
			fmt.Fprintf(b, ` rx="%.1f" ry="%.1f"`, it.Radius, it.Radius)
		}
		paint()
		b.WriteString("/>")
	case "text":
		b.WriteString("<text")
		attrs()
		fmt.Fprintf(b, ` x="%.1f" y="%.1f" font-size="%.1f"`, it.X, it.Y, it.FontSize)
		if it.LetterSpace > 0 {
			fmt.Fprintf(b, ` letter-spacing="%.1f"`, it.LetterSpace)
		}
		if it.Bold {
			b.WriteString(` font-weight="700"`)
		}
		if it.Mono {
			b.WriteString(` font-family="ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"`)
		} else {
			b.WriteString(` font-family="-apple-system, BlinkMacSystemFont, 'Segoe UI', Helvetica, Arial, sans-serif"`)
		}
		if it.Anchor != "" {
			fmt.Fprintf(b, ` text-anchor="%s"`, html.EscapeString(it.Anchor))
		}
		if it.Strike {
			b.WriteString(` text-decoration="line-through"`)
		}
		if it.Fill != "" {
			fmt.Fprintf(b, ` fill="%s"`, html.EscapeString(it.Fill))
		}
		b.WriteByte('>')
		b.WriteString(html.EscapeString(it.Text))
		b.WriteString("</text>")
	}
}
