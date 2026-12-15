// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"context"
	"errors"
	"fmt"
	"slices"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// evaluateBake stages only the resources that survived graph optimization.
// Ordinary samples use level zero. Explicit LOD reads get an independent mip
// chain, avoiding the cost of pyramids for ordinary procedural bakes.
func (d *Document) evaluateBake(ctx context.Context, p m.Program, r ms.BakeRecipe, deps map[string]string) ([]float32, error) {
	w, h := r.AtlasSize()
	target := m.BakeGLSL{Width: r.Width, Height: r.Height, AtlasWidth: w, Images: map[string]m.BakeImage{}, Nearest: map[[2]string]bool{}}
	var inputs [][]float32
	var covered []byte
	if len(p.Reflection.Fields) > 0 {
		verts, idx, err := d.StudioBakeMesh(r.Mesh, deps)
		if err != nil {
			return nil, err
		}
		inputs, covered, err = bakeGeometry(ctx, verts, idx, r, p.Reflection.Fields)
		if err != nil {
			return nil, err
		}
	}
	assets := map[string]string{}
	for _, res := range p.Reflection.Resources {
		assets[res.Name] = res.Asset
	}
	needsMip := map[string]bool{}
	samplers := map[string][]string{}
	ops := p.Modules[0].Instructions
	for _, ins := range ops {
		if ins.Op != "sample_level" {
			continue
		}
		tex, samp := ops[ins.Args[0]].Name, ops[ins.Args[1]].Name
		lod := ops[ins.Args[3]]
		if lod.Op != "const" || lod.Value[0] > 0 {
			needsMip[tex] = true
		}
		samplers[tex] = append(samplers[tex], samp)
	}
	// Bound CPU staging and the corresponding coherent Vulkan allocation.
	budget := 16 << 20
	for _, res := range p.Reflection.Resources {
		if res.Type == m.Sampler {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		image, err := d.bakeTexture(res.Asset, deps, min(8<<20, budget), true)
		if err != nil {
			return nil, fmt.Errorf("bake texture %s: %w", res.Name, err)
		}
		for _, sampler := range samplers[res.Name] {
			target.Nearest[[2]string{res.Name, sampler}] = image.sampling(assets[sampler]) == "nearest"
		}
		img := m.BakeImage{Width: image.width, Height: image.height, Levels: 1, Gray: image.components() == 1}
		count := image.width * image.height
		if needsMip[res.Name] {
			for x, y := image.width, image.height; x > 1 || y > 1; {
				x, y = max(1, x/2), max(1, y/2)
				count += x * y
				img.Levels++
			}
		}
		values := count * image.components()
		cost := (values + 3) / 4
		if cost > budget || cost > 8<<20 {
			return nil, errors.New("bake texture staging exceeds 128 MiB per image or 256 MiB total")
		}
		budget -= cost
		buf := slices.Grow(image.pixels, values-len(image.pixels))
		for i := 1; i < img.Levels; i++ {
			image, err = image.resize(ctx, max(1, image.width/2), max(1, image.height/2))
			if err != nil {
				return nil, err
			}
			buf = append(buf, image.pixels...)
		}
		target.Images[res.Name] = img
		inputs = append(inputs, buf)
	}
	pixels, err := dispatchBake(ctx, p, target, h, inputs)
	if err != nil {
		return nil, err
	}
	if covered != nil {
		if err := padUVIslands(ctx, pixels, covered, r.Width, r.Height, w, h); err != nil {
			return nil, err
		}
	}
	return pixels, nil
}

// bakeGeometry evaluates attributes at texel centers in the imported mesh's
// rest pose, using an identity model matrix. Overlaps choose the first
// covering triangle, matching Studio's UV painting ownership convention.
func bakeGeometry(ctx context.Context, verts []rendering.Vertex, idx []uint32, r ms.BakeRecipe, fields []m.Field) ([][]float32, []byte, error) {
	w, h := r.Width, r.Height
	origin, tiles := r.UVRegion()
	local := func(p matrix.Vec2) matrix.Vec2 {
		return matrix.Vec2{(p[0] - matrix.Float(origin[0])) / matrix.Float(tiles[0]), (p[1] - matrix.Float(origin[1])) / matrix.Float(tiles[1])}
	}
	if len(idx) == 0 || len(idx)%3 != 0 || len(idx) > 3*524288 {
		return nil, nil, errors.New("mesh bake requires 1..524288 triangles")
	}
	channels := make([][]float32, len(fields))
	for i := range fields {
		channels[i] = make([]float32, w*h*4)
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
			return nil, nil, errors.New("mesh bake index out of range")
		}
		a, b, c := &verts[idx[t]], &verts[idx[t+1]], &verts[idx[t+2]]
		u, v, z := local(a.UV0), local(b.UV0), local(c.UV0)
		if !(min(u[0], v[0], z[0], u[1], v[1], z[1]) >= -65536 && max(u[0], v[0], z[0], u[1], v[1], z[1]) <= 65536) {
			return nil, nil, errors.New("invalid or extreme mesh UVs")
		}
		area := cross(u, v, z)
		if matrix.Abs(area) < 1e-10 {
			continue
		}
		x0, x1 := bounds(u[0], v[0], z[0], w)
		y0, y1 := bounds(u[1], v[1], z[1], h)
		budget -= (x1 - x0) * (y1 - y0)
		if budget < 0 {
			return nil, nil, errors.New("mesh bake UV coverage budget exceeded")
		}
		for y := y0; y < y1; y++ {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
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
				for j, field := range fields {
					var value matrix.Vec4
					switch field.Type {
					case m.ObjectPosition:
						pos := a.Position.Scale(f).Add(b.Position.Scale(g)).Add(c.Position.Scale(k))
						copy(value[:], pos[:])
					case m.WorldNormal:
						n := a.Normal.Scale(f).Add(b.Normal.Scale(g)).Add(c.Normal.Scale(k))
						if n.Dot(n) < 1e-16 {
							n = b.Position.Subtract(a.Position).Cross(c.Position.Subtract(a.Position))
							if n.Dot(n) < 1e-16 {
								return nil, nil, errors.New("mesh bake encountered an undefined surface normal")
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
						return nil, nil, fmt.Errorf("unsupported geometry input %q", field.Name)
					}
					for n, v := range value {
						channels[j][4*i+n] = float32(v)
					}
				}
			}
		}
	}
	if total == 0 {
		return nil, nil, errors.New("mesh bake has no covered UV texels, check the unwrap or increase the resolution")
	}
	return channels, covered, nil
}

// Uncovered texels can have undefined intermediate values (e.g. normalize(0)).
// Fill a two-texel gutter from neighboring surfaces, without crossing frames.
func padUVIslands(ctx context.Context, pixels []float32, mask []byte, w, h, aw, ah int) error {
	for pass := byte(1); pass <= 2; pass++ {
		for i, v := range mask {
			if i%w == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			if v != 0 {
				continue
			}
			x, y := i%w, i/w
			srcX, srcY := -1, -1
			for _, d := range [8][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}, {1, 1}, {-1, -1}, {1, -1}, {-1, 1}} {
				nx, ny := x+d[0], y+d[1]
				if nx < 0 || nx >= w || ny < 0 || ny >= h || mask[ny*w+nx] != pass {
					continue
				}
				srcX, srcY = nx, ny
				mask[i] = pass + 1
				break
			}
			for fy := 0; fy < ah; fy += h {
				for fx := 0; fx < aw; fx += w {
					start := ((fy+y)*aw + fx + x) * 4
					dst := pixels[start : start+4]
					if srcX < 0 {
						clear(dst)
						continue
					}
					src := ((fy+srcY)*aw + fx + srcX) * 4
					copy(dst, pixels[src:src+4])
				}
			}
		}
	}
	return nil
}
