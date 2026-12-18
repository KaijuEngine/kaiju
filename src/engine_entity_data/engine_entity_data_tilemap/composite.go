package engine_entity_data_tilemap

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"

	"kaijuengine.com/engine/systems/physics2d"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

type boundaryEdge struct{ a, b matrix.Vec2 }
type boundarySet map[boundaryEdge]bool

type collisionPage struct {
	edges boundarySet
	open  []physics2d.Contour
	cells int
}

func (s boundarySet) add(a, b matrix.Vec2) {
	reverse := boundaryEdge{b, a}
	if s[reverse] {
		delete(s, reverse)
	} else {
		s[boundaryEdge{a, b}] = true
	}
}

// TileOutline converts a reusable shape from centered cell units to the
// projected layer's local coordinates. Solid means the entire grid footprint,
// independent of the orientation of the decorative artwork.
func (g GridEntityData) TileOutline(doc visual2d.SpriteDocument, c tilemap.Cell) (physics2d.Contour, error) {
	tile, ok := doc.Tile(c.Tile)
	if !ok {
		return physics2d.Contour{}, fmt.Errorf("missing tile %q", c.Tile)
	}
	if tile.Collision == "" {
		return physics2d.Contour{}, nil
	}
	var points []matrix.Vec2
	closed := true
	if tile.Collision == "solid" {
		unit := g
		unit.CellSize, unit.Spacing, unit.Origin = matrix.Vec2{1, 1}, matrix.Vec2{}, matrix.Vec2{-.5, -.5}
		points = unit.Corners(tilemap.Coord{})
	} else {
		shape, ok := doc.TileShapes[tile.Collision]
		if !ok {
			return physics2d.Contour{}, fmt.Errorf("tile %q references missing collision shape %q", tile.Name, tile.Collision)
		}
		points, closed = shape.Outline(24), shape.Closed()
		for i, q := range points {
			if c.FlipX {
				q[0] = -q[0]
			}
			if c.FlipY {
				q[1] = -q[1]
			}
			for range c.Rotation / 90 {
				q[0], q[1] = q[1], -q[0]
			}
			points[i] = q
		}
		if closed && c.FlipX != c.FlipY {
			slices.Reverse(points)
		}
	}
	// Evaluate coincident corners identically even for negative and
	// fractional pitches. Round only once, after adding the local offset.
	x, y := g.position(c.Coord())
	for i, p := range points {
		for axis, unit := range [2]int{x, y} {
			size, gap := float64(g.CellSize[axis]), float64(g.Spacing[axis])
			points[i][axis] = matrix.Float(float64(g.Origin[axis]) + (float64(unit)*.25+.5+float64(p[axis]))*size + float64(unit)*.25*gap)
		}
	}
	return physics2d.Contour{Points: points, Closed: closed}, nil
}

func buildCollisionPage(page *chunkPage, key tilemap.Coord, g GridEntityData, doc visual2d.SpriteDocument) (collisionPage, error) {
	result := collisionPage{edges: boundarySet{}}
	for _, cell := range page.iter(key, doc) {
		outline, err := g.TileOutline(doc, cell)
		if err != nil {
			return collisionPage{}, err
		}
		if len(outline.Points) == 0 {
			continue
		}
		result.cells++
		if !outline.Closed {
			result.open = append(result.open, outline)
			continue
		}
		for i, p := range outline.Points {
			q := outline.Points[(i+1)%len(outline.Points)]
			if p == q {
				return collisionPage{}, fmt.Errorf("tile (%d,%d) edge collapsed at layer precision", cell.X, cell.Y)
			}
			result.edges.add(p, q)
		}
	}
	return result, nil
}

// Reduce exact reverse edges per page first. Only the boundaries of changed
// pages are regenerated. Keep the unstitched seams for edits that later
// remove a neighbor, including edits on cold streaming pages.
func (c *Collider) rebuild(next, previous map[tilemap.Coord]*chunkPage, g GridEntityData, doc visual2d.SpriteDocument) error {
	var dirty []tilemap.Coord
	for key, page := range next {
		old := previous[key]
		if c.pages == nil || old == nil || old != page && !slices.Equal(old.records, page.records) {
			dirty = append(dirty, key)
		}
	}
	for key := range c.pages {
		if next[key] == nil {
			dirty = append(dirty, key)
		}
	}
	if len(dirty) == 0 && c.pages != nil {
		return nil
	}
	pages := maps.Clone(c.pages)
	if pages == nil {
		pages = make(map[tilemap.Coord]collisionPage)
	}
	for _, key := range dirty {
		if page := next[key]; page != nil {
			built, err := buildCollisionPage(page, key, g, doc)
			if err != nil {
				return err
			}
			pages[key] = built
		} else {
			delete(pages, key)
		}
	}
	stats := ColliderStats{Rebuilt: c.stats.Rebuilt + len(dirty), CollisionOnly: c.settings.CollisionOnly}
	edges := boundarySet{}
	var chains []physics2d.Contour
	for _, key := range tilemap.Sorted(pages) {
		page := pages[key]
		stats.Cells += page.cells
		if page.cells > 0 {
			stats.Chunks++
		}
		for e := range page.edges {
			edges.add(e.a, e.b)
		}
		chains = append(chains, page.open...)
	}
	closed, err := traceBoundaries(edges)
	if err != nil {
		return err
	}
	outlines := append(closed, joinChains(chains)...)
	stats.Contours = len(outlines)
	for _, loop := range outlines {
		stats.Edges += len(loop.Points)
		if !loop.Closed {
			stats.Edges--
		} else if signedArea(loop.Points) < 0 {
			stats.Holes++
		}
	}
	if c.body != nil {
		if err := c.body.Replace(transformContours(outlines, c.world)); err != nil {
			return err
		}
	}
	c.pages, c.outlines, c.stats = pages, outlines, stats
	return nil
}

