// Copyright (c) 2015-present Brent Farris. MIT License.

// Static diagnostic only. The game cannot update this image.
package main

import (
	"crypto/sha256"
	"fmt"
	"math"
	"os"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/incident"
)

type packing struct {
	pixels                             []byte
	taps, clippedTaps, clippedChannels int
	peak                               float64
}

func texel(q, x, y int) int { return 4 * (256*(16*(q/16)+y) + 16*(q%16) + x) }

func pack(values []matrix.Vec3, levels []uint8) (*packing, error) {
	if len(levels) == 0 || len(levels) > 512 || len(levels)%2 != 0 {
		return nil, fmt.Errorf("unpaired faces or atlas capacity exceeded")
	}
	a := &packing{pixels: make([]byte, 256*256*4)}
	offset := 0
	for q := range len(levels) / 2 {
		n := int(levels[2*q])
		if n < 1 || n > 13 || int(levels[2*q+1]) != n || offset+2*gi.Stride(n) > len(values) || diagonal(values, offset, n) != 0 {
			return nil, fmt.Errorf("cannot pack quad %d with unequal diagonal, density or size", q)
		}
		// Scatter each triangle into the square using its OBJ fan basis.
		for tri := range 2 {
			for i := 0; i <= n; i++ {
				for j := 0; i+j <= n; j++ {
					x, y := i+j, j
					if tri == 1 {
						if j == 0 {
							continue
						} // identical diagonal, already written
						x, y = i, i+j
					}
					at := texel(q, x+1, y+1)
					if a.pixels[at+3] != 0 {
						return nil, fmt.Errorf("overlap on quad %d", q)
					}
					a.pixels[at+3] = 255
					a.taps++
					clipped := false
					for c, v := range values[offset+gi.Index(n, i, j)] {
						t := float64(v)
						if math.IsNaN(t) || math.IsInf(t, 0) {
							return nil, fmt.Errorf("invalid tap on quad %d", q)
						}
						if t < 0 || t > 1 {
							clipped = true
							a.clippedChannels++
						}
						a.peak = max(a.peak, t)
						a.pixels[at+c] = byte(math.Round(255 * min(1, max(0, t))))
					}
					if clipped {
						a.clippedTaps++
					}
				}
			}
			offset += gi.Stride(n)
		}
		// Replicate one ring including all four corners. Other texels stay zero.
		for y := 0; y <= n+2; y++ {
			for x := 0; x <= n+2; x++ {
				src := texel(q, max(1, min(n+1, x)), max(1, min(n+1, y)))
				dst := texel(q, x, y)
				if a.pixels[src+3] != 255 {
					return nil, fmt.Errorf("missing sample on quad %d", q)
				}
				if dst != src {
					copy(a.pixels[dst:dst+4], a.pixels[src:src+4])
				}
			}
		}
	}
	if len(values) != offset {
		return nil, fmt.Errorf("unexpected trailing samples")
	}
	return a, nil
}

// Simulate a normalized bilinear read at LOD zero.
func (a *packing) linear(q, n int, u, v float64) vec {
	s, t := (float64(q%16*16)+1.5+u*float64(n))/256, (float64(q/16*16)+1.5+v*float64(n))/256
	x, y := s*256-.5, t*256-.5
	i, j := int(x), int(y)
	f, g := x-float64(i), y-float64(j)
	read := func(x, y int) vec {
		b := a.pixels[4*(y*256+x):]
		return vec{float64(b[0]) / 255, float64(b[1]) / 255, float64(b[2]) / 255}
	}
	top := read(i, j).Scale(1 - f).Add(read(i+1, j).Scale(f))
	bottom := read(i, j+1).Scale(1 - f).Add(read(i+1, j+1).Scale(f))
	return top.Scale(1 - g).Add(bottom.Scale(g))
}

func (s *scene) exportAtlas(path string) error {
	faces, sample, err := s.inputs(true)
	if err != nil {
		return err
	}
	levels, err := incident.AdaptiveLevels(faces)
	if err != nil {
		return err
	}
	field, err := incident.NewSampledLevels(faces, levels, 32, sample)
	if err != nil {
		return err
	}
	l := probe{frame: 1}.lamp()
	values, _, err := field.Update([]incident.Point{{Position: fp(l.p), Radiance: matrix.Vec3One().Scale(matrix.Float(l.power)), Constant: 1, Linear: .05, Quadratic: .45}})
	if err != nil {
		return err
	}
	a, err := pack(values, levels)
	if err != nil {
		return err
	}
	if len(values) != 6228 || a.peak <= 0 {
		return fmt.Errorf("unexpected idle field")
	}
	// Verify each signed orientation with analytic UVs independent of scatter.
	clamped := append([]matrix.Vec3(nil), values...)
	for i := range clamped {
		for c, v := range clamped[i] {
			clamped[i][c] = max(0, min(1, v))
		}
	}
	worst := 0.
	for q := range len(levels) / 2 {
		n := int(levels[2*q])
		face := [6]int{-1, 1, -2, 2, -3, 3}[q%6]
		k, u, v, sign := axes(face)
		b := s.Parts[q/6]
		for y := 0; y <= 2*n; y++ {
			for x := 0; x <= 2*n; x++ {
				f, g := float64(x)/float64(2*n), float64(y)/float64(2*n)
				point := b.Center
				point[k] += sign * b.Size[k] / 2
				point[u] += sign * (f - .5) * b.Size[u]
				point[v] += (g - .5) * b.Size[v]
				want, bad := s.bilinear(probe{id: q / 6, face: face, point: point}, clamped, levels)
				got := a.linear(q, n, f, g)
				if bad != 0 {
					return fmt.Errorf("incompatible diagonal %d", q)
				}
				for c := range got {
					worst = max(worst, math.Abs(want[c]-got[c]))
				}
			}
		}
	}
	if worst > .5/255+1e-10 {
		return fmt.Errorf("chart placement error %g", worst)
	}
	fmt.Printf("Idle adaptive live, 256x256 RGBA8 linear, 138 quads, %d distinct taps, peak %.8f, clipped taps %d, clipped channels %d, max error after clipping %.8f\n", a.taps, a.peak, a.clippedTaps, a.clippedChannels, worst)
	if err := os.WriteFile(path, a.pixels, 0644); err != nil {
		return err
	}
	fmt.Printf("atlas sha256 %x\n", sha256.Sum256(a.pixels))
	return nil
}
