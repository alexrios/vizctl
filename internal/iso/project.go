package iso

import (
	"math"
	"sort"

	"github.com/d2lang/d2/d2renderers/d2fonts"
	"github.com/d2lang/d2/lib/textmeasure"
)

const (
	tileW = 126.0
	tileH = 63.0
	tileZ = 28.0
)

type pt struct {
	X, Y float64
}

type rect struct {
	MinX, MinY, MaxX, MaxY float64
}

func emptyRect() rect {
	return rect{
		MinX: math.Inf(1),
		MinY: math.Inf(1),
		MaxX: math.Inf(-1),
		MaxY: math.Inf(-1),
	}
}

func (r *rect) include(x, y float64) {
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) {
		return
	}
	if x < r.MinX {
		r.MinX = x
	}
	if y < r.MinY {
		r.MinY = y
	}
	if x > r.MaxX {
		r.MaxX = x
	}
	if y > r.MaxY {
		r.MaxY = y
	}
}

// project maps logical 3D grid coordinates (x, y, z) to 2:1 dimetric 2D pixels.
func project(x, y, z float64) pt {
	return pt{
		X: (x - y) * (tileW / 2.0),
		Y: (x+y)*(tileH/2.0) - z*tileZ,
	}
}

// ApplyAutoLayout assigns deterministic left-to-right grid coordinates (dx=2.6, dy=2.4;
// expanded to dx=3.0, dy=2.6 when nodes carry sublabels, badges, or labels > 11 runes)
// to every entity in scene using Kahn's longest-path topological layering with cycle
// fallback and barycenter ordering within each rank.
func ApplyAutoLayout(scene *Scene) {
	if scene == nil || len(scene.Entities) == 0 {
		return
	}
	n := len(scene.Entities)
	idToIdx := make(map[string]int, n)
	for i, e := range scene.Entities {
		if e.ID != "" {
			if _, exists := idToIdx[e.ID]; !exists {
				idToIdx[e.ID] = i
			}
		}
	}

	type edge struct{ u, v int }
	seenEdge := make(map[edge]bool, len(scene.Links))
	adj := make([][]int, n)
	preds := make([][]int, n)
	indeg := make([]int, n)

	for _, l := range scene.Links {
		u, okU := idToIdx[l.From]
		v, okV := idToIdx[l.To]
		if !okU || !okV || u == v {
			continue
		}
		ek := edge{u: u, v: v}
		if seenEdge[ek] {
			continue
		}
		seenEdge[ek] = true
		adj[u] = append(adj[u], v)
		preds[v] = append(preds[v], u)
		indeg[v]++
	}

	rank := make([]int, n)
	visited := make([]bool, n)
	remaining := n

	visitNode := func(u int) {
		visited[u] = true
		remaining--
		for _, v := range adj[u] {
			if visited[v] {
				continue
			}
			if rank[u]+1 > rank[v] {
				rank[v] = rank[u] + 1
			}
			indeg[v]--
		}
	}

	for remaining > 0 {
		// Pick the unvisited zero-indegree node with the lowest index (standard Kahn order).
		next := -1
		for i := 0; i < n; i++ {
			if !visited[i] && indeg[i] == 0 {
				next = i
				break
			}
		}
		// Cycle fallback: pick unvisited node with minimum remaining in-degree (tie-break by index).
		if next == -1 {
			bestIndeg := math.MaxInt
			for i := 0; i < n; i++ {
				if !visited[i] && indeg[i] < bestIndeg {
					bestIndeg = indeg[i]
					next = i
				}
			}
		}
		visitNode(next)
	}

	maxRank := 0
	for _, r := range rank {
		if r > maxRank {
			maxRank = r
		}
	}

	// Compact empty ranks (possible only in degenerate cycle fallbacks).
	rankCounts := make([]int, maxRank+1)
	for _, r := range rank {
		rankCounts[r]++
	}
	remap := make([]int, maxRank+1)
	compactRank := 0
	for r := 0; r <= maxRank; r++ {
		if rankCounts[r] > 0 {
			remap[r] = compactRank
			compactRank++
		}
	}
	numRanks := compactRank
	layers := make([][]int, numRanks)
	for i := 0; i < n; i++ {
		rr := remap[rank[i]]
		rank[i] = rr
		layers[rr] = append(layers[rr], i)
	}

	// Increase spacing when nodes carry sublabels, badges, or long labels so
	// entity pills, floating badges, and midpoint link protocol pills have room.
	dx := 2.6
	dy := 2.4
	for _, e := range scene.Entities {
		if e.Sublabel != "" || e.Badge != nil || len([]rune(e.Label)) > 11 {
			dx = 3.0
			dy = 2.6
			break
		}
	}

	maxLayerSize := 0
	for _, layer := range layers {
		if len(layer) > maxLayerSize {
			maxLayerSize = len(layer)
		}
	}
	centerY := float64(maxLayerSize-1) * dy / 2.0

	posY := make([]float64, n)
	for r := 0; r < numRanks; r++ {
		layer := layers[r]
		if r > 0 && len(layer) > 1 {
			bary := make(map[int]float64, len(layer))
			for _, u := range layer {
				sum := 0.0
				cnt := 0
				for _, p := range preds[u] {
					if rank[p] < r {
						sum += posY[p]
						cnt++
					}
				}
				if cnt > 0 {
					bary[u] = sum / float64(cnt)
				} else {
					bary[u] = math.Inf(1)
				}
			}
			sort.Slice(layer, func(i, j int) bool {
				bi, bj := bary[layer[i]], bary[layer[j]]
				if bi != bj {
					return bi < bj
				}
				return layer[i] < layer[j]
			})
		}

		xVal := float64(r) * dx
		layerSpan := float64(len(layer)-1) * dy
		yStart := centerY - layerSpan/2.0
		for row, idx := range layer {
			yVal := yStart + float64(row)*dy
			posY[idx] = yVal
			scene.Entities[idx].X = FloatPtr(xVal)
			scene.Entities[idx].Y = FloatPtr(yVal)
		}
	}
}

