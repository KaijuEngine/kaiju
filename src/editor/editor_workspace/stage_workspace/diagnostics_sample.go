package stage_workspace

import (
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// A fixed sample lattice keeps overdraw comparable across viewport sizes.
// Count primitive coverage before depth and fragment discard. This includes
// transparent texels, which still run the fragment shader.
const sampleW, sampleH = 48, 27

type sampleCell struct{ hits, last int }
type coverageGrid struct {
	pixels            [sampleH][sampleW]sampleCell
	tested, triangles int
	column, row       int
	stack             []int
	incomplete        bool
}

func edge2(a, b, p matrix.Vec2) matrix.Float {
	return (b[0]-a[0])*(p[1]-a[1]) - (b[1]-a[1])*(p[0]-a[0])
}

// Include only one direction of a shared edge. Without this rule a quad's
// diagonal is counted twice whenever it passes through a sample center.
func covers(a, b, p matrix.Vec2) bool {
	v := edge2(a, b, p)
	return v > 0 || v == 0 && (a[1] < b[1] || a[1] == b[1] && a[0] > b[0])
}

func (g *coverageGrid) add(a, b, c matrix.Vec2, index int) {
	area := edge2(a, b, c)
	if area == 0 {
		return
	}
	if area < 0 {
		b, c = c, b
	}
	x0, x1 := max(0, int(matrix.Floor(min(a[0], b[0], c[0])))), min(sampleW-1, int(matrix.Floor(max(a[0], b[0], c[0]))))
	y0, y1 := max(0, int(matrix.Floor(min(a[1], b[1], c[1])))), min(sampleH-1, int(matrix.Floor(max(a[1], b[1], c[1]))))
	if x1 < x0 || y1 < y0 {
		return
	}
	g.tested += (x1 - x0 + 1) * (y1 - y0 + 1)
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			p := matrix.Vec2{matrix.Float(x) + .5, matrix.Float(y) + .5}
			if covers(a, b, p) && covers(b, c, p) && covers(c, a, p) {
				cell := &g.pixels[y][x]
				if x == g.column && y == g.row && (cell.hits == 0 || cell.last != index) {
					g.stack = append(g.stack, index+1)
				}
				cell.hits++
				cell.last = index
			}
		}
	}
}

type diagnosticCamera struct {
	view, projection matrix.Mat4
	size             matrix.Vec2
}

func newDiagnosticCamera(cam cameras.Camera, size matrix.Vec2) diagnosticCamera {
	return diagnosticCamera{cam.View(), cam.Projection(), size}
}
func (d diagnosticCamera) project(world matrix.Vec3) matrix.Vec2 {
	p, _ := matrix.Mat4ToScreenSpace(world, d.view, d.projection, matrix.Vec4{0, 0, d.size[0], d.size[1]})
	if d.projection[matrix.Mat4x1y1] < 0 {
		p[1] = d.size[1] - p[1]
	}
	return p.AsVec2()
}

// Sample the same model records as this view's queued draw. CPU particles
// use their billboard envelope. GPU-produced vertices are not read back.
func (g *coverageGrid) rasterize(cam diagnosticCamera, rows []rendering.WorldBatch, wire func(a, b, c matrix.Vec2)) {
	scale := matrix.Vec2{sampleW / cam.size[0], sampleH / cam.size[1]}
	tile := func(p matrix.Vec2) matrix.Vec2 { return matrix.Vec2{p[0] * scale[0], p[1] * scale[1]} }
	for idx, row := range rows {
		draw := func(a, b, c matrix.Vec3) bool {
			if g.triangles >= 100000 || g.tested >= 1000000 {
				g.incomplete = true
				return false
			}
			g.triangles++
			p, q, r := cam.project(a), cam.project(b), cam.project(c)
			g.add(tile(p), tile(q), tile(r), idx)
			if wire != nil {
				wire(p, q, r)
			}
			return true
		}
		if len(row.Models)+len(row.Sprites) < row.Instances {
			g.incomplete = true
		}
		for _, model := range row.Models {
			for i := 0; i+2 < len(row.Indices); i += 3 {
				at := func(off int) matrix.Vec3 { return model.TransformPoint(row.Points[row.Indices[i+off]]) }
				if !draw(at(0), at(1), at(2)) {
					return
				}
			}
		}
		for _, p := range row.Sprites {
			a := p.Position.Add(matrix.Vec3{-.5 * p.Width, -.5 * p.Height, 0})
			b := a.Add(matrix.Vec3{p.Width, 0, 0})
			c := b.Add(matrix.Vec3{0, p.Height, 0})
			d := a.Add(matrix.Vec3{0, p.Height, 0})
			if !draw(a, b, c) || !draw(a, c, d) {
				return
			}
		}
	}
}

type DiagnosticReport struct {
	Mode           string                          `json:"mode"`
	Batches        int                             `json:"batches"`
	Transparent    int                             `json:"transparent"`
	BindingChanges int                             `json:"bindingChanges"`
	Instances      int                             `json:"instances"`
	Vertices       int                             `json:"vertices"`
	Triangles      int                             `json:"triangles"`
	Textures       int                             `json:"textures"`
	TextureChanges int                             `json:"textureChanges"`
	CoveredSamples int                             `json:"coveredSamples"`
	MeanCoverage   matrix.Float                    `json:"meanCoverage"`
	PeakCoverage   int                             `json:"peakCoverage"`
	Incomplete     bool                            `json:"incomplete"`
	Outlines       int                             `json:"outlines"`
	Edges          int                             `json:"edges"`
	Layer          int32                           `json:"layer"`
	Probe          matrix.Vec2                     `json:"probe"`
	Lights         []rendering.Light2DContribution `json:"lights,omitempty"`
	Rows           []rendering.WorldBatch          `json:"rows,omitempty"`
	CursorBatches  []int                           `json:"cursorBatches,omitempty"`
}

func (g *coverageGrid) report(rows []rendering.WorldBatch) (r DiagnosticReport) {
	r.Rows = rows
	r.CursorBatches = g.stack
	r.Incomplete = g.incomplete
	r.Batches = len(rows)
	textures := map[string]bool{}
	for i, b := range rows {
		if b.Texture != "" {
			textures[b.Texture] = true
		}
		if b.Transparent {
			r.Transparent++
		}
		r.Vertices += b.Vertices
		r.Triangles += b.Triangles
		r.Instances += b.Instances
		if i > 0 {
			if rows[i-1].Binding != b.Binding {
				r.BindingChanges++
			}
			if rows[i-1].Texture != b.Texture {
				r.TextureChanges++
			}
		}
	}
	r.Textures = len(textures)
	sum := 0
	for y := range g.pixels {
		for _, p := range g.pixels[y] {
			if p.hits == 0 {
				continue
			}
			sum += p.hits
			r.PeakCoverage = max(r.PeakCoverage, p.hits)
			r.CoveredSamples++
		}
	}
	r.MeanCoverage = matrix.Float(sum) / matrix.Float(max(1, r.CoveredSamples))
	return
}
