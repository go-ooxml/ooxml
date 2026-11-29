// Copyright (c) the go-ooxml authors.
// SPDX-License-Identifier: BSD-3-Clause

package ooxml

import "testing"

func square(x0, y0, x1, y1 int64) []PathCmd {
	return []PathCmd{
		{Op: 'M', P: [3]Point{{x0, y0}}}, {Op: 'L', P: [3]Point{{x1, y0}}},
		{Op: 'L', P: [3]Point{{x1, y1}}}, {Op: 'L', P: [3]Point{{x0, y1}}}, {Op: 'Z'},
	}
}

// signed reports the direction of a subpath: 1 clockwise (y down), -1 not.
func signed(p []PathCmd) int64 { return area2(polygon(p)) }

// TestHolesWindOppositely is the Keynote defect: a ring drawn as two
// subpaths in the SAME direction is a hole for even-odd fills (PowerPoint,
// LibreOffice) and solid for non-zero ones (Keynote).
func TestHolesWindOppositely(t *testing.T) {
	outer, inner, core := square(0, 0, 100, 100), square(10, 10, 90, 90), square(40, 40, 60, 60)
	out := windForHoles([][]PathCmd{outer, inner, core})
	if signed(out[0]) != 1 || signed(out[1]) != -1 || signed(out[2]) != 1 {
		t.Errorf("directions %d %d %d, want 1 -1 1", signed(out[0]), signed(out[1]), signed(out[2]))
	}
	// Whatever the input directions, the output is the same.
	rev := windForHoles([][]PathCmd{reversePath(outer), inner, reversePath(core)})
	for i := range out {
		if signed(rev[i]) != signed(out[i]) {
			t.Errorf("subpath %d: direction depends on the input", i)
		}
	}
	// Reversing keeps the outline: same points, other way round.
	r := reversePath(outer)
	if r[0].P[0] != (Point{0, 100}) || r[len(r)-1].Op != 'Z' || len(r) != len(outer) {
		t.Errorf("reversed square %v", r)
	}
	for _, one := range [][]PathCmd{outer, reversePath(outer)} {
		if got := windForHoles([][]PathCmd{one}); signed(got[0]) != signed(one) {
			t.Error("a single outline was turned")
		}
	}
	odd := []PathCmd{{Op: 'L', P: [3]Point{{1, 1}}}}
	if got := reversePath(odd); len(got) != 1 || got[0] != odd[0] {
		t.Errorf("a path with no move-to was changed: %v", got)
	}
	if got := reversePath(nil); got != nil {
		t.Errorf("empty path became %v", got)
	}
	// Two outlines side by side are both outer: neither is turned into a hole.
	side := windForHoles([][]PathCmd{square(0, 0, 10, 10), square(20, 0, 30, 10)})
	if signed(side[0]) != 1 || signed(side[1]) != 1 {
		t.Error("disjoint shapes were wound as a hole")
	}
}

// A subpath with no area has no direction to set: it is left as it is.
func TestFlatSubpathIsKept(t *testing.T) {
	flat := []PathCmd{{Op: 'M', P: [3]Point{{0, 0}}}, {Op: 'L', P: [3]Point{{5, 5}}}, {Op: 'L', P: [3]Point{{9, 9}}}, {Op: 'Z'}}
	out := windForHoles([][]PathCmd{square(0, 0, 100, 100), flat})
	for i := range flat {
		if out[1][i] != flat[i] {
			t.Fatalf("command %d changed: %v", i, out[1][i])
		}
	}
}

func TestReversePathCurves(t *testing.T) {
	p := []PathCmd{
		{Op: 'M', P: [3]Point{{0, 0}}},
		{Op: 'C', P: [3]Point{{1, 2}, {3, 4}, {5, 6}}},
		{Op: 'L', P: [3]Point{{7, 8}}},
		{Op: 'Z'},
	}
	want := []PathCmd{
		{Op: 'M', P: [3]Point{{7, 8}}},
		{Op: 'L', P: [3]Point{{5, 6}}},
		{Op: 'C', P: [3]Point{{3, 4}, {1, 2}, {0, 0}}},
		{Op: 'Z'},
	}
	got := reversePath(p)
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("command %d: %v, want %v", i, got[i], want[i])
		}
	}
}
