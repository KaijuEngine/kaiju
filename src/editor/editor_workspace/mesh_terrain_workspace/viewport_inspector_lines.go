// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"strconv"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

const (
	diagWire = iota
	diagBoundary
	diagBowtie
	diagBorder
	diagUV
	diagUVBowtie
	diagMissing
	diagNormal
	diagTangent
	diagNormalVec
	diagTangentVec
	diagIDShadow
	diagID
	diagCount
)

var diagColors = [diagCount]matrix.Color{
	diagWire:       {.12, .15, .2, .58},
	diagBoundary:   {1, .14, .05, 1},
	diagBowtie:     {1, .1, .9, 1},
	diagBorder:     {1, .7, .08, 1},
	diagUV:         {.11, .98, .21, 1},
	diagUVBowtie:   {1, .4, .02, 1},
	diagMissing:    {1, .08, .13, 1},
	diagNormal:     {.2, .72, 1, 1},
	diagTangent:    {.88, .17, 1, 1},
	diagNormalVec:  {.18, .69, 1, 1},
	diagTangentVec: {1, .14, .42, 1},
	diagIDShadow:   {.012, .018, .026, 1},
	diagID:         {1, .98, .77, 1},
}

type inspectorLines struct {
	groups [diagCount]previewLines
	labels []elementLabel
}
type elementLabel struct {
	p  matrix.Vec3
	id int
}
type inspectorDraw struct {
	lines           inspectorLines
	drawings        [diagCount]previewDrawing
	eye, up, target matrix.Vec3
}

// A corner's fan consists of triangles connected by whole edges at the
// vertex. Separate fans meeting at a single point form a bowtie.
type fanSet []int

func newFans(n int) fanSet {
	f := make(fanSet, n)
	for i := range f {
		f[i] = i
	}
	return f
}
func (f fanSet) root(i int) int {
	for f[i] != i {
		f[i] = f[f[i]]
		i = f[i]
	}
	return i
}
func (f fanSet) join(a, b int) { f[f.root(b)] = f.root(a) }