func pointCmp(a, b matrix.Vec2) int       { return cmp.Or(cmp.Compare(a[0], b[0]), cmp.Compare(a[1], b[1])) }
func cross(a, b matrix.Vec2) matrix.Float { return a[0]*b[1] - a[1]*b[0] }
func signedArea(points []matrix.Vec2) matrix.Float {
	var area matrix.Float
	for i := 2; i < len(points); i++ {
		area += cross(points[i-1].Subtract(points[0]), points[i].Subtract(points[0]))
	}
	return area / 2
}

// Full and partial platform tiles may share only part of a side. Sweep the
// signed coverage of horizontal and vertical spans to remove that overlap.
func splitSides(edges boundarySet) boundarySet {
	type axisLine struct {
		axis  int
		fixed matrix.Float
	}
	lines := map[axisLine]map[matrix.Float]int{}
	result := boundarySet{}
	for edge := range edges {
		axis := 0
		if edge.a[0] == edge.b[0] {
			axis = 1
		} else if edge.a[1] != edge.b[1] {
			result[edge] = true
			continue
		}
		key := axisLine{axis, edge.a[1-axis]}
		line := lines[key]
		if line == nil {
			line = map[matrix.Float]int{}
			lines[key] = line
		}
		line[edge.a[axis]]++
		line[edge.b[axis]]--
	}
	for k, line := range lines {
		var last matrix.Float
		count := 0
		for _, p := range slices.Sorted(maps.Keys(line)) {
			if count != 0 {
				a, b := matrix.Vec2{k.fixed, k.fixed}, matrix.Vec2{k.fixed, k.fixed}
				a[k.axis], b[k.axis] = last, p
				if count < 0 {
					a, b = b, a
				}
				result[boundaryEdge{a, b}] = true
			}
			count += line[p]
			last = p
		}
	}
	return result
}

func simplify(points []matrix.Vec2, closed bool) []matrix.Vec2 {
	collinear := func(a, b, c matrix.Vec2) bool {
		in, out := b.Subtract(a), c.Subtract(b)
		return cross(in, out) == 0 && in[0]*out[0]+in[1]*out[1] > 0
	}
	out := make([]matrix.Vec2, 0, len(points))
	for _, p := range points {
		if n := len(out); n >= 2 && collinear(out[n-2], out[n-1], p) {
			out = out[:n-1]
		}
		out = append(out, p)
	}
	if closed && len(out) >= 3 {
		n := len(out)
		if collinear(out[n-2], out[n-1], out[0]) {
			out = out[:n-1]
		}
		if collinear(out[len(out)-1], out[0], out[1]) {
			out = out[1:]
		}
	}
	return out
}

func traceBoundaries(raw boundarySet) ([]physics2d.Contour, error) {
	edges := splitSides(raw)
	outgoing := map[matrix.Vec2][]matrix.Vec2{}
	sorted := slices.SortedFunc(maps.Keys(edges), func(a, b boundaryEdge) int { return cmp.Or(pointCmp(a.a, b.a), pointCmp(a.b, b.b)) })
	for _, e := range sorted {
		outgoing[e.a] = append(outgoing[e.a], e.b)
	}
	var contours []physics2d.Contour
	for _, first := range sorted {
		if !edges[first] {
			continue
		}
		e := first
		var loop []matrix.Vec2
		for {
			delete(edges, e)
			loop = append(loop, e.a)
			if e.b == first.a {
				break
			}
			// At a corner shared diagonally, take the leftmost outgoing
			// edge. This keeps the two touching islands separate.
			in := e.b.Subtract(e.a)
			best := matrix.Float(-4)
			var next matrix.Vec2
			for _, q := range outgoing[e.b] {
				if !edges[boundaryEdge{e.b, q}] {
					continue
				}
				out := q.Subtract(e.b)
				angle := matrix.Atan2(cross(in, out), in[0]*out[0]+in[1]*out[1])
				if angle > best {
					best, next = angle, q
				}
			}
			if best < -3.5 {
				return nil, errors.New("incompatible tile collision seams")
			}
			e = boundaryEdge{e.b, next}
		}
		loop = simplify(loop, true)
		if len(loop) < 3 || signedArea(loop) == 0 {
			return nil, errors.New("degenerate tile collision loop")
		}
		contours = append(contours, physics2d.Contour{Points: loop, Closed: true})
	}
	return contours, nil
}

// Directed chains have no interior. Preserve direction at branches and only
// concatenate unambiguous end-to-start matches.
func joinChains(src []physics2d.Contour) []physics2d.Contour {
	starts, ends := map[matrix.Vec2][]int{}, map[matrix.Vec2]int{}
	for i, c := range src {
		a, b := c.Points[0], c.Points[len(c.Points)-1]
		starts[a] = append(starts[a], i)
		ends[b]++
	}
	used := make([]bool, len(src))
	var out []physics2d.Contour
	for pass := range 2 {
		for i, c := range src {
			start := c.Points[0]
			if used[i] || pass == 0 && ends[start] == 1 && len(starts[start]) == 1 {
				continue
			}
			used[i] = true
			points := slices.Clone(c.Points)
			for {
				last := points[len(points)-1]
				next := starts[last]
				if ends[last] != 1 || len(next) != 1 || used[next[0]] {
					break
				}
				used[next[0]] = true
				points = append(points, src[next[0]].Points[1:]...)
			}
			out = append(out, physics2d.Contour{Points: simplify(points, false)})
		}
	}
	return out
}
