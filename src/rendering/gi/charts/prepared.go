// Copyright (c) 2015-present Brent Farris. MIT License.

package charts

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

// Prepared data stores local geometry acceleration only.
// The caller authenticates the complete stream and the ordered original
// meshes. Structural validation cannot establish geometry identity.
const preparedTag = 0x3141504b // KPA1
var badPrepared = errors.New("charts: invalid prepared piece atlas")

type preparedHeader struct {
	Tag, Width, Height, Faces, NodeWords, Leaves, Samples uint32
	Volumes, Planes, Fallback, DepthExhausted             uint32
}

func (h preparedHeader) valid(faces int) bool {
	if h.Tag != preparedTag || matrix.FloatBits != 32 || binary.NativeEndian.Uint16([]byte{1, 0}) != 1 ||
		faces < 1 || faces > maxContactFaces || h.Faces != uint32(faces) ||
		h.NodeWords > cacheMaxRegions*5 || h.NodeWords%5 != 0 ||
		h.Leaves < 1 || h.Leaves > cacheMaxRegions || h.Samples < 1 ||
		h.Volumes > h.Planes/4 || h.Planes > h.Faces || h.Fallback > h.Samples || h.DepthExhausted > 1<<28 {
		return false
	}
	if !(h.Width == 256 && h.Height == 256 || h.Width == 512 && (h.Height == 256 || h.Height == 512) || h.Width == 1024 && h.Height == 512) || h.Samples > h.Width*h.Height {
		return false
	}
	// Bound all dimensions before multiplication or allocation. Leave
	// space in the outer file for the donor basis and first-hit links.
	return 44+48*h.Faces+4*h.NodeWords+28*h.Leaves+16*h.Samples+32*h.Volumes+48*h.Planes <= 24_000_000
}

type preparedAxis struct {
	Origin, U, V matrix.Vec3
	Cols, Rows   uint32
}
type preparedRect struct {
	X, Y, W, H uint16
	U, V       int16
}
type preparedVolume struct {
	Lo, Hi        matrix.Vec3
	Owner, Planes uint32
}

type preparedStream struct {
	r   io.Reader
	w   io.Writer
	err error
}

// Only pointer-free, padding-free records of fixed width. Use the native
// little-endian FP32 storage directly. Guard planes retain their FP64 proof.
func preparedRows[T uint32 | matrix.Vec3 | incident.SurfaceQuery | exteriorPlane | preparedHeader | preparedAxis | preparedRect | preparedVolume | contactBand](s *preparedStream, rows []T) {
	if len(rows) == 0 || s.err != nil {
		return
	}
	b := unsafe.Slice((*byte)(unsafe.Pointer(&rows[0])), len(rows)*int(unsafe.Sizeof(rows[0])))
	for len(b) > 0 && s.err == nil {
		part := b[:min(len(b), 65536)]
		if s.r != nil {
			_, s.err = io.ReadFull(s.r, part)
		} else {
			var n int
			n, s.err = s.w.Write(part)
			if n != len(part) && s.err == nil {
				s.err = io.ErrShortWrite
			}
		}
		b = b[len(part):]
	}
}

// WritePrepared writes one complete atlas. Neither authoring data nor
// current material samples, lamp values or camera state are serialized.
func (a *PieceAtlas) WritePrepared(w io.Writer) error {
	if a == nil || w == nil || a.Unrepresented != 0 || len(a.Axes) != len(a.Regions.Roots) ||
		len(a.Rects) != len(a.Regions.Faces) || len(a.Rects) != len(a.Regions.Anchors) || len(a.Taps) != len(a.Queries) ||
		len(a.Rects) > cacheMaxRegions || len(a.Regions.Nodes) > 5*cacheMaxRegions || len(a.Taps) > 1024*512 ||
		a.Width < 1 || a.Width > 1024 || a.Height < 1 || a.Height > 512 || a.Fallback < 0 || a.Fallback > len(a.Taps) ||
		a.DepthExhausted < 0 || a.DepthExhausted > 1<<28 || len(a.volumes) > maxContactFaces/4 {
		return badPrepared
	}
	h := preparedHeader{
		Tag: preparedTag, Width: uint32(a.Width), Height: uint32(a.Height),
		Faces: uint32(len(a.Axes)), NodeWords: uint32(len(a.Regions.Nodes)), Leaves: uint32(len(a.Rects)),
		Samples: uint32(len(a.Taps)), Volumes: uint32(len(a.volumes)),
		Fallback: uint32(a.Fallback), DepthExhausted: uint32(a.DepthExhausted),
	}
	for _, v := range a.volumes {
		if len(v.planes) > maxContactFaces {
			return badPrepared
		}
		h.Planes += uint32(len(v.planes))
	}
	if !h.valid(len(a.Axes)) || !a.validPrepared() {
		return badPrepared
	}
	s := preparedStream{w: w}
	preparedRows(&s, []preparedHeader{h})
	return s.body(a, h)
}

