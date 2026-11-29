// Copyright (c) the go-ooxml authors.
// SPDX-License-Identifier: BSD-3-Clause

package ooxml

// Holes in one a:path.
//
// ECMA-376 does not say how a path with several subpaths is filled. PowerPoint
// and LibreOffice fill it even-odd, so a subpath inside another is a hole
// whatever its direction. Keynote fills it non-zero (measured 2026-11-29: a
// border-only pill, an outer and an inner rounded rectangle both drawn
// clockwise, came out solid). Both agree when each nested subpath runs the
// opposite way to the one around it, so that is what is written: even nesting
// depth clockwise, odd depth anticlockwise.

// windForHoles returns paths with each subpath's direction set by its nesting
// depth. The input is not modified.
func windForHoles(paths [][]PathCmd) [][]PathCmd {
	if len(paths) < 2 {
		return paths
	}
	polys := make([][]Point, len(paths))
	for i, p := range paths {
		polys[i] = polygon(p)
	}
	out := make([][]PathCmd, len(paths))
	for i, p := range paths {
		depth := 0
		if len(polys[i]) > 0 {
			for j := range paths {
				if j != i && inside(polys[j], polys[i][0]) {
					depth++
				}
			}
		}
		cw := area2(polys[i]) > 0 // y grows downwards: positive is clockwise
		if (depth%2 == 0) != cw && area2(polys[i]) != 0 {
			out[i] = reversePath(p)
		} else {
			out[i] = p
		}
	}
	return out
}

// polygon is a subpath's anchor and control points, in order: enough to tell
// its direction and where it sits, which is all it is used for.
func polygon(p []PathCmd) []Point {
	var pts []Point
	for _, c := range p {
		switch c.Op {
		case 'M', 'L':
			pts = append(pts, c.P[0])
		case 'C':
			pts = append(pts, c.P[0], c.P[1], c.P[2])
		}
	}
	return pts
}

// area2 is twice the polygon's signed area.
func area2(pts []Point) int64 {
	var s float64
	for i := range pts {
		a, b := pts[i], pts[(i+1)%len(pts)]
		s += float64(a.X)*float64(b.Y) - float64(b.X)*float64(a.Y)
	}
	switch {
	case s > 0:
		return 1
	case s < 0:
		return -1
	}
	return 0
}

// inside reports, by the even-odd ray rule, whether pt is inside pts.
func inside(pts []Point, pt Point) bool {
	in := false
	for i, j := 0, len(pts)-1; i < len(pts); j, i = i, i+1 {
		a, b := pts[i], pts[j]
		if (a.Y > pt.Y) != (b.Y > pt.Y) &&
			float64(pt.X) < float64(b.X-a.X)*float64(pt.Y-a.Y)/float64(b.Y-a.Y)+float64(a.X) {
			in = !in
		}
	}
	return in
}

// reversePath runs one subpath (M, then L and C, then an optional Z) backwards.
func reversePath(p []PathCmd) []PathCmd {
	if len(p) == 0 || p[0].Op != 'M' {
		return p
	}
	closed := p[len(p)-1].Op == 'Z'
	segs := p[1:]
	if closed {
		segs = segs[:len(segs)-1]
	}
	// starts[i] is where segment i begins.
	starts := make([]Point, len(segs))
	cur := p[0].P[0]
	end := func(c PathCmd) Point {
		if c.Op == 'C' {
			return c.P[2]
		}
		return c.P[0]
	}
	for i, c := range segs {
		starts[i] = cur
		cur = end(c)
	}
	out := make([]PathCmd, 0, len(p))
	out = append(out, PathCmd{Op: 'M', P: [3]Point{cur}})
	for i := len(segs) - 1; i >= 0; i-- {
		c := segs[i]
		if c.Op == 'C' {
			out = append(out, PathCmd{Op: 'C', P: [3]Point{c.P[1], c.P[0], starts[i]}})
		} else {
			out = append(out, PathCmd{Op: c.Op, P: [3]Point{starts[i]}})
		}
	}
	if closed {
		out = append(out, PathCmd{Op: 'Z'})
	}
	return out
}
