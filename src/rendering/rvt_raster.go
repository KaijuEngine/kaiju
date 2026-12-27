// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"fmt"
	"image"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/terrainvt"
)

const (
	rvtRasterShader  = "rvt_raster.comp.spv"
	rvtPageWords     = 12
	rvtTriangleWords = 38
	rvtBinSize       = 8
	rvtMaxStorage    = 64 << 20
	// Bound projected work as well as bytes. Dense cliffs can overlap
	// in XZ, so a small triangle buffer can still imply a very long draw.
	rvtBinReferences = 1 << 18 // 16M candidate tests across 8x8 workgroups
	rvtBinDepth      = 4096
	rvtGraphOps      = 32 << 20
)

var errRVTBatchSize = errors.New("RVT batch exceeds GPU raster limits")

// All offsets are in uint32 words. The geometry stream contains one header
// per page, followed by triangle records, bin headers and references. One
// triangle can contribute to many bins/pages without duplicating its data.
type rvtRasterBatch struct {
	input, writers    []uint32
	outputWords       int
	groups            [3]uint32
	triangles         map[*terrainvt.Triangle]uint32
	programs          map[*terrainvt.GPUWriter]uint32
	limit             int
	binRefs, graphOps int
}

func packRVTPages(pages []terrainvt.RenderPage, bytes uint32) (*rvtRasterBatch, error) {
	limit := int(min(bytes, rvtMaxStorage)) / 4
	if len(pages) == 0 || len(pages) > 64 || len(pages)*rvtPageWords > limit {
		return nil, errRVTBatchSize
	}
	b := &rvtRasterBatch{
		input:     make([]uint32, len(pages)*rvtPageWords),
		writers:   []uint32{0},
		triangles: make(map[*terrainvt.Triangle]uint32),
		programs:  make(map[*terrainvt.GPUWriter]uint32),
		limit:     limit,
	}
	b.groups[2] = uint32(len(pages))
	refs := 0
	for i, p := range pages {
		refs += len(p.Triangles)
		if refs > 131072 {
			return nil, errRVTBatchSize
		}
		if err := b.page(i, p); err != nil {
			return nil, err
		}
	}
	return b, nil
}

func rvtFloat(x matrix.Float) uint32 { return math.Float32bits(float32(x)) }

func (b *rvtRasterBatch) triangle(t *terrainvt.Triangle) (uint32, error) {
	if offset, ok := b.triangles[t]; ok {
		return offset, nil
	}
	if len(b.input)+rvtTriangleWords > b.limit {
		return 0, errRVTBatchSize
	}
	var writer uint32
	if w := t.GPUWriter; w != nil {
		if w.Unsupported != "" {
			return 0, fmt.Errorf("RVT writer unavailable on GPU: %s", w.Unsupported)
		}
		if len(w.Words) == 0 {
			return 0, errors.New("empty RVT writer")
		}
		writer = b.programs[w]
		if writer == 0 {
			if err := w.Validate(); err != nil {
				return 0, err
			}
			if len(w.Words) > b.limit-len(b.writers) {
				return 0, errRVTBatchSize
			}
			writer = uint32(len(b.writers))
			b.programs[w] = writer
			b.writers = append(b.writers, w.Words...)
		}
	} else if t.Writer != nil {
		return 0, errors.New("custom CPU RVT writer")
	}
	offset := uint32(len(b.input))
	b.triangles[t] = offset
	b.input = append(b.input, uint32(t.Priority), writer)
	for i, p := range t.P {
		n, uv, c := t.Normal[i], t.UV[i], t.Color[i]
		b.input = append(b.input, rvtFloat(p[0]), rvtFloat(p[1]), rvtFloat(p[2]), rvtFloat(uv[0]),
			rvtFloat(n[0]), rvtFloat(n[1]), rvtFloat(n[2]), rvtFloat(uv[1]),
			rvtFloat(c[0]), rvtFloat(c[1]), rvtFloat(c[2]), rvtFloat(c[3]))
	}
	return offset, nil
}