// ReadPrepared consumes exactly one atlas, leaving any appended transfer
// records to the caller. Never return a partially initialized atlas.
func ReadPrepared(r io.Reader, faces int) (PieceAtlas, error) {
	if r == nil || matrix.FloatBits != 32 {
		return PieceAtlas{}, badPrepared
	}
	s := preparedStream{r: r}
	var header [1]preparedHeader
	preparedRows(&s, header[:])
	if s.err != nil {
		return PieceAtlas{}, s.err
	}
	h := header[0]
	if !h.valid(faces) {
		return PieceAtlas{}, badPrepared
	}
	a := PieceAtlas{Width: int(h.Width), Height: int(h.Height), Fallback: int(h.Fallback), DepthExhausted: int(h.DepthExhausted)}
	a.Regions.Roots = make([]uint32, faces)
	if h.NodeWords > 0 {
		a.Regions.Nodes = make([]uint32, h.NodeWords)
	}
	a.Regions.Anchors = make([]matrix.Vec3, h.Leaves)
	a.Regions.Faces = make([]uint32, h.Leaves)
	a.Axes = make([]CacheAxes, faces)
	a.Rects = make([]PieceRect, h.Leaves)
	a.Taps = make([]uint32, h.Samples)
	a.Queries = make([]incident.SurfaceQuery, h.Samples)
	if h.Volumes > 0 {
		a.volumes = make([]exteriorSolid, h.Volumes)
	}
	if err := s.body(&a, h); err != nil {
		return PieceAtlas{}, err
	}
	if !a.validPrepared() {
		return PieceAtlas{}, badPrepared
	}
	return a, nil
}

func (s *preparedStream) body(a *PieceAtlas, h preparedHeader) error {
	preparedRows(s, a.Regions.Roots)
	preparedRows(s, a.Regions.Nodes)
	preparedRows(s, a.Regions.Anchors)
	preparedRows(s, a.Regions.Faces)
	var axes [512]preparedAxis
	for i := 0; i < len(a.Axes); i += len(axes) {
		src := a.Axes[i:min(len(a.Axes), i+len(axes))]
		if s.w != nil {
			for j, v := range src {
				axes[j] = preparedAxis{v.Origin, v.U, v.V, uint32(v.Cols), uint32(v.Rows)}
			}
		}
		preparedRows(s, axes[:len(src)])
		if s.err != nil {
			return s.err
		}
		if s.r != nil {
			for j, v := range axes[:len(src)] {
				src[j] = CacheAxes{v.Origin, v.U, v.V, int(v.Cols), int(v.Rows)}
			}
		}
	}
	var rects [1024]preparedRect
	for i := 0; i < len(a.Rects); i += len(rects) {
		src := a.Rects[i:min(len(a.Rects), i+len(rects))]
		if s.w != nil {
			for j, v := range src {
				rects[j] = preparedRect{uint16(v.X), uint16(v.Y), uint16(v.W), uint16(v.H), int16(v.U), int16(v.V)}
			}
		}
		preparedRows(s, rects[:len(src)])
		if s.err != nil {
			return s.err
		}
		if s.r != nil {
			for j, v := range rects[:len(src)] {
				src[j] = PieceRect{int(v.X), int(v.Y), int(v.W), int(v.H), int(v.U), int(v.V)}
			}
		}
	}
	preparedRows(s, a.Taps)
	preparedRows(s, a.Queries)
	var row [1]preparedVolume
	for i := range a.volumes {
		v := &a.volumes[i]
		if s.w != nil {
			row[0] = preparedVolume{v.bounds.lo, v.bounds.hi, uint32(v.owner), uint32(len(v.planes))}
		}
		preparedRows(s, row[:])
		if s.err != nil {
			return s.err
		}
		d := row[0]
		if d.Planes < 4 || d.Planes > h.Planes || d.Owner >= h.Faces {
			return badPrepared
		}
		h.Planes -= d.Planes
		if s.r != nil {
			v.bounds.lo, v.bounds.hi, v.owner = d.Lo, d.Hi, int(d.Owner)
			v.planes = make([]exteriorPlane, d.Planes)
		}
		preparedRows(s, v.planes)
	}
	if h.Planes != 0 {
		return badPrepared
	}
	return s.err
}

