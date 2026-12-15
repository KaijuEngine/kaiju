// Copyright (c) 2015-present Brent Farris. MIT License.
package materialstudio

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"

	"kaijuengine.com/matrix"
)

// UVAtlas is a preview-only lookup. Each captured stroke keeps its own
// immutable footprint so editing a brush never depends on a mesh being open.
type UVAtlas struct {
	grid   maskGrid
	owner  []uint32
	bounds map[uint32]image.Rectangle
	clips  map[uint32]string
	stored int
}

const (
	legacySpans = 0
	legacyBits  = 1
	chartSpans  = 2
	chartBits   = 3
	chartHeader = 11
)

func (a *UVAtlas) ChartAt(p matrix.Vec2) (string, bool) {
	if a == nil { // procedural full-tile mesh
		return "", p[0] >= 0 && p[0] <= 1 && p[1] >= 0 && p[1] <= 1
	}
	g := a.grid
	if !g.contains(p) {
		return "", false
	}
	x := min(g.width-1, int((p[0]-matrix.Float(g.origin[0]))*matrix.Float(g.size)))
	y := min(g.height-1, int((p[1]-matrix.Float(g.origin[1]))*matrix.Float(g.size)))
	id := a.owner[y*g.width+x]
	if id == 0 {
		return "", false
	}
	if clip, ok := a.clips[id]; ok {
		return clip, true
	}

	// Span offsets above 65535 use 32 bits. The saved grid allows a different
	// resolution or tile range at replay without moving any existing strokes.
	spans := []byte{chartSpans}
	for _, v := range []int{g.origin[0], g.origin[1], g.size, g.width, g.height} {
		spans = binary.LittleEndian.AppendUint16(spans, uint16(v))
	}
	r := a.bounds[id]
	limit := chartHeader + len(a.owner)/8
	// Coalesce consecutive rows on large contiguous rectangles. Most
	// full-tile charts then need only one pair of indices per footprint.
	last := -2
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for i, end := y*g.width+r.Min.X, y*g.width+r.Max.X; i < end; {
			if a.owner[i] != id {
				i++
				continue
			}
			j := i + 1
			for j < end && a.owner[j] == id {
				j++
			}
			if i == last+1 {
				spans = spans[:len(spans)-4]
			} else {
				spans = binary.LittleEndian.AppendUint32(spans, uint32(i))
			}
			last = j - 1
			spans = binary.LittleEndian.AppendUint32(spans, uint32(j-1))
			i = j
			if len(spans) > limit {
				b := make([]byte, limit)
				copy(b, spans[:chartHeader])
				b[0] = chartBits
				for k, v := range a.owner {
					if v == id {
						b[chartHeader+k/8] |= 1 << (k % 8)
					}
				}
				return a.cache(id, b)
			}
		}
	}
	return a.cache(id, spans)
}

func (a *UVAtlas) cache(id uint32, bytes []byte) (string, bool) {
	packed := base64.StdEncoding.EncodeToString(bytes)
	if a.stored+len(packed) <= 32<<20 {
		a.clips[id] = packed
		a.stored += len(packed)
	}
	return packed, true
}

// Connected rejects a segment through a hole or another island, even if
// both endpoints lie on the same concave chart. Projected samples are sparse
// on fast gestures; tracing the segment avoids dragging paint over a UV gap.
func (a *UVAtlas) Connected(start, end matrix.Vec2, wrapU, wrapV bool, limit matrix.Float) bool {
	g := maskGrid{size: 1, width: 1, height: 1}
	if a != nil {
		g = a.grid
	}
	if !g.contains(start) || !g.contains(end) {
		return false
	}
	d := matrix.Vec2{
		wrappedDelta(end[0]-start[0], matrix.Float(g.width/g.size), wrapU),
		wrappedDelta(end[1]-start[1], matrix.Float(g.height/g.size), wrapV),
	}
	length := d.Length()
	if length > limit {
		return false
	}
	if a == nil {
		return true
	}
	coord := func(x matrix.Float, extent int, wrap bool) int {
		if wrap {
			if x < 0 {
				x += matrix.Float(extent)
			} else if x > matrix.Float(extent) {
				x -= matrix.Float(extent)
			}
		}
		return min(max(int(x), 0), extent-1)
	}
	// Trace in local texels, retaining sub-texel precision at distant tiles.
	base := start.Subtract(matrix.Vec2{matrix.Float(g.origin[0]), matrix.Float(g.origin[1])}).Scale(matrix.Float(g.size))
	steps := max(1, int(matrix.Ceil(2*length*matrix.Float(g.size))))
	var id uint32
	for i := 0; i <= steps; i++ {
		p := base.Add(d.Scale(matrix.Float(i*g.size) / matrix.Float(steps)))
		x, y := coord(p[0], g.width, wrapU), coord(p[1], g.height, wrapV)
		next := a.owner[y*g.width+x]
		if next == 0 || i > 0 && next != id {
			return false
		}
		id = next
	}
	return true
}

