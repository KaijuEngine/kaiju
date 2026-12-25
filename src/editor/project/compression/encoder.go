// Copyright (c) 2015-present Brent Farris. MIT License.

package compression

import (
	"context"
	"encoding/binary"
	"image"
	"math"

	"kaijuengine.com/rendering/textures"
)

// Fit one RGB line through each block. Alternate projection onto the line
// with least-squares fitting against the quantized selectors. Expensive work
// stays in the editor, leaving just a packing pass for the player.
func fitBlock(dst []byte, src *image.NRGBA, x, y int) {
	var pixels [16][3]int
	var lo, hi [3]int
	var sum [3]int
	for i := range pixels {
		p := src.Pix[src.PixOffset(min(x+i%4, src.Rect.Dx()-1), min(y+i/4, src.Rect.Dy()-1)):]
		for j := range 3 {
			pixels[i][j] = int(p[j])
			sum[j] += int(p[j])
		}
	}
	var farthest int
	for _, v := range pixels {
		dist := 0
		for j := range 3 {
			d := 16*v[j] - sum[j]
			dist += d * d
		}
		if dist >= farthest {
			farthest = dist
			lo = v
		}
	}
	farthest = 0
	for _, v := range pixels {
		dist := 0
		for j := range 3 {
			d := v[j] - lo[j]
			dist += d * d
		}
		if dist >= farthest {
			farthest = dist
			hi = v
		}
	}
	var packed uint64
	for pass := range 3 {
		var dir, weighted [3]int
		norm := 0
		for j := range 3 {
			dir[j] = hi[j] - lo[j]
			norm += dir[j] * dir[j]
		}
		if norm == 0 {
			break
		}
		s, q := 0, 0
		packed = 0
		for i, v := range pixels {
			dot := (v[0]-lo[0])*dir[0] + (v[1]-lo[1])*dir[1] + (v[2]-lo[2])*dir[2]
			t := max(0, min(15, (dot*15+norm/2)/norm))
			packed |= uint64(t) << (4 * i)
			s += t
			q += t * t
			for j := range 3 {
				weighted[j] += t * v[j]
			}
		}
		denom := 16*q - s*s
		if denom == 0 || pass == 2 {
			break
		}
		for j := range 3 {
			a := q*sum[j] - s*weighted[j]
			b := a + 15*(16*weighted[j]-s*sum[j])
			lo[j] = max(0, min(255, (a+denom/2)/denom))
			hi[j] = max(0, min(255, (b+denom/2)/denom))
		}
	}
	for j := range 3 {
		dst[j] = byte(lo[j])
		dst[j+3] = byte(hi[j])
	}
	binary.LittleEndian.PutUint64(dst[6:], packed)
}

func renormalize(img *image.NRGBA) {
	for p := img.Pix; len(p) > 0; p = p[4:] {
		x, y, z := float64(p[0])-127.5, float64(p[1])-127.5, float64(p[2])-127.5
		scale := 127.5 / math.Sqrt(x*x+y*y+z*z)
		p[0], p[1], p[2] = byte(x*scale+128), byte(y*scale+128), byte(z*scale+128)
	}
}

// Diff is evaluated after packing, including the less precise of the two
// hardware formats. Normals use chord distance between unit vectors.
type Diff struct {
	RMS   float64 `json:"rms"`
	Peak  int     `json:"peak"`
	Angle float64 `json:"normalRmsDegrees,omitempty"`
}

func compare(a, b []byte, normal bool) Diff {
	var d Diff
	var sq int64
	var angle float64
	for i := 0; i < len(a); i += 4 {
		for j := i; j < i+3; j++ {
			err := int(a[j]) - int(b[j])
			d.Peak = max(d.Peak, err, -err)
			sq += int64(err * err)
		}
		if normal {
			x, y, z := float64(a[i])-127.5, float64(a[i+1])-127.5, float64(a[i+2])-127.5
			u, v, w := float64(b[i])-127.5, float64(b[i+1])-127.5, float64(b[i+2])-127.5
			angle += max(0, 2-2*(x*u+y*v+z*w)/math.Sqrt((x*x+y*y+z*z)*(u*u+v*v+w*w)))
		}
	}
	d.RMS = math.Sqrt(float64(sq) / float64(len(a)/4*3))
	d.Angle = math.Sqrt(angle/float64(len(a)/4)) * 180 / math.Pi
	return d
}

func (d Diff) acceptable(compact bool) bool {
	if compact {
		return d.RMS <= 8 && d.Peak <= 112 && d.Angle <= 6
	}
	return d.RMS <= 2.5 && d.Peak <= 32 && d.Angle <= 1.5
}
func encodeBlocks(ctx context.Context, src *image.NRGBA, usage string, compact bool) (*textures.BlockChain, Diff, error) {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	c := &textures.BlockChain{Width: w, Height: h}
	var worst Diff
	for {
		level := make([]byte, textures.BlockBytes(w, h)/16*14)
		i := 0
		for y := 0; y < h; y += 4 {
			if err := ctx.Err(); err != nil {
				return nil, worst, err
			}
			for x := 0; x < w; x += 4 {
				fitBlock(level[i:], src, x, y)
				i += 14
			}
		}
		c.Levels = append(c.Levels, level)
		one := textures.BlockChain{Width: w, Height: h, Levels: [][]byte{level}}
		for _, kind := range []byte{textures.BC7, textures.ASTC} {
			gpu := textures.BlockChain{Width: w, Height: h, Encoding: kind, Levels: one.ForGPU(kind)}
			d := compare(src.Pix, gpu.Pixels(0), usage == "normal")
			worst.RMS = max(worst.RMS, d.RMS)
			worst.Peak = max(worst.Peak, d.Peak)
			worst.Angle = max(worst.Angle, d.Angle)
			if !d.acceptable(compact) {
				return nil, worst, nil
			}
		}
		if w == 1 && h == 1 {
			break
		}
		w, h = max(1, w/2), max(1, h/2)
		src = resample(src, w, h, usage)
	}
	return c, worst, nil
}