// entityFootprint returns half-extents (hx, hy) on the ground plane and height hz.
func entityFootprint(e Entity) (hx, hy, hz float64) {
	switch e.Kind {
	case "client":
		return 0.34, 0.30, 0.90
	case "lb":
		return 0.36, 0.36, 0.66
	case "service":
		layers := min(max(e.Replicas, 1), 3)
		return 0.38, 0.38, 0.72 + float64(layers-1)*0.26
	case "db":
		return 0.34, 0.34, 1.02
	case "cache":
		return 0.36, 0.34, 0.52
	case "queue":
		return 0.46, 0.28, 0.48
	case "external":
		return 0.36, 0.36, 0.70
	default:
		return 0.36, 0.36, 0.70
	}
}

// sortedEntities orders entities back-to-front for Painter's Algorithm.
func sortedEntities(entities []Entity) []Entity {
	out := make([]Entity, len(entities))
	copy(out, entities)
	sort.Slice(out, func(i, j int) bool {
		xi, yi := entX(out[i]), entY(out[i])
		xj, yj := entX(out[j]), entY(out[j])
		di := xi + yi
		dj := xj + yj
		if di != dj {
			return di < dj
		}
		if xi != xj {
			return xi < xj
		}
		return out[i].ID < out[j].ID
	})
	return out
}

type zoneBounds struct {
	Zone Zone
	MinX float64
	MinY float64
	MaxX float64
	MaxY float64
}

func computeZoneBounds(zones []Zone, entityByID map[string]Entity) []zoneBounds {
	out := make([]zoneBounds, 0, len(zones))
	for _, z := range zones {
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		found := false
		for _, mid := range z.Members {
			e, ok := entityByID[mid]
			if !ok {
				continue
			}
			ex, ey := entX(e), entY(e)
			hx, hy, _ := entityFootprint(e)
			minX = min(minX, ex-hx)
			minY = min(minY, ey-hy)
			maxX = max(maxX, ex+hx)
			maxY = max(maxY, ey+hy)
			found = true
		}
		if !found {
			continue
		}
		pad := 0.68
		out = append(out, zoneBounds{
			Zone: z,
			MinX: minX - pad,
			MinY: minY - pad,
			MaxX: maxX + pad,
			MaxY: maxY + pad,
		})
	}
	return out
}

type faceDir int

const (
	facePosX faceDir = iota
	faceNegX
	facePosY
	faceNegY
)

type portKey struct {
	entityID string
	face     faceDir
}

