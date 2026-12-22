package motion

import "kaijuengine.com/matrix"

// Each cross section has two solid vertices and two fringe vertices. Joined
// segments share their inner corner, avoiding double paint on translucent lines.
type strokeSection struct {
	left, right, edgeL, edgeR PathVertex
}

type pathStroke struct {
	inner, outer, coverage matrix.Float
	emit                   pathEmit
	pair                   func(a, b strokeSection)
	straightCos            matrix.Float
}

func (s *pathStroke) section(at, left, right matrix.Vec2) strokeSection {
	return strokeSection{
		PathVertex{at.Add(left.Scale(s.inner)), s.coverage},
		PathVertex{at.Add(right.Scale(s.inner)), s.coverage},
		PathVertex{at.Add(left.Scale(s.outer)), 0},
		PathVertex{at.Add(right.Scale(s.outer)), 0},
	}
}

func (s *pathStroke) span(a, b strokeSection) {
	if s.pair != nil {
		s.pair(a, b)
		return
	}
	if s.inner > 0 {
		pathQuad(a.left, b.left, b.right, a.right, s.emit)
	}
	if s.outer > s.inner {
		pathQuad(a.edgeL, b.edgeL, b.left, a.left, s.emit)
		pathQuad(a.right, b.right, b.edgeR, a.edgeR, s.emit)
	}
}

// Fan between the two outward normals. One segment produces a bevel.
func (s *pathStroke) fan(center matrix.Vec2, pivot PathVertex, from, to matrix.Vec2, sweep matrix.Float) {
	n := 1
	if sweep != 0 {
		n = min(32, arcSegments(s.outer, sweep))
	}
	prev := PathVertex{center.Add(from.Scale(s.inner)), s.coverage}
	edge := PathVertex{center.Add(from.Scale(s.outer)), 0}
	for i := 1; i <= n; i++ {
		dir := to
		if i < n {
			a := sweep * matrix.Float(i) / matrix.Float(n)
			sin, cos := matrix.Sin(a), matrix.Cos(a)
			dir = matrix.Vec2{from[0]*cos - from[1]*sin, from[0]*sin + from[1]*cos}
		}
		next := PathVertex{center.Add(dir.Scale(s.inner)), s.coverage}
		nextEdge := PathVertex{center.Add(dir.Scale(s.outer)), 0}
		if s.inner > 0 {
			s.emit(pivot, prev, next)
		}
		if s.outer > s.inner {
			pathQuad(prev, edge, nextEdge, next, s.emit)
		}
		prev, edge = next, nextEdge
	}
}

// join returns the end of the incoming segment and start of the outgoing one.
func (s *pathStroke) join(a, b, c matrix.Vec2, round bool) (strokeSection, strokeSection) {
	from, to := pathNormal(a, b), pathNormal(b, c)
	miter := pathMiter(from, to)
	cos := matrix.Vec2Dot(from, to)
	// Keep the inner corner within both segments, including near U-turns.
	// Even a gentle turn can overlap its neighbors on a very short edge.
	limit := min(b.Distance(a), b.Distance(c)) / (2 * s.outer)
	run := matrix.Abs(matrix.Vec2Dot(miter, matrix.Vec2{from[1], -from[0]}))
	if cos > .999 || cos > s.straightCos && run <= limit {
		corner := s.section(b, miter, miter.Negative())
		return corner, corner
	}
	if run > limit {
		miter = miter.Scale(limit / run)
	}
	cross := from[0]*to[1] - from[1]*to[0]
	var sweep matrix.Float
	if round {
		sweep = matrix.Atan2(cross, cos)
	}
	if cross > 0 {
		in, out := s.section(b, miter, from.Negative()), s.section(b, miter, to.Negative())
		s.fan(b, in.left, from.Negative(), to.Negative(), sweep)
		return in, out
	}
	in, out := s.section(b, from, miter.Negative()), s.section(b, to, miter.Negative())
	s.fan(b, in.right, from, to, sweep)
	return in, out
}

func (s *pathStroke) cap(at, other matrix.Vec2, start, round bool) strokeSection {
	n := pathNormal(at, other)
	sec := s.section(at, n, n.Negative())
	if round {
		s.fan(at, PathVertex{at, s.coverage}, n, n.Negative(), matrix.Deg2Rad(180))
	} else if s.outer > s.inner {
		// Inset solid and extend transparent endpoint symmetrically.
		offset := matrix.Vec2{n[1], -n[0]}.Scale(min(s.outer-s.inner, at.Distance(other)) / 2)
		sec.left.Position = sec.left.Position.Add(offset)
		sec.right.Position = sec.right.Position.Add(offset)
		sec.edgeL.Position = sec.edgeL.Position.Subtract(offset)
		sec.edgeR.Position = sec.edgeR.Position.Subtract(offset)
		pathQuad(sec.left, sec.right, sec.edgeR, sec.edgeL, s.emit)
	}
	if !start {
		sec.left, sec.right = sec.right, sec.left
		sec.edgeL, sec.edgeR = sec.edgeR, sec.edgeL
	}
	return sec
}

// StrokeMesh strokes each contour, centered on the path. Defaults are flat
// caps and bevel joins. Fringe is the width of either edge's AA transition.
func (p *Path) StrokeMesh(width, fringe matrix.Float, roundCaps, roundJoins bool, emit func(a, b, c PathVertex)) {
	p.strokeMesh(width, fringe, roundCaps, roundJoins, emit, nil)
}

func (p *Path) strokeMesh(width, fringe matrix.Float, roundCaps, roundJoins bool, emit pathEmit, pair func(a, b strokeSection)) {
	if !(width > 0) || emit == nil || p.truncated || matrix.IsNaN(fringe) || matrix.IsInf(width+fringe, 0) {
		return
	}
	fringe = max(0, fringe)
	s := pathStroke{inner: max(0, width-fringe) / 2, outer: (width + fringe) / 2, coverage: 1, emit: emit, pair: pair, straightCos: 1}
	if width < fringe {
		s.coverage = width / fringe
		s.outer = fringe
	}
	// For thin antialiased strokes, avoid a separate fan where both
	// the bevel and round join are within 1/64 fringe of the miter.
	// With c = cos(angle/2), the outer gap is outer*(1-c*c)/c.
	if fringe > 0 {
		s.straightCos = 1 - fringe/(33*s.outer)
	}
	for pts, closed := range p.contours {
		last := len(pts) - 1
		if last < 1 {
			continue
		}
		var prev, end strokeSection
		if closed && last > 1 {
			end, prev = s.join(pts[last].at, pts[0].at, pts[1].at, roundJoins)
		} else {
			closed = false
			prev = s.cap(pts[0].at, pts[1].at, true, roundCaps)
			end = s.cap(pts[last].at, pts[last-1].at, false, roundCaps)
		}
		for i := 1; i < last; i++ {
			in, out := s.join(pts[i-1].at, pts[i].at, pts[i+1].at, roundJoins)
			s.span(prev, in)
			prev = out
		}
		if closed {
			in, out := s.join(pts[last-1].at, pts[last].at, pts[0].at, roundJoins)
			s.span(prev, in)
			prev = out
		}
		s.span(prev, end)
	}
}
