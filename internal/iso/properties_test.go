package iso

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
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
	for _, cmd := range p.Commands {
		if cmd.RadiusX < 0 || cmd.RadiusY < 0 {
			t.Fatalf("negative arc radius in roundedRectPath: %+v", cmd)
		}
	}
}

func TestRenderIsoBoolFlagsDenyGuardAndExtremeCoords(t *testing.T) {
	dir := t.TempDir()
	leakedSpec := strings.Replace(sampleCheckoutJSON, "TTL 60s", "ghp_1234567890abcdefghijklmnopqrstuv", 1)
	specPath := filepath.Join(dir, "leaked.iso.json")
	if err := os.WriteFile(specPath, []byte(leakedSpec), 0o644); err != nil {
		t.Fatal(err)
	}
	outHTML := filepath.Join(dir, "out.html")

	// --no-leak-check=false MUST keep leak-check enabled and block the leaked spec.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{specPath, "-o", outHTML, "--no-lint", "--no-leak-check=false"}, &stdout, &stderr); code == 0 {
		t.Fatalf("--no-leak-check=false unexpectedly disabled leak-check")
	}
	if _, err := os.Stat(outHTML); !os.IsNotExist(err) {
		t.Fatalf("leaked output left on disk: %v", err)
	}

	// Invalid bool exits 2.
	if code := Run([]string{specPath, "-o", outHTML, "--no-leak-check=bogus"}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2 for invalid bool, got %d", code)
	}

	// Empty --deny-list exits 2.
	if code := Run([]string{specPath, "-o", outHTML, "--deny-list="}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2 for empty --deny-list, got %d", code)
	}

	// --deny-list matching outputPath must exit 2 without overwriting deny file.
	denyPath := filepath.Join(dir, "deny.txt")
	if err := os.WriteFile(denyPath, []byte("forbidden\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cleanSpec := filepath.Join(dir, "clean.iso.json")
	if err := os.WriteFile(cleanSpec, []byte(sampleCheckoutJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if code := Run([]string{cleanSpec, "-o", denyPath, "--deny-list", denyPath}, &stdout, &stderr); code != 2 {
		t.Fatalf("expected exit 2 when --deny-list matches output, got %d", code)
	}
	if b, _ := os.ReadFile(denyPath); string(b) != "forbidden\n" {
		t.Fatalf("deny-list file was overwritten: %q", string(b))
	}

	// Extreme ±1e308 coordinates must not emit NaN grid lines.
	neg, pos := -1e308, 1e308
	vc := BuildStepCanvas(ResolvedStep{
		Scene: Scene{
			Entities: []Entity{
				{ID: "a", Kind: "service", Label: "A", X: &neg, Y: &neg},
				{ID: "b", Kind: "service", Label: "B", X: &pos, Y: &pos},
			},
			Links: []Link{
				{ID: "dup", From: "a", To: "b"},
				{ID: "dup", From: "b", To: "a"},
			},
		},
	})
	for _, it := range vc.Items {
		if it.Class != "iso-grid" {
			continue
		}
		for _, p := range it.Points {
			if math.IsNaN(p.X) || math.IsNaN(p.Y) || math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) {
				t.Fatalf("iso-grid contains non-finite point on extreme coordinates: %+v", p)
			}
		}
	}

	// Single entity at 1e307 and pair at ±2e306 must not emit Inf grid lines or Inf viewBox.
	hugePos, hugeNeg, zero := 1e307, -2e306, 0.0
	vcSingle := BuildStepCanvas(ResolvedStep{
		Scene: Scene{Entities: []Entity{{ID: "a", Kind: "service", Label: "A", X: &hugePos, Y: &zero}}},
	})
	for _, it := range vcSingle.Items {
		if it.Class == "iso-grid" {
			for _, p := range it.Points {
				if math.IsInf(p.X, 0) || math.IsInf(p.Y, 0) || math.IsNaN(p.X) || math.IsNaN(p.Y) {
					t.Fatalf("1e307 emitted non-finite grid point: %+v", p)
				}
			}
		}
	}
	hugePos2 := 2e306
	vcPair := BuildStepCanvas(ResolvedStep{
		Scene: Scene{Entities: []Entity{
			{ID: "a", Kind: "service", Label: "A", X: &hugeNeg, Y: &zero},
			{ID: "b", Kind: "service", Label: "B", X: &hugePos2, Y: &zero},
		}},
	})
	if strings.Contains(vcPair.ToSVG(), "Inf") {
		t.Fatalf("SVG viewBox contains Inf on ±2e306 entities")
	}

	// Duplicate link IDs must keep distinct routed paths.
	x0, y0, x1, y1 := 0.0, 0.0, 4.0, 0.0
	entMap := map[string]Entity{
		"a": {ID: "a", X: &x0, Y: &y0},
		"b": {ID: "b", X: &x1, Y: &y1},
	}
	routed := routeLinks([]Link{
		{ID: "dup", From: "a", To: "b"},
		{ID: "dup", From: "b", To: "a"},
	}, entMap)
	if len(routed) != 2 || len(routed[0]) < 2 || len(routed[1]) < 2 {
		t.Fatalf("expected 2 distinct routed link slices, got %+v", routed)
	}
	if routed[0][0] == routed[1][0] {
		t.Fatalf("duplicate link IDs collapsed onto identical start point: %+v", routed)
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
