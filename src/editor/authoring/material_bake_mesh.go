// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"context"
	"errors"
	"fmt"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func (d *Document) bakeMeshInputs(ctx context.Context, r ms.BakeRecipe, deps map[string]string, fields []m.Field) ([][]float32, []byte, error) {
	if r.Clip == "" {
		verts, idx, err := d.StudioBakeMesh(r.Mesh, deps)
		if err != nil {
			return nil, nil, err
		}
		return bakeGeometry(ctx, verts, idx, r, fields)
	}
	mesh, err := d.bakeProjectMesh(r.Mesh, deps)
	if err != nil {
		return nil, nil, err
	}
	rig, err := NewStudioRig(&mesh)
	if err != nil {
		return nil, nil, err
	}
	verts, _ := rendering.BuildSkinBlends(mesh.Verts, mesh.AdditionalWeights, len(mesh.Joints))
	return bakeClip(ctx, verts, mesh.Indexes, rig, r, fields)
}

func meshChannels(fields []m.Field, width, height int) [][]float32 {
	channels := make([][]float32, len(fields))
	for i := range fields {
		channels[i] = make([]float32, width*height*4)
	}
	return channels
}

// Keep static inputs compact even when the shader clock drives a flipbook.
func bakeGeometry(ctx context.Context, verts []rendering.Vertex, idx []uint32, r ms.BakeRecipe, fields []m.Field) ([][]float32, []byte, error) {
	return bakePose(ctx, verts, verts, idx, r, fields)
}

func bakePose(ctx context.Context, verts, posed []rendering.Vertex, idx []uint32, r ms.BakeRecipe, fields []m.Field) ([][]float32, []byte, error) {
	channels := meshChannels(fields, r.Width, r.Height)
	covered, err := rasterBakeUV(ctx, verts, idx, r, func(i, t int, weights matrix.Vec3) error {
		return interpolateBake(channels, fields, i, verts, posed, idx[t:], weights)
	})
	return channels, covered, err
}