// routeLinks computes face-anchored isometric ground polylines for all links,
// offsetting multiple ports that share the same entity face and avoiding
// intermediate entity footprints when no explicit waypoints are provided.
func routeLinks(links []Link, entityByID map[string]Entity) [][]pt {
	// Determine effective routing mode per link before counting face ports so
	// dogleg detours match their exit/entry faces cleanly.
	type routeMode int
	const (
		modeDefault routeMode = iota
		modeXFirst
		modeYFirst
		modeDoglegX
		modeDoglegY
	)
	type linkFaces struct {
		fromFace faceDir
		toFace   faceDir
		mode     routeMode
	}
	faces := make([]linkFaces, len(links))
	validLink := make([]bool, len(links))
	faceCounts := make(map[portKey]int)

	for i, l := range links {
		a, okA := entityByID[l.From]
		b, okB := entityByID[l.To]
		if !okA || !okB {
			continue
		}
		validLink[i] = true
		mode := modeDefault
		ff, tf := pickLinkFaces(a, b, l.Bend)
		if len(l.Waypoints) == 0 && math.Abs(entX(b)-entX(a)) > 0.08 && math.Abs(entY(b)-entY(a)) > 0.08 {
			ax, ay := entX(a), entY(a)
			bx, by := entX(b), entY(b)
			xFirstBlocked := segmentHitsAnyEntity(pt{ax, ay}, pt{bx, ay}, a.ID, b.ID, entityByID) ||
				segmentHitsAnyEntity(pt{bx, ay}, pt{bx, by}, a.ID, b.ID, entityByID)
			yFirstBlocked := segmentHitsAnyEntity(pt{ax, ay}, pt{ax, by}, a.ID, b.ID, entityByID) ||
				segmentHitsAnyEntity(pt{ax, by}, pt{bx, by}, a.ID, b.ID, entityByID)
			if l.Bend == "y-first" {
				if yFirstBlocked {
					if !xFirstBlocked {
						mode = modeXFirst
						ff, tf = pickLinkFaces(a, b, "x-first")
					} else {
						midY := (ay + by) / 2.0
						if !segmentHitsAnyEntity(pt{ax, ay}, pt{ax, midY}, a.ID, b.ID, entityByID) &&
							!segmentHitsAnyEntity(pt{ax, midY}, pt{bx, midY}, a.ID, b.ID, entityByID) &&
							!segmentHitsAnyEntity(pt{bx, midY}, pt{bx, by}, a.ID, b.ID, entityByID) {
							mode = modeDoglegY
							ff, tf = pickDoglegYFaces(a, b)
						} else {
							mode = modeDoglegX
							ff, tf = pickDoglegXFaces(a, b)
						}
					}
				}
			} else {
				if xFirstBlocked {
					if !yFirstBlocked {
						mode = modeYFirst
						ff, tf = pickLinkFaces(a, b, "y-first")
					} else {
						midX := (ax + bx) / 2.0
						if !segmentHitsAnyEntity(pt{ax, ay}, pt{midX, ay}, a.ID, b.ID, entityByID) &&
							!segmentHitsAnyEntity(pt{midX, ay}, pt{midX, by}, a.ID, b.ID, entityByID) &&
							!segmentHitsAnyEntity(pt{midX, by}, pt{bx, by}, a.ID, b.ID, entityByID) {
							mode = modeDoglegX
							ff, tf = pickDoglegXFaces(a, b)
						} else {
							mode = modeDoglegY
							ff, tf = pickDoglegYFaces(a, b)
						}
					}
				}
			}
		}
		faces[i] = linkFaces{fromFace: ff, toFace: tf, mode: mode}
		faceCounts[portKey{a.ID, ff}]++
		faceCounts[portKey{b.ID, tf}]++
	}

	faceUsed := make(map[portKey]int)
	routed := make([][]pt, len(links))

	for i, l := range links {
		if !validLink[i] {
			continue
		}
		a := entityByID[l.From]
		b := entityByID[l.To]
		lf := faces[i]

		fromIdx := faceUsed[portKey{a.ID, lf.fromFace}]
		faceUsed[portKey{a.ID, lf.fromFace}] = fromIdx + 1
		fromTotal := faceCounts[portKey{a.ID, lf.fromFace}]

		toIdx := faceUsed[portKey{b.ID, lf.toFace}]
		faceUsed[portKey{b.ID, lf.toFace}] = toIdx + 1
		toTotal := faceCounts[portKey{b.ID, lf.toFace}]

		startG := anchorOnFace(a, lf.fromFace, fromIdx, fromTotal)
		endG := anchorOnFace(b, lf.toFace, toIdx, toTotal)

		gridPts := []pt{startG}
		if len(l.Waypoints) > 0 {
			for _, wp := range l.Waypoints {
				gridPts = append(gridPts, pt{X: wp[0], Y: wp[1]})
			}
		} else {
			dx := math.Abs(endG.X - startG.X)
			dy := math.Abs(endG.Y - startG.Y)
			if dx > 0.08 && dy > 0.08 {
				switch lf.mode {
				case modeDoglegX:
					midX := (startG.X + endG.X) / 2.0
					gridPts = append(gridPts, pt{X: midX, Y: startG.Y}, pt{X: midX, Y: endG.Y})
				case modeDoglegY:
					midY := (startG.Y + endG.Y) / 2.0
					gridPts = append(gridPts, pt{X: startG.X, Y: midY}, pt{X: endG.X, Y: midY})
				case modeYFirst:
					gridPts = append(gridPts, pt{X: startG.X, Y: endG.Y})
				case modeXFirst:
					gridPts = append(gridPts, pt{X: endG.X, Y: startG.Y})
				default:
					if l.Bend == "y-first" {
						gridPts = append(gridPts, pt{X: startG.X, Y: endG.Y})
					} else {
						gridPts = append(gridPts, pt{X: endG.X, Y: startG.Y})
					}
				}
			}
		}
		gridPts = append(gridPts, endG)

		screenPts := make([]pt, 0, len(gridPts))
		for _, gp := range gridPts {
			screenPts = append(screenPts, project(gp.X, gp.Y, 0.02))
		}
		routed[i] = screenPts
	}
	return routed
}