func (o inspectorOptions) scan(m *mt.Mesh) (l inspectorLines) {
	if len(m.Indices) == 0 {
		return
	}
	// Keep overlays bounded even for multi-million triangle terrain.
	const maxSegments = 180000
	label := func(p matrix.Vec3, id int) {
		if len(l.labels) < 8192 {
			l.labels = append(l.labels, elementLabel{p, id})
		}
	}
	markerSize := matrix.Float(.001)
	b := matrix.NewVec3MinMax()
	for _, p := range m.Positions {
		b.Min = matrix.Vec3Min(b.Min, p)
		b.Max = matrix.Vec3Max(b.Max, p)
	}
	markerSize = max(markerSize, b.Max.Distance(b.Min)*.003)
	var verts []rendering.Vertex
	if o.TangentVectors || o.TangentSeams {
		verts = publish.Vertices(m)
	}
	for i, p := range m.Positions {
		if o.Indices == "vertex" {
			label(p, i+1)
		}
		if i >= maxSegments {
			continue
		}
		if o.NormalVectors && i < len(m.Normals) {
			l.groups[diagNormalVec].line(p, p.Add(m.Normals[i].Scale(o.NormalLength)))
		}
		if o.TangentVectors {
			l.groups[diagTangentVec].line(p, p.Add(verts[i].Tangent.AsVec3().Scale(o.TangentLength)))
		}
	}
	type edge struct {
		a, b   int
		paired bool
	}
	// Canonicalize identical positions for UV and normal discontinuities.
	// The mesh itself stays split and no attribute buffers are modified.
	weld := make(map[matrix.Vec3]int)
	keys := make([]int, len(m.Positions))
	for i, p := range m.Positions {
		v, ok := weld[p]
		if !ok {
			v = i
			weld[p] = v
		}
		keys[i] = v
	}
	edges := map[[2]int]int{}
	var seen []edge
	var fans, uvFans fanSet
	if o.BowtieVertices {
		fans = newFans(len(m.Indices))
	}
	if o.UVBowties && len(m.UVs) > 0 {
		uvFans = newFans(len(m.Indices))
	}
	draw := func(k int, a, b uint32) {
		if len(l.groups[k].indices) < 2*maxSegments {
			l.groups[k].line(m.Positions[a], m.Positions[b])
		}
	}
	var rawEdges map[[2]uint32]bool
	if o.Indices == "edge" {
		rawEdges = map[[2]uint32]bool{}
	}
	for f := range len(m.Indices) / 3 {
		tri := m.Indices[f*3 : f*3+3]
		if o.Indices == "triangle" || o.Indices == "group" {
			id := f + 1
			if o.Indices == "group" {
				id = sectionID(m, f) + 1
			}
			label(m.Positions[tri[0]].Add(m.Positions[tri[1]]).Add(m.Positions[tri[2]]).Shrink(3), id)
		}
		missing := false
		if o.MissingUVs {
			missing = len(m.UVs) == 0
			if !missing {
				a, b := m.UVs[tri[1]].Subtract(m.UVs[tri[0]]), m.UVs[tri[2]].Subtract(m.UVs[tri[0]])
				missing = matrix.Abs(a[0]*b[1]-a[1]*b[0]) < 1e-12
			}
		}
		for k, a := range tri {
			b := tri[(k+1)%3]
			if missing {
				draw(diagMissing, a, b)
			}
			if rawEdges != nil && len(l.labels) < 8192 {
				key := [2]uint32{min(a, b), max(a, b)}
				if !rawEdges[key] {
					rawEdges[key] = true
					label(m.Positions[a].Add(m.Positions[b]).Scale(.5), len(rawEdges))
				}
			}
			x, y := 3*f+k, 3*f+(k+1)%3
			if keys[a] > keys[b] {
				x, y = y, x
				a, b = b, a
			}
			key := [2]int{keys[a], keys[b]}
			prior, ok := edges[key]
			if !ok {
				if o.Wireframe {
					draw(diagWire, a, b)
				}
				edges[key] = len(seen)
				seen = append(seen, edge{x, y, false})
				continue
			}
			old := &seen[prior]
			old.paired = true
			c, d := m.Indices[old.a], m.Indices[old.b]
			if o.PolygonBorders && sectionID(m, f) != sectionID(m, old.a/3) {
				draw(diagBorder, a, b)
			}
			if o.NormalSeams && len(m.Normals) > 0 && (m.Normals[a] != m.Normals[c] || m.Normals[b] != m.Normals[d]) {
				draw(diagNormal, a, b)
			}
			if o.TangentSeams && (verts[a].Tangent != verts[c].Tangent || verts[b].Tangent != verts[d].Tangent) {
				draw(diagTangent, a, b)
			}
			seam := len(m.UVs) > 0 && (m.UVs[a] != m.UVs[c] || m.UVs[b] != m.UVs[d])
			if o.UVSeams && seam {
				draw(diagUV, a, b)
			}
			if fans != nil {
				fans.join(x, old.a)
				fans.join(y, old.b)
			}
			if uvFans != nil && !seam {
				uvFans.join(x, old.a)
				uvFans.join(y, old.b)
			}
		}
	}
	if o.BoundaryEdges {
		for _, e := range seen {
			if !e.paired {
				draw(diagBoundary, m.Indices[e.a], m.Indices[e.b])
			}
		}
	}
	type fanKey struct {
		vertex int
		uv     matrix.Vec2
	}
	for k, set := range []fanSet{fans, uvFans} {
		if set == nil {
			continue
		}
		first := map[fanKey]int{}
		for i, v := range m.Indices {
			key := fanKey{vertex: keys[v]}
			group := diagBowtie
			if k == 1 {
				key.uv = m.UVs[v]
				group = diagUVBowtie
			}
			r := set.root(i)
			a, ok := first[key]
			if !ok {
				first[key] = r
			} else if a >= 0 && a != r {
				if len(l.groups[group].indices) < maxSegments*2 {
					l.groups[group].marker(m.Positions[v], markerSize)
				}
				first[key] = -1
			}
		}
	}
	return
}

