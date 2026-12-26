package excalidraw

import (
	"testing"

	"github.com/alexrios/godraw"
)

func TestSemioticsUTF8BoundariesAndCrossedDiagonals(t *testing.T) {
	if got := precedingWordLower("café bar", 6); got != "café" {
		t.Fatalf("precedingWordLower(UTF-8) = %q, want %q", got, "café")
	}
	if hasStrictCodeTokenBoundaries("step T1.2 done", 5, 7) {
		t.Fatalf("expected T1 in T1.2 not to match strict code token boundary")
	}

	// Disjoint / and \ segments must not count as crossed diagonals.
	a := godraw.Element{X: 0, Y: 0, Points: []godraw.Point{{0, 0}, {10, 10}}}
	b := godraw.Element{X: 40, Y: 0, Points: []godraw.Point{{0, 10}, {10, 0}}}
	if areCrossedDiagonals(a, b) {
		t.Fatalf("disjoint diagonals falsely reported as crossed")
	}
	// Actually intersecting / and \ segments must count as crossed diagonals.
	c := godraw.Element{X: 0, Y: 0, Points: []godraw.Point{{0, 10}, {10, 0}}}
	if !areCrossedDiagonals(a, c) {
		t.Fatalf("intersecting diagonals not detected as crossed")
	}
}
