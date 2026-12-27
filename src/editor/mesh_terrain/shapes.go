package mesh_terrain

import (
	"fmt"
	"math"

	"kaijuengine.com/matrix"
)

// shapeMesh builds welded topology so normal, sculpt and remesh operations
// can cross the seam of a solid. Dimensions are the full local extents.
func shapeMesh(op Operation) (Mesh, error) {
	size := op.Size
	if size == (matrix.Vec3{}) {
		size = matrix.NewVec3XYZ(2)
	}
	if size[0] <= 0 || size[2] <= 0 || !validVector(size) {
		return Mesh{}, fmt.Errorf("%s needs positive width and depth", op.Tool)
	}
	n := op.Segments
	if n == 0 {
		n = 24
	}
	if n < 1 || n >= MaxVertices {
		return Mesh{}, fmt.Errorf("invalid segment count %d", n)
	}
	var m Mesh
	switch op.Tool {
	case "rectangle", "plane", "heightmap":
		nx, nz := n, n
		if op.Tool == "heightmap" {
			r := op.Raster
			if r == nil || checkRasterSize(r.Width, r.Height) != nil || len(r.Values) != r.Width*r.Height {
				return Mesh{}, fmt.Errorf("heightmap requires a valid raster")
			}
			if op.Segments == 0 {
				nx, nz = max(1, r.Width-1), max(1, r.Height-1)
			}
		}
		if op.SegmentsX != 0 {
			nx = op.SegmentsX
		}
		if op.SegmentsZ != 0 {
			nz = op.SegmentsZ
		}
		var err error
		m, err = Grid(size[0], size[2], nx, nz)
		if err != nil {
			return Mesh{}, err
		}
		if op.Tool == "heightmap" {
			for i, uv := range m.UVs {
				m.Positions[i][1] = size[1] * op.Raster.Sample(uv[0], uv[1])
			}
		}
	default:
		if op.Tool == "disc" {
			size[1] = 1
		}
		if size[1] <= 0 || n > 1024 {
			return Mesh{}, fmt.Errorf("shape needs positive height and at most 1024 segments")
		}
		switch op.Tool {
		case "box":
			m = stairMesh(1)
		case "stairs":
			m = stairMesh(n)
		case "disc", "sphere", "cylinder", "capsule", "cone", "torus", "arrow":
			m = latheMesh(op.Tool, max(n, 3))
		default:
			return Mesh{}, fmt.Errorf("unknown shape %q", op.Tool)
		}
		for i, p := range m.Positions {
			m.Positions[i] = p.Multiply(size)
		}
	}
	err := transformMesh(&m, Operation{Delta: op.Center, Rotation: op.Rotation})
	return m, err
}

// Revolve an ordered radius/height profile around +Y. A pole is shared by
// every adjacent triangle. The torus joins the last ring back to the first.
func latheMesh(kind string, n int) Mesh {
	var profile []matrix.Vec2
	bands := max(4, n/2)
	switch kind {
	case "disc":
		profile = []matrix.Vec2{{.5, 0}, {0, 0}}
	case "cylinder":
		profile = []matrix.Vec2{{0, -.5}, {.5, -.5}, {.5, .5}, {0, .5}}
	case "cone":
		profile = []matrix.Vec2{{0, -.5}, {.5, -.5}, {0, .5}}
	case "arrow":
		profile = []matrix.Vec2{{0, -.5}, {.15, -.5}, {.15, .125}, {.5, .125}, {0, .5}}
	case "torus":
		for i := range bands {
			a := 2 * math.Pi * matrix.Float(i) / matrix.Float(bands)
			profile = append(profile, matrix.Vec2{.375 + .125*matrix.Cos(a), .5 * matrix.Sin(a)})
		}
	case "capsule", "sphere":
		capHeight := matrix.Float(.5)
		if kind == "capsule" {
			capHeight = .25
		}
		profile = append(profile, matrix.Vec2{0, -.5})
		for i := 1; i < bands; i++ {
			t := matrix.Float(i) / matrix.Float(bands)
			h := .5 - capHeight
			if t < .5 {
				h = -h
			}
			if kind == "capsule" && i == (bands+1)/2 {
				profile = append(profile, matrix.Vec2{.5, -.25})
				if t > .5 {
					profile = append(profile, matrix.Vec2{.5, .25})
				}
			}
			profile = append(profile, matrix.Vec2{.5 * matrix.Sin(math.Pi*t), h - capHeight*matrix.Cos(math.Pi*t)})
		}
		profile = append(profile, matrix.Vec2{0, .5})
	}
	var m Mesh
	start := make([]uint32, len(profile))
	for j, r := range profile {
		start[j] = uint32(len(m.Positions))
		for i := range n {
			a := 2 * math.Pi * matrix.Float(i) / matrix.Float(n)
			p := matrix.Vec3{r[0] * matrix.Cos(a), r[1], r[0] * matrix.Sin(a)}
			m.Positions = append(m.Positions, p)
			m.UVs = append(m.UVs, matrix.Vec2{.5 + p[0], .5 + p[2]})
			if r[0] == 0 {
				break
			}
		}
	}
	vertex := func(j, i int) uint32 {
		if profile[j][0] == 0 {
			return start[j]
		}
		return start[j] + uint32(i%n)
	}
	for j := range profile {
		k := (j + 1) % len(profile)
		if k == 0 && kind != "torus" {
			break
		}
		for i := range n {
			a, b, c, d := vertex(j, i), vertex(k, i), vertex(j, i+1), vertex(k, i+1)
			if a != c {
				m.Indices = append(m.Indices, a, b, c)
			}
			if b != d {
				m.Indices = append(m.Indices, c, b, d)
			}
		}
	}
	return m
}

// Adjacent steps share both riser corners. The two side walls are
// triangulated up to those corners to avoid T-junctions.
func stairMesh(n int) Mesh {
	var m Mesh
	pair := func(y, z matrix.Float) uint32 {
		id := uint32(len(m.Positions))
		for _, x := range []matrix.Float{-.5, .5} {
			m.Positions = append(m.Positions, matrix.Vec3{x, y - .5, z - .5})
			m.UVs = append(m.UVs, matrix.Vec2{x + .5, z})
		}
		return id
	}
	span := func(a, b uint32) { m.Indices = append(m.Indices, a, b, a+1, a+1, b, b+1) }
	side := func(a, b, c uint32) { m.Indices = append(m.Indices, a, c, b, a+1, b+1, c+1) }
	base := pair(0, 0)
	prev := base
	for i := range n {
		z0, z1 := matrix.Float(i)/matrix.Float(n), matrix.Float(i+1)/matrix.Float(n)
		front, back, end := pair(z1, z0), pair(z1, z1), pair(0, z1)
		span(prev, front)
		span(front, back)
		span(end, base)
		if prev != base {
			side(base, prev, back)
		}
		side(prev, front, back)
		side(base, back, end)
		base, prev = end, back
	}
	span(prev, base)
	return m
}