// The builder emits leaves in face order and five-word branches in
// postorder. Require exactly this tree, including its depth and offset
// convention, before following any address from an anchor.
func (r *CacheRegions) validPreparedTree() bool {
	leaves, words := 0, 0
	budget := len(r.Roots) + 2*(len(r.Nodes)/5)
	var check func(uint32, uint32, int) bool
	check = func(key, face uint32, depth int) bool {
		budget--
		if budget < 0 {
			return false
		}
		if key == cacheUnknown {
			return true
		}
		if key&cacheBranch == 0 {
			if key != uint32(leaves) || leaves >= len(r.Faces) || r.Faces[leaves] != face {
				return false
			}
			leaves++
			return true
		}
		at := key &^ cacheBranch
		if depth >= cacheMaxDepth || at%5 != 0 || at+5 > uint32(len(r.Nodes)) {
			return false
		}
		n := r.Nodes[at : at+5]
		if n[3] == n[4] || n[0]<<1 == 0 && n[1]<<1 == 0 {
			return false
		}
		for _, v := range n[:3] {
			if v&0x7f800000 == 0x7f800000 {
				return false
			}
		}
		if !check(n[3], face, depth+1) || !check(n[4], face, depth+1) || at != uint32(words) {
			return false
		}
		words += 5
		return true
	}
	for face, key := range r.Roots {
		if !check(key, uint32(face), 0) {
			return false
		}
	}
	return leaves == len(r.Faces) && words == len(r.Nodes) && budget == 0
}

func preparedPosition(p matrix.Vec3) bool {
	for _, v := range p {
		if !(v >= -1e6 && v <= 1e6) {
			return false
		}
	}
	return true
}

func (a *PieceAtlas) validPrepared() bool {
	if !a.Regions.validPreparedTree() {
		return false
	}
	for _, v := range a.Axes {
		if !preparedPosition(v.Origin) || v.Cols < 1 || v.Cols > 16_000_000 || v.Rows < 1 || v.Rows > 16_000_000 ||
			!(matrix.Abs(v.U.LengthSquared()-16) < .01 && matrix.Abs(v.V.LengthSquared()-16) < .01 && matrix.Abs(v.U.Dot(v.V)) < .01) {
			return false
		}
	}
	owner := -1
	for _, v := range a.volumes {
		if v.owner <= owner || v.owner >= len(a.Axes) || len(v.planes) < 4 || v.bounds.size != 0 || v.bounds.face != 0 ||
			!preparedPosition(v.bounds.lo) || !preparedPosition(v.bounds.hi) {
			return false
		}
		owner = v.owner
		for _, plane := range v.planes {
			if !(math.Abs(plane.normal.LengthSquared()-1) < 1e-8) {
				return false
			}
			for i, x := range plane.origin {
				if !(v.bounds.lo[i] < v.bounds.hi[i] && x >= float64(v.bounds.lo[i]) && x <= float64(v.bounds.hi[i])) {
					return false
				}
			}
		}
	}
	// One bit per texel (at most 64 KiB) checks whole rectangle isolation.
	// Taps are a strictly increasing subsequence within each rectangle.
	used := make([]uint64, a.Width*a.Height/64)
	row, missing := 0, 0
	for k, r := range a.Rects {
		face, p := a.Regions.Faces[k], a.Regions.Anchors[k]
		if !preparedPosition(p) || a.owner(face, p, nil) != uint32(k) {
			return false
		}
		if r == (PieceRect{}) {
			missing++
			continue
		}
		if r.X < 0 || r.Y < 0 || r.W < 1 || r.H < 1 || r.X > a.Width-r.W || r.Y > a.Height-r.H ||
			r.U < -1 || r.V < -1 || r.U > math.MaxInt16 || r.V > math.MaxInt16 ||
			r.U+r.W > a.Axes[face].Cols+2 || r.V+r.H > a.Axes[face].Rows+2 {
			return false
		}
		first := row
		for j := range r.H {
			start := (r.Y+j)*a.Width + r.X
			for at := start; at < start+r.W; at++ {
				mask := uint64(1) << (at & 63)
				if used[at>>6]&mask != 0 {
					return false
				}
				used[at>>6] |= mask
				if row < len(a.Taps) && a.Taps[row] == uint32(at) {
					q := a.Queries[row]
					if q.Face != face || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
						return false
					}
					row++
				}
			}
		}
		if row == first {
			return false
		}
	}
	return row == len(a.Taps) && (missing > 0) == (len(a.volumes) > 0) && missing >= len(a.volumes)
}
