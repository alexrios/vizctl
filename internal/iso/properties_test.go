package iso

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"testing/quick"
)

func TestApplyAutoLayoutAlwaysTerminates(t *testing.T) {
	prop := func(nRaw uint8, edgesRaw []uint16) bool {
		n := int(nRaw%12) + 1
		entities := make([]Entity, n)
		for i := range n {
			entities[i] = Entity{ID: fmt.Sprintf("e%d", i), Kind: "service", Label: fmt.Sprintf("Svc %d", i)}
		}
		var links []Link
		for idx, e := range edgesRaw {
			if idx >= 30 {
				break
			}
			u := int(e) % n
			v := int(e>>4) % n
			links = append(links, Link{ID: fmt.Sprintf("l%d", idx), From: entities[u].ID, To: entities[v].ID})
		}
		scene := Scene{Entities: entities, Links: links}
		ApplyAutoLayout(&scene)
		for _, ent := range scene.Entities {
			if ent.X == nil || ent.Y == nil || math.IsNaN(*ent.X) || math.IsNaN(*ent.Y) {
				return false
			}
		}
		return true
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 150}); err != nil {
		t.Fatal(err)
	}
}

func TestCloneSceneHasNoAliasing(t *testing.T) {
	x, y := 1.0, 2.0
	b := EntityBadge{Text: "ok", Tone: "ok"}
	orig := Scene{
		Zones:    []Zone{{ID: "z1", Label: "Z", Members: []string{"a"}}},
		Entities: []Entity{{ID: "a", Kind: "service", Label: "A", X: &x, Y: &y, Badge: &b}},
		Links:    []Link{{ID: "l1", From: "a", To: "a", Waypoints: [][2]float64{{1, 2}}}},
		Flows:    []Flow{{ID: "f1", Label: "F", Route: []string{"l1"}}},
	}
	cloned := cloneScene(orig)
	*cloned.Entities[0].X = 99
	*cloned.Entities[0].Y = 88
	cloned.Entities[0].Badge.Text = "mut"
	cloned.Zones[0].Members[0] = "z"
	cloned.Links[0].Waypoints[0][0] = 42
	cloned.Flows[0].Route[0] = "x"

	if *orig.Entities[0].X != 1 || *orig.Entities[0].Y != 2 || orig.Entities[0].Badge.Text != "ok" ||
		orig.Zones[0].Members[0] != "a" || orig.Links[0].Waypoints[0][0] != 1 || orig.Flows[0].Route[0] != "l1" {
		t.Fatalf("cloneScene aliased original scene: %+v", orig)
	}
}

func TestBuildStepCanvasHugeCoordsAndNoCallerMutation(t *testing.T) {
	huge := 1e16
	zero := 0.0
	step := ResolvedStep{
		Scene: Scene{
			Entities: []Entity{
				{ID: "a", Kind: "service", Label: "Proxy", Replicas: 3, X: &zero, Y: &zero},
				{ID: "b", Kind: "service", Label: "Nginx", Replicas: 2, X: &huge, Y: &zero},
			},
			Links: []Link{
				{ID: "", From: "a", To: "b"},
				{ID: "", From: "b", To: "a"},
			},
		},
	}
	vc := BuildStepCanvas(step)
	svg := vc.ToSVG()
	if !strings.Contains(svg, "Proxy (x3)") || !strings.Contains(svg, "Nginx (x2)") {
		t.Fatalf("expected replica suffix on Proxy/Nginx")
	}

	// Ensure auto-layout does not mutate caller's Entities slice.
	caller := ResolvedStep{
		Scene: Scene{
			Entities: []Entity{{ID: "only", Kind: "service", Label: "Only"}},
		},
	}
	_ = BuildStepCanvas(caller)
	if caller.Scene.Entities[0].X != nil || caller.Scene.Entities[0].Y != nil {
		t.Fatalf("BuildStepCanvas mutated caller entity coordinates")
	}
}

func TestHasReplicaSuffix(t *testing.T) {
	for _, wantTrue := range []string{"API (x3)", "Worker 2x", "Pool ×4", "x2 nodes"} {
		if !hasReplicaSuffix(wantTrue) {
			t.Errorf("expected true for %q", wantTrue)
		}
	}
	for _, wantFalse := range []string{"Proxy", "Nginx", "Index", "Checkout", "Metrics", "Export"} {
		if hasReplicaSuffix(wantFalse) {
			t.Errorf("expected false for %q", wantFalse)
		}
	}
}

func TestParseHexColorClampsAlpha(t *testing.T) {
	if c := parseHexColor("bad", 5.0); c.A != 255 {
		t.Fatalf("expected clamped alpha 255, got %d", c.A)
	}
	if c := parseHexColor("bad", -3.0); c.A != 0 {
		t.Fatalf("expected clamped alpha 0, got %d", c.A)
	}
	if c := parseHexColor("bad", math.NaN()); c.A != 255 {
		t.Fatalf("expected NaN alpha -> 255, got %d", c.A)
	}
}

func TestRoundedRectPathNegativeDims(t *testing.T) {
	p := roundedRectPath(10, 20, -30, -40, 8, nil, nil)
	if len(p.Commands) == 0 {
		t.Fatal("expected path commands")
	}
}

func BenchmarkBuildStepCanvas(b *testing.B) {
	spec, err := ParseSpec([]byte(sampleCheckoutJSON))
	if err != nil {
		b.Fatal(err)
	}
	steps := spec.ResolveSteps()
	b.ResetTimer()
	for b.Loop() {
		_ = BuildStepCanvas(steps[0])
	}
}
