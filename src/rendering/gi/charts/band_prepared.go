// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"io"
	"math"

	"kaijuengine.com/matrix"
)

const bandMagic = 0x31444e42

func (a *PieceAtlas) BandWords() int {
	return 2*len(a.Axes) + 16*len(a.bands)
}

// PackBands writes [count, word offset] per face followed by 16-word
// records. All offsets are from dst[0]. Only unknown keys use this table.
func (a *PieceAtlas) PackBands(dst []uint32) error {
	if a == nil || len(dst) != a.BandWords() || len(dst) > 250000 || a.nFan < 0 || len(a.Taps)-a.nFan < len(a.bands) {
		return badPrepared
	}
	clear(dst)
	i, base := 0, 2*len(a.Axes)
	for f := range a.Axes {
		dst[2*f+1] = uint32(base + 16*i)
		for i < len(a.bands) && a.bands[i].face == uint32(f) {
			b := &a.bands[i]
			d := dst[base+16*i:][:16]
			for j, v := range [3]matrix.Vec3{b.origin, b.tangent, b.normal} {
				for k, x := range v {
					d[4*j+k] = math.Float32bits(float32(x))
				}
			}
			tap := a.Taps[len(a.Taps)-a.nFan-len(a.bands)+i]
			d[3] = tap%uint32(a.Width) | (tap/uint32(a.Width))<<16
			d[7], d[11] = math.Float32bits(float32(b.loT)), math.Float32bits(float32(b.hiT))
			d[12], d[13] = math.Float32bits(float32(b.loD)), math.Float32bits(float32(b.hiD))
			i++
			dst[2*f]++
		}
		if dst[2*f] > 64 {
			return badPrepared
		}
	}
	if i != len(a.bands) {
		return badPrepared
	}
	return nil
}

func (a *PieceAtlas) bandCapacity(n int) bool {
	return n >= 0 && len(a.Taps)+n <= 40000 && len(a.Rects)+n <= cacheMaxRegions && 2*len(a.Axes)+16*n <= 250000
}

func (a *PieceAtlas) attachBands(bands []contactBand) error {
	if !a.bandCapacity(len(bands)) {
		return badPrepared
	}
	used := make([]uint64, (a.Width*a.Height+63)/64)
	for _, r := range a.Rects {
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				i := y*a.Width + x
				used[i/64] |= 1 << (i % 64)
			}
		}
	}
	tap, run := 0, 0
	for i, b := range bands {
		if i > 0 && b.face < bands[i-1].face {
			return badPrepared
		}
		if i == 0 || bands[i-1].face != b.face {
			run = 0
		}
		run++
		if run > 64 || b.face >= uint32(len(a.Axes)) || b.other >= uint32(len(a.Axes)) || b.face == b.other ||
			!preparedPosition(b.origin) || !preparedPosition(b.anchor) ||
			!(matrix.Abs(b.tangent.LengthSquared()-1) < .00001 && matrix.Abs(b.normal.LengthSquared()-1) < .00001 && matrix.Abs(b.tangent.Dot(b.normal)) < .00001) ||
			!(b.loT >= 0 && b.loT < b.hiT && b.hiT <= .25 && b.loD >= -32e-6 && b.loD < b.hiD && b.hiD <= 32e-6) ||
			!b.contains(b.anchor) || a.owner(b.face, b.anchor, nil) != cacheUnknown {
			return badPrepared
		}
		for j := -1; j < 4; j++ {
			q := b.query
			if j >= 0 {
				q = b.samples[j]
			}
			if q.Face != b.face || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
				return badPrepared
			}
		}
		for tap < a.Width*a.Height && used[tap/64]&(1<<(tap%64)) != 0 {
			tap++
		}
		if tap >= a.Width*a.Height {
			return badPrepared
		}
		a.Rects = append(a.Rects, PieceRect{X: tap % a.Width, Y: tap / a.Width, W: 1, H: 1})
		a.Regions.Faces = append(a.Regions.Faces, b.face)
		a.Regions.Anchors = append(a.Regions.Anchors, b.anchor)
		a.Queries = append(a.Queries, b.query)
		a.Taps = append(a.Taps, uint32(tap))
		tap++
	}
	a.bands = bands
	for i, b := range bands {
		if a.owner(b.face, b.anchor, nil) != uint32(len(a.Rects)-len(bands)+i) {
			return badPrepared
		}
	}
	return nil
}

// Keep the original swept stream byte-compatible. The separate versioned
// extension contains only unlit geometry. The enclosing file still needs
// the caller's placement key and pinned whole-file digest.
func (a *PieceAtlas) WriteBandPrepared(w io.Writer) error {
	if a == nil || matrix.FloatBits != 32 || w == nil {
		return badPrepared
	}
	base := *a
	n := len(base.bands)
	if n > len(base.Queries) || n > len(base.Taps) || n > len(base.Rects) || n > len(base.Regions.Faces) || n > len(base.Regions.Anchors) {
		return badPrepared
	}
	base.bands = nil
	base.Rects = base.Rects[:len(base.Rects)-n]
	base.Regions.Faces = base.Regions.Faces[:len(base.Regions.Faces)-n]
	base.Regions.Anchors = base.Regions.Anchors[:len(base.Regions.Anchors)-n]
	base.Taps = base.Taps[:len(base.Taps)-n]
	base.Queries = base.Queries[:len(base.Queries)-n]
	if !base.bandCapacity(n) {
		return badPrepared
	}
	if err := base.WritePrepared(w); err != nil {
		return err
	}
	s := preparedStream{w: w}
	preparedRows(&s, []uint32{bandMagic, uint32(n)})
	preparedRows(&s, a.bands)
	return s.err
}

func ReadBandPrepared(r io.Reader, faces int) (PieceAtlas, error) {
	a, err := ReadPrepared(r, faces)
	if err != nil {
		return PieceAtlas{}, err
	}
	s := preparedStream{r: r}
	var h [2]uint32
	preparedRows(&s, h[:])
	if s.err != nil {
		return PieceAtlas{}, s.err
	}
	if h[0] != bandMagic || !a.bandCapacity(int(h[1])) {
		return PieceAtlas{}, badPrepared
	}
	b := make([]contactBand, h[1])
	preparedRows(&s, b)
	if s.err != nil {
		return PieceAtlas{}, s.err
	}
	if err = a.attachBands(b); err != nil {
		return PieceAtlas{}, err
	}
	return a, nil
}