// Skinning leaves UVs unchanged. Rasterize ownership and interpolation weights
// once, then reuse them for every pose, including overlapping UV islands.
func bakeClip(ctx context.Context, verts []rendering.Vertex, idx []uint32, rig *StudioRig, r ms.BakeRecipe, fields []m.Field) ([][]float32, []byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if err := r.Normalize(); err != nil {
		return nil, nil, err
	}
	frames := max(1, r.Frames)
	if len(verts) > (32<<20)/frames {
		return nil, nil, errors.New("clip bake exceeds 32 million vertex samples, reduce frame count or mesh detail")
	}
	var posed []rendering.Vertex
	pose := func(frame int) error {
		palette, err := rig.Sample(r.Clip, r.FrameTime(frame), r.LoopClip, r.RootMotion)
		if err != nil {
			return err
		}
		posed, err = StudioSkin(posed, verts, palette)
		return err
	}
	if err := pose(0); err != nil {
		return nil, nil, err
	}
	if frames == 1 {
		return bakePose(ctx, verts, posed, idx, r, fields)
	}
	type surfacePoint struct {
		triangle uint32
		weights  matrix.Vec3
	}
	points := make([]surfacePoint, r.Width*r.Height)
	covered, err := rasterBakeUV(ctx, verts, idx, r, func(i, t int, weights matrix.Vec3) error {
		points[i] = surfacePoint{uint32(t), weights}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	w, h := r.AtlasSize()
	channels := meshChannels(fields, w, h)
	// The shader clock repeats the last frame in unused cells. Reuse the
	// last evaluated pose there as well, without advancing the clip.
	for cell := 0; cell < (h/r.Height)*r.Columns; cell++ {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if cell > 0 && cell < frames {
			if err := pose(cell); err != nil {
				return nil, nil, fmt.Errorf("frame %d: %w", cell, err)
			}
		}
		offset := (cell/r.Columns)*r.Height*w + (cell%r.Columns)*r.Width
		for i, p := range points {
			if i%4096 == 0 && ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			if covered[i] == 0 {
				continue
			}
			dst := offset + (i/r.Width)*w + i%r.Width
			if err := interpolateBake(channels, fields, dst, verts, posed, idx[p.triangle:], p.weights); err != nil {
				return nil, nil, err
			}
		}
	}
	return channels, covered, nil
}

func interpolateBake(channels [][]float32, fields []m.Field, dst int, verts, posed []rendering.Vertex, triangle []uint32, weights matrix.Vec3) error {
	f, g, k := weights[0], weights[1], weights[2]
	for j, field := range fields {
		// Object-space extrusion reads the original normal before skinning.
		source := posed
		if field.Type == m.ObjectNormal {
			source = verts
		}
		a, b, c := &source[triangle[0]], &source[triangle[1]], &source[triangle[2]]
		var value matrix.Vec4
		switch field.Type {
		case m.ObjectPosition:
			pos := a.Position.Scale(f).Add(b.Position.Scale(g)).Add(c.Position.Scale(k))
			copy(value[:], pos[:])
		case m.WorldNormal, m.ObjectNormal:
			n := a.Normal.Scale(f).Add(b.Normal.Scale(g)).Add(c.Normal.Scale(k))
			if n.Dot(n) < 1e-16 {
				n = b.Position.Subtract(a.Position).Cross(c.Position.Subtract(a.Position))
				if n.Dot(n) < 1e-16 {
					return errors.New("mesh bake encountered an undefined surface normal")
				}
			}
			n = n.Normal()
			copy(value[:], n[:])
		case m.Vec4:
			for ch := range value {
				ac, bc, cc := matrix.Float(a.Color[ch]), matrix.Float(b.Color[ch]), matrix.Float(c.Color[ch])
				value[ch] = min(max(ac, bc, cc), max(min(ac, bc, cc), ac*f+bc*g+cc*k))
			}
		default:
			return fmt.Errorf("unsupported geometry input %q", field.Name)
		}
		for n, v := range value {
			channels[j][4*dst+n] = float32(v)
		}
	}
	return nil
}

// Overlaps choose the first covering triangle, matching Studio paint ownership.
func rasterBakeUV(ctx context.Context, verts []rendering.Vertex, idx []uint32, r ms.BakeRecipe, visit func(pixel, triangle int, weights matrix.Vec3) error) ([]byte, error) {
	w, h := r.Width, r.Height
	origin, tiles := r.UVRegion()
	local := func(p matrix.Vec2) matrix.Vec2 {
		return matrix.Vec2{(p[0] - matrix.Float(origin[0])) / matrix.Float(tiles[0]), (p[1] - matrix.Float(origin[1])) / matrix.Float(tiles[1])}
	}
	if len(idx) == 0 || len(idx)%3 != 0 || len(idx) > 3*524288 {
		return nil, errors.New("mesh bake requires 1..524288 triangles")
	}
	covered := make([]byte, w*h)
	total, budget := 0, 128<<20
	cross := func(a, b, c matrix.Vec2) matrix.Float { return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0]) }
	bounds := func(a, b, c matrix.Float, n int) (int, int) {
		size := matrix.Float(n)
		return int(min(1, max(0, min(a, b, c))) * size), int(matrix.Ceil(max(0, min(1, max(a, b, c))) * size))
	}
	for t := 0; t < len(idx); t += 3 {
		if uint64(max(idx[t], idx[t+1], idx[t+2])) >= uint64(len(verts)) {
			return nil, errors.New("mesh bake index out of range")
		}
		a, b, c := &verts[idx[t]], &verts[idx[t+1]], &verts[idx[t+2]]
		u, v, z := local(a.UV0), local(b.UV0), local(c.UV0)
		if !(min(u[0], v[0], z[0], u[1], v[1], z[1]) >= -65536 && max(u[0], v[0], z[0], u[1], v[1], z[1]) <= 65536) {
			return nil, errors.New("invalid or extreme mesh UVs")
		}
		area := cross(u, v, z)
		if matrix.Abs(area) < 1e-10 {
			continue
		}
		x0, x1 := bounds(u[0], v[0], z[0], w)
		y0, y1 := bounds(u[1], v[1], z[1], h)
		budget -= (x1 - x0) * (y1 - y0)
		if budget < 0 {
			return nil, errors.New("mesh bake UV coverage budget exceeded")
		}
		for y := y0; y < y1; y++ {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			for x := x0; x < x1; x++ {
				i := y*w + x
				if covered[i] != 0 {
					continue
				}
				p := matrix.Vec2{(matrix.Float(x) + .5) / matrix.Float(w), (matrix.Float(y) + .5) / matrix.Float(h)}
				f, g, k := cross(v, z, p)/area, cross(z, u, p)/area, cross(u, v, p)/area
				if min(f, g, k) < -1e-6 {
					continue
				}
				// Roundoff near shared edges must not push a unit vertex
				// tint above one during UNORM encoding.
				f, g, k = max(0, f), max(0, g), max(0, k)
				sum := f + g + k
				f, g, k = f/sum, g/sum, k/sum
				covered[i] = 1
				total++
				if err := visit(i, t, matrix.Vec3{f, g, k}); err != nil {
					return nil, err
				}
			}
		}
	}
	if total == 0 {
		return nil, errors.New("mesh bake has no covered UV texels, check the unwrap or increase the resolution")
	}
	return covered, nil
}