func pickDoglegXFaces(a, b Entity) (faceDir, faceDir) {
	if entX(b) >= entX(a) {
		return facePosX, faceNegX
	}
	return faceNegX, facePosX
}

func pickDoglegYFaces(a, b Entity) (faceDir, faceDir) {
	if entY(b) >= entY(a) {
		return facePosY, faceNegY
	}
	return faceNegY, facePosY
}

func segmentHitsAnyEntity(p1, p2 pt, fromID, toID string, entityByID map[string]Entity) bool {
	minSX, maxSX := min(p1.X, p2.X), max(p1.X, p2.X)
	minSY, maxSY := min(p1.Y, p2.Y), max(p1.Y, p2.Y)
	const pad = 0.22
	for id, e := range entityByID {
		if id == fromID || id == toID {
			continue
		}
		ex, ey := entX(e), entY(e)
		hx, hy, _ := entityFootprint(e)
		if maxSX >= ex-hx-pad && minSX <= ex+hx+pad && maxSY >= ey-hy-pad && minSY <= ey+hy+pad {
			return true
		}
	}
	return false
}

func pickLinkFaces(a, b Entity, bend string) (faceDir, faceDir) {
	dx := entX(b) - entX(a)
	dy := entY(b) - entY(a)
	if math.Abs(dx) < 0.05 {
		if dy >= 0 {
			return facePosY, faceNegY
		}
		return faceNegY, facePosY
	}
	if math.Abs(dy) < 0.05 {
		if dx >= 0 {
			return facePosX, faceNegX
		}
		return faceNegX, facePosX
	}
	if bend == "y-first" {
		ff := facePosY
		if dy < 0 {
			ff = faceNegY
		}
		tf := faceNegX
		if dx < 0 {
			tf = facePosX
		}
		return ff, tf
	}
	ff := facePosX
	if dx < 0 {
		ff = faceNegX
	}
	tf := faceNegY
	if dy < 0 {
		tf = facePosY
	}
	return ff, tf
}

func anchorOnFace(e Entity, face faceDir, idx, total int) pt {
	ex, ey := entX(e), entY(e)
	hx, hy, _ := entityFootprint(e)
	margin := 0.08
	offset := 0.0
	if total > 1 {
		span := 0.34
		offset = -span/2.0 + span*float64(idx)/float64(total-1)
	}
	switch face {
	case facePosX:
		return pt{X: ex + hx + margin, Y: ey + offset}
	case faceNegX:
		return pt{X: ex - hx - margin, Y: ey + offset}
	case facePosY:
		return pt{X: ex + offset, Y: ey + hy + margin}
	default:
		return pt{X: ex + offset, Y: ey - hy - margin}
	}
}

// measureTextWidth uses D2's bundled textmeasure ruler for accurate pill and viewBox sizing.
func measureTextWidth(ruler *textmeasure.Ruler, text string, size int, bold bool) float64 {
	if text == "" {
		return 0
	}
	if ruler != nil {
		style := d2fonts.FONT_STYLE_REGULAR
		if bold {
			style = d2fonts.FONT_STYLE_BOLD
		}
		font := d2fonts.SourceSansPro.Font(size, style)
		sharedRulerMu.Lock()
		w, _ := ruler.Measure(font, text)
		sharedRulerMu.Unlock()
		if w > 0 {
			return float64(w)
		}
	}
	return float64(len([]rune(text))) * float64(size) * 0.62
}