type chartClip struct {
	grid maskGrid
	bits []byte
	// Single-span footprints include full charts and tiny islands. Keep
	// their half-open range instead of expanding an entire 4K bitmap.
	lo, end int
}

func (c chartClip) contains(g maskGrid, x, y int) bool {
	if c.grid.size == 0 {
		return true
	}
	if c.grid != g {
		// Sample the original footprint at the target texel center.
		x = (g.origin[0]-c.grid.origin[0])*c.grid.size + (2*x+1)*c.grid.size/(2*g.size)
		y = (g.origin[1]-c.grid.origin[1])*c.grid.size + (2*y+1)*c.grid.size/(2*g.size)
		if x < 0 || y < 0 || x >= c.grid.width || y >= c.grid.height {
			return false
		}
	}
	i := y*c.grid.width + x
	if c.end != 0 {
		return c.lo <= i && i < c.end
	}
	return c.bits[i/8]&(1<<(i%8)) != 0
}

func decodeChart(clip string, expand bool) (chartClip, error) {
	var empty chartClip
	if clip == "" {
		return empty, nil
	}
	invalid := errors.New("invalid UV chart footprint")
	if len(clip) > base64.StdEncoding.EncodedLen(chartHeader+MaxMaskPages*MaxMaskDimension*MaxMaskDimension/8) {
		return empty, invalid
	}
	b, err := base64.StdEncoding.DecodeString(clip)
	if err != nil || len(b) < 5 {
		return empty, invalid
	}
	tag := b[0]
	g, _ := PaintMask{}.grid()
	if tag == chartSpans || tag == chartBits {
		if len(b) <= chartHeader {
			return empty, invalid
		}
		v := func(i int) int { return int(binary.LittleEndian.Uint16(b[i:])) }
		size, w, h := v(5), v(7), v(9)
		if size == 0 || w == 0 || h == 0 || w%size != 0 || h%size != 0 {
			return empty, invalid
		}
		g, err = PaintMask{Resolution: size, Origin: [2]int{int(int16(v(1))), int(int16(v(3)))}, Tiles: [2]int{w / size, h / size}}.grid()
		if err != nil {
			return empty, invalid
		}
		b = b[chartHeader:]
	} else {
		b = b[1:]
	}
	pixels := g.width * g.height
	if tag == legacyBits || tag == chartBits {
		if len(b) != pixels/8 {
			return empty, invalid
		}
		return chartClip{grid: g, bits: b}, nil
	}
	n := 2
	if tag == chartSpans {
		n = 4
	} else if tag != legacySpans {
		return empty, invalid
	}
	if len(b)%(2*n) != 0 || len(b) > pixels/8 {
		return empty, invalid
	}
	var bits []byte
	last := -1
	read := func(b []byte) int {
		if n == 4 {
			return int(binary.LittleEndian.Uint32(b))
		}
		return int(binary.LittleEndian.Uint16(b))
	}
	for i := 0; i < len(b); i += 2 * n {
		lo, hi := read(b[i:]), read(b[i+n:])
		if lo <= last || hi < lo || hi >= pixels {
			return empty, invalid
		}
		if len(b) == 2*n {
			return chartClip{grid: g, lo: lo, end: hi + 1}, nil
		}
		if expand {
			if bits == nil {
				bits = make([]byte, pixels/8)
			}
			for lo <= hi && lo%8 != 0 {
				bits[lo/8] |= 1 << (lo % 8)
				lo++
			}
			for lo+7 <= hi {
				bits[lo/8] = 255
				lo += 8
			}
			for lo <= hi {
				bits[lo/8] |= 1 << (lo % 8)
				lo++
			}
		}
		last = hi
	}
	return chartClip{grid: g, bits: bits}, nil
}