func (b *rvtRasterBatch) page(index int, p terrainvt.RenderPage) error {
	if p.Tile == nil || p.Extended != nil && p.Surface == nil || p.Lo.IsNaN() || p.Hi.IsNaN() || p.Lo.IsInf(0) || p.Hi.IsInf(0) {
		return errors.New("invalid RVT page or bounds")
	}
	for i := range p.Lo {
		if !(p.Hi[i] > p.Lo[i]) {
			return errors.New("empty RVT volume")
		}
	}
	w, h := p.Tile.Rect.Dx(), p.Tile.Rect.Dy()
	if w <= 0 || h <= 0 || w > 272 || h > 272 {
		return errRVTBatchSize
	}
	layers := 0
	for _, dst := range []*image.NRGBA{p.Tile, p.Surface, p.Extended} {
		if dst == nil {
			break
		}
		if dst.Rect.Dx() != w || dst.Rect.Dy() != h || dst.Stride < w*4 ||
			len(dst.Pix) < w*4 || (len(dst.Pix)-w*4)/dst.Stride < h-1 {
			return errors.New("incompatible RVT output plane")
		}
		layers++
	}
	if b.outputWords+w*h*layers > b.limit {
		return errRVTBatchSize
	}
	cols, rows := (w+rvtBinSize-1)/rvtBinSize, (h+rvtBinSize-1)/rvtBinSize
	b.groups[0] = max(b.groups[0], uint32(cols))
	b.groups[1] = max(b.groups[1], uint32(rows))
	if len(b.input)+cols*rows*2 > b.limit {
		return errRVTBatchSize
	}
	header := b.input[index*rvtPageWords:][:rvtPageWords]
	for i := range p.Lo {
		header[i], header[i+4] = rvtFloat(p.Lo[i]), rvtFloat(p.Hi[i])
	}
	header[3], header[7] = uint32(w), uint32(h)
	header[8], header[9], header[11] = uint32(layers), uint32(b.outputWords), uint32(cols)
	b.outputWords += w * h * layers
	// Binning is conservative. Coverage, interpolation, the graph and
	// depth selection all run on the GPU. Preserve source order per bin.
	bins := make([][]uint32, cols*rows)
	refs := 0
	pixel := func(pos matrix.Float, axis, extent int) int {
		f := (float64(pos) - float64(p.Lo[axis])) / (float64(p.Hi[axis]) - float64(p.Lo[axis]))
		return min(int(max(0.0, min(1.0, f))*float64(extent)), extent-1)
	}
	for _, t := range p.Triangles {
		if t == nil {
			return errors.New("nil RVT triangle")
		}
		a, c, d := t.P[0], t.P[1], t.P[2]
		if a.IsNaN() || c.IsNaN() || d.IsNaN() || a.IsInf(0) || c.IsInf(0) || d.IsInf(0) {
			continue
		}
		left, right := min(a[0], c[0], d[0]), max(a[0], c[0], d[0])
		near, far := min(a[2], c[2], d[2]), max(a[2], c[2], d[2])
		if right < p.Lo[0] || left > p.Hi[0] || far < p.Lo[2] || near > p.Hi[2] {
			continue
		}
		area := (float64(c[2])-float64(a[2]))*(float64(d[0])-float64(a[0])) - (float64(c[0])-float64(a[0]))*(float64(d[2])-float64(a[2]))
		if !(area > 0) {
			continue
		}
		offset, err := b.triangle(t)
		if err != nil {
			return err
		}
		x0, x1, z0, z1 := pixel(left, 0, w), pixel(right, 0, w), pixel(near, 2, h), pixel(far, 2, h)
		if t.GPUWriter != nil {
			b.graphOps += (x1 - x0 + 1) * (z1 - z0 + 1) * t.GPUWriter.InstructionCount()
			if b.graphOps > rvtGraphOps {
				return errRVTBatchSize
			}
		}
		x0, x1, z0, z1 = x0/rvtBinSize, x1/rvtBinSize, z0/rvtBinSize, z1/rvtBinSize
		refs += (x1 - x0 + 1) * (z1 - z0 + 1)
		if refs+len(b.input)+2*len(bins) > b.limit || refs+b.binRefs > rvtBinReferences {
			return errRVTBatchSize
		}
		for y := z0; y <= z1; y++ {
			for x := x0; x <= x1; x++ {
				i := y*cols + x
				if len(bins[i]) >= rvtBinDepth {
					return errRVTBatchSize
				}
				bins[i] = append(bins[i], offset)
			}
		}
	}
	b.binRefs += refs
	binBase := len(b.input)
	b.input[index*rvtPageWords+10] = uint32(binBase)
	b.input = slices.Grow(b.input, 2*len(bins)+refs)[:binBase+2*len(bins)]
	for i, list := range bins {
		b.input[binBase+i*2] = uint32(len(b.input))
		b.input[binBase+i*2+1] = uint32(len(list))
		b.input = append(b.input, list...)
	}
	return nil
}

func unpackRVTPages(pages []terrainvt.RenderPage, pixels []byte) {
	for _, p := range pages {
		for _, dst := range []*image.NRGBA{p.Tile, p.Surface, p.Extended} {
			if dst == nil {
				break
			}
			row := dst.Rect.Dx() * 4
			for y := range dst.Rect.Dy() {
				copy(dst.Pix[y*dst.Stride:], pixels[:row])
				pixels = pixels[row:]
			}
		}
	}
}