func (v *terrainViewport) rebuildDiagnostics(preview *mt.Mesh) {
	if v.w.op.Tool == "inspect" {
		v.diag.lines = v.diagnostics.scan(preview)
		v.drawDiagnostics(true)
	} else {
		v.diag.lines = inspectorLines{}
		for k := range v.diag.drawings {
			v.diag.drawings[k].clear(v.w.Host)
		}
	}
}

func (v *terrainViewport) drawDiagnostics(force bool) {
	if v.w.op.Tool != "inspect" || v.view == nil || !v.w.Host.HasRenderer() {
		return
	}
	c := v.camera.Camera()
	eye, up, right, target := c.Position(), c.Up(), c.Right(), c.LookAt()
	d := &v.diag
	if !force && d.eye == eye && d.up == up && d.target == target {
		return
	}
	d.eye, d.up, d.target = eye, up, target
	// A screen-space exclusion grid keeps labels legible on dense surfaces.
	forward := cameras.ViewForward(c)
	used := map[[2]int]bool{}
	var digits, shadows previewLines
	for _, x := range d.lines.labels {
		p := x.p.Subtract(eye)
		z := p.Dot(forward)
		if z <= 0 {
			continue
		}
		u, w := p.Dot(right)/z, p.Dot(up)/z
		if matrix.Abs(u) > 1.4 || matrix.Abs(w) > .8 {
			continue
		}
		key := [2]int{int(matrix.Floor(u * 11)), int(matrix.Floor(w * 28))}
		if used[key] {
			continue
		}
		used[key] = true
		digits.number(x.id, x.p, right.Scale(z*.01), up.Scale(z*.01))
		shadows.number(x.id, x.p.Add(right.Subtract(up).Scale(z*.002)), right.Scale(z*.01), up.Scale(z*.01))
	}
	for k, l := range d.lines.groups {
		if k == diagID {
			l = digits
		}
		if k == diagIDShadow {
			l = shadows
		}
		if len(l.vertices) > 0 {
			// Position wire overlays just above the surface, or scale towards the
			// camera along the same perspective rays for the hidden-edge option.
			copyVerts := make([]rendering.Vertex, len(l.vertices))
			copy(copyVerts, l.vertices)
			l.vertices = copyVerts
			for j := range l.vertices {
				p := &l.vertices[j].Position
				delta := p.Subtract(eye)
				scale := matrix.Float(.997 - .0002*matrix.Float(k))
				if k == diagID {
					scale = .93
				} else if k == diagIDShadow {
					scale = .94
				}
				if v.diagnostics.DrawHidden && (k <= diagTangent || k >= diagIDShadow) {
					depth := delta.Dot(forward)
					if depth > 0 {
						scale = min(scale, matrix.Float(c.NearPlane())*(8-.1*matrix.Float(k))/depth)
					}
				}
				*p = eye.Add(delta.Scale(scale))
			}
		}
		v.lines(&d.drawings[k], l, diagColors[k])
	}
}

// Stroke digits in the same render view so viewport captures include IDs.
func (l *previewLines) number(id int, p, right, up matrix.Vec3) {
	masks := [10]byte{63, 6, 91, 79, 102, 109, 125, 7, 127, 111}
	pairs := [7][2]int{{0, 1}, {1, 3}, {3, 5}, {4, 5}, {2, 4}, {0, 2}, {2, 3}}
	text := strconv.Itoa(id)
	p = p.Subtract(right.Scale(matrix.Float(len(text)) * .75))
	for _, digit := range text {
		pts := [6]matrix.Vec3{p.Add(up), p.Add(up).Add(right), p, p.Add(right), p.Subtract(up), p.Subtract(up).Add(right)}
		for k, pair := range pairs {
			if masks[digit-'0']&(1<<k) != 0 {
				l.line(pts[pair[0]], pts[pair[1]])
			}
		}
		p = p.Add(right.Scale(1.5))
	}
}
