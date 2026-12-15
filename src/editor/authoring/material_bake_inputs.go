// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"context"
	"errors"
	"fmt"
	"slices"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	m "kaijuengine.com/materials"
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
		var err error
		inputs, covered, err = d.bakeMeshInputs(ctx, r, deps, p.Reflection.Fields)
		if err != nil {
			return nil, err
		}
		target.AnimatedMesh = r.Clip != "" && r.Frames > 1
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
		if err := padUVIslands(ctx, pixels, covered, r.Width, r.Height, w, h, r.MeshPadding()); err != nil {
			return nil, err
		}
	}
	return pixels, nil
}

// padUVIslands copies each gutter texel from its nearest covered texel.
// A separable squared Euclidean distance transform keeps the work linear
// in the frame area even for a wide gutter. Only ownership is shared by
// the frames. RGBA always comes from the current frame, without blending.
func padUVIslands(ctx context.Context, pixels []float32, mask []byte, w, h, aw, ah, radius int) error {
	if !slices.Contains(mask, 0) {
		return ctx.Err()
	}
	// Distance to coverage above, capped one pixel outside the gutter.
	// The recipe limits the radius to 32, so one byte per pixel suffices.
	above := make([]byte, len(mask))
	for y := range h {
		if err := ctx.Err(); err != nil {
			return err
		}
		for x := range w {
			i := y*w + x
			if mask[i] == 0 {
				if y == 0 || int(above[i-w]) >= radius {
					above[i] = byte(radius + 1)
				} else {
					above[i] = above[i-w] + 1
				}
			}
		}
	}
	below := make([]int, w)
	for x := range below {
		below[x] = h + radius
	}
	type site struct{ x, y, cost, start int }
	row := make([]site, 0, w)
	for y := h - 1; y >= 0; y-- {
		if err := ctx.Err(); err != nil {
			return err
		}
		row = row[:0]
		for x := range w {
			dy := -int(above[y*w+x])
			if dy == 0 {
				below[x] = y
			} else if below[x]-y < -dy {
				dy = below[x] - y
			}
			if dy < -radius {
				continue
			}
			// At column u the squared distance is u² - 2*x*u + cost.
			// Keep only the sites winning some interval of this row.
			s := site{x: x, y: y + dy, cost: x*x + dy*dy}
			for len(row) > 0 {
				last := row[len(row)-1]
				delta, divisor := s.cost-last.cost, 2*(x-last.x)
				if s.y >= last.y {
					delta++ // Prefer the first source in row-major order on ties.
				}
				first := (delta + divisor - 1) / divisor
				if first > last.start {
					s.start = first
					break
				}
				row = row[:len(row)-1]
			}
			if s.start < w {
				row = append(row, s)
			}
		}
		current := 0
		for x := range w {
			if mask[y*w+x] != 0 {
				continue
			}
			for current+1 < len(row) && row[current+1].start <= x {
				current++
			}
			offset := 0
			if len(row) > 0 {
				dx, dy := row[current].x-x, row[current].y-y
				if dx*dx+dy*dy <= radius*radius {
					offset = (dy*aw + dx) * 4
				}
			}
			for fy := 0; fy < ah; fy += h {
				for fx := 0; fx < aw; fx += w {
					start := ((fy+y)*aw + fx + x) * 4
					dst := pixels[start : start+4]
					if offset == 0 {
						// Even with zero padding, discard undefined results
						// such as normalize(0) outside the mesh.
						clear(dst)
						continue
					}
					src := start + offset
					copy(dst, pixels[src:src+4])
				}
			}
		}
	}
	return nil
}
