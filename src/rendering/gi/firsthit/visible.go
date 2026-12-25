// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"errors"
	"math"
	"slices"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

const VisibleTag = 0x56495331
const cameraWords = 20

// Visible describes one graphics-queue storage binding. The only host
// state needed after the immutable upload is the light and camera header.
// All addresses are in words. Owners is the first of two full-size planes.
// The compute pipeline replaces them in place, first with site pairs and
// weights and then with the four half components consumed by ordinary PBR.
type Visible struct {
	Header                                                               [headerWords]uint32
	Camera                                                               [cameraWords]uint32
	Width, Height, CameraOffset, Display, Owners, Queries, Results, Size int
	area                                                                 uint32
	cacheAlign                                                           uint32
}

// Validate the exact section produced by charts.PackGuards before any
// relative address is added to the shader's field base. This checks the
// encoding, not geometric completeness. The caller must still supply the
// contact report for this precise ordered set of world triangles.
func validVisibleGuards(faces []incident.Triangle, words []uint32) bool {
	n := len(faces)
	if n < 1 || n > 65536 || len(words) < n+1 || len(words) > 1<<20 || words[0] != uint32(n) {
		return false
	}
	// Shared five-word chart transforms are allocated in order of first
	// reference. Nonempty rows follow contiguously in original face order.
	base := n + 1
	start := len(words)
	for _, offset := range words[1:base] {
		if offset != 0 {
			if offset >= uint32(len(words)) {
				return false
			}
			start = int(offset)
			break
		}
	}
	if start < base || (start-base)%5 != 0 || (start-base)/5 > n {
		return false
	}
	next, at, total := base, start, 0
	var pairs []uint32
	for id, offset := range words[1:base] {
		if offset == 0 {
			continue
		}
		if offset != uint32(at) || at >= len(words) {
			return false
		}
		cuts, prisms := int(words[at]&65535), int(words[at]>>16)
		at++
		if cuts+prisms == 0 || cuts+prisms > min(2048, n-1) || cuts+prisms > 2*65536-total {
			return false
		}
		total += cuts + prisms
		if cuts > 0 {
			if at >= len(words) || words[at] > uint32(next) {
				return false
			}
			chart := int(words[at])
			at++
			if chart < base || (chart-base)%5 != 0 || chart+5 > start {
				return false
			}
			if chart == next {
				next += 5
			}
			lo, hi, ok := visibleGuardBounds(faces[id], words[chart:chart+5])
			if !ok {
				return false
			}
			size := 3 * cuts
			if cuts > 8 {
				size += 2 * ((cuts + 7) / 8)
			}
			if size > len(words)-at || !validVisibleCuts(words[at:at+size], cuts, lo, hi) {
				return false
			}
			at += size
		}
		size := (prisms + 1) / 2
		if size > len(words)-at || prisms%2 != 0 && words[at+size-1]>>16 != 0 {
			return false
		}
		for j := range prisms {
			other := (words[at+j/2] >> (16 * (j & 1))) & 65535
			if other >= uint32(n) || other == uint32(id) {
				return false
			}
			pairs = append(pairs, uint32(id)<<16|other)
		}
		at += size
	}
	if at != len(words) || next != start || total%2 != 0 || len(pairs)%2 != 0 {
		return false
	}
	// Coplanar and uncertain pairs always have two distinct opposite rows.
	// Sorting bounds validation work even for maximum-length rows.
	slices.Sort(pairs)
	for i, p := range pairs {
		if i > 0 && p == pairs[i-1] {
			return false
		}
		if _, ok := slices.BinarySearch(pairs, p<<16|p>>16); !ok {
			return false
		}
	}
	return true
}

func visibleGuardBounds(face incident.Triangle, chart []uint32) (lo, hi [2]float32, ok bool) {
	key := chart[0]
	axis := int(key >> 20)
	if axis > 2 {
		return lo, hi, false
	}
	// Match charts.direction, including separate FP32 product rounding
	// on devices that support fused multiply-subtract.
	u, v := face.P[1].Subtract(face.P[0]), face.P[2].Subtract(face.P[0])
	dominant := 0
	var largest matrix.Float
	for k := range 3 {
		i, j := (k+1)%3, (k+2)%3
		x := matrix.Abs(matrix.Float(u[i]*v[j]) - matrix.Float(u[j]*v[i]))
		if x > largest {
			dominant, largest = k, x
		}
	}
	if largest == 0 || dominant != axis {
		return lo, hi, false
	}
	for k := range 2 {
		offset := (key >> (10 * k)) & 1023
		origin, scale := math.Float32frombits(chart[1+k]), math.Float32frombits(chart[3+k])
		if offset > 510 || !(origin >= -1e6 && origin <= 1e6 && scale > 0 && scale <= math.MaxFloat32) {
			return lo, hi, false
		}
		lo[k] = 512
		for _, p := range face.P {
			q := float32(offset) + .5 + (float32(p[(axis+1+k)%3])-origin)*scale
			if !(q >= float32(offset)+.5-.002 && q <= 511.5+.002) {
				return lo, hi, false
			}
			lo[k], hi[k] = min(lo[k], q), max(hi[k], q)
		}
	}
	return lo, hi, true
}

// Each cut is four unsigned 9.15 fixed-point coordinates packed into
// three words. Above eight cuts the shader skips whole blocks using
// outward-rounded 9.7 bounds, including a final partial block.
func validVisibleCuts(data []uint32, count int, lo, hi [2]float32) bool {
	for i := 0; i < count; i += 8 {
		block := data
		if count > 8 {
			data = data[2:]
		}
		lower, upper := [2]uint32{math.MaxUint32, math.MaxUint32}, [2]uint32{}
		for range min(8, count-i) {
			a, b, c := data[0], data[1], data[2]
			data = data[3:]
			p := [4]uint32{a & 0xffffff, a>>24 | (b&65535)<<8, b>>16 | (c&255)<<16, c >> 8}
			for j, x := range p {
				k := j & 1
				// Match the projection allowance in charts.contactGeometry.
				q := float32(x) / 32768
				if q < lo[k]-.002 || q > hi[k]+.002 {
					return false
				}
				lower[k] = min(lower[k], x>>8)
				upper[k] = max(upper[k], (x+255)>>8)
			}
		}
		if count > 8 && (max(upper[0], upper[1]) > 65535 || block[0] != (lower[0]|lower[1]<<16) || block[1] != (upper[0]|upper[1]<<16)) {
			return false
		}
	}
	return true
}

func validVisibleExtent(width, height, align int) bool {
	return width >= 1 && height >= 1 && width <= 8192 && height <= 8192 && width*height <= 3840*2160 &&
		align >= 4 && align <= 4096 && align&(align-1) == 0 && matrix.FloatBits == 32
}

// PrepareVisible uses the PackGuards output for these exact faces. The
// returned prefix ends at the first writable pixel. The caller supplies
// a fenced allocation of Size words and copies this prefix once before use.
func PrepareVisible(faces []incident.Triangle, materials []MaterialFace, guards []uint32, width, height, align int) (*Visible, []uint32, error) {
	if !validVisibleExtent(width, height, align) {
		return nil, nil, errors.New("firsthit: invalid visible inputs")
	}
	if !validVisibleGuards(faces, guards) {
		return nil, nil, errors.New("firsthit: invalid visible contact guards")
	}
	b, err := Prepare(faces, materials, []Query{{}})
	if err != nil {
		return nil, nil, err
	}
	v := &Visible{Width: width, Height: height}
	for _, m := range materials {
		if m.Material.Strength > 0 {
			if err = b.EnableEmission(faces, materials, 8); err != nil {
				return nil, nil, err
			}
			v.area = 8
			break
		}
	}
	// The one temporary query precedes the optional emitter table. Leave
	// that padding untouched so the table stays at its validated offset.
	v.CameraOffset = b.output
	guardOffset := v.CameraOffset + cameraWords
	v.Display = (guardOffset + len(guards) + align/4 - 1) & ^(align/4 - 1)
	v.Owners = v.Display + 4
	v.Queries = v.Owners + 2*width*height
	v.Results = v.Queries + 4*MaxQueries
	v.Size = v.Results + 4*MaxQueries
	data := make([]uint32, v.Owners)
	copy(data, b.words[:b.output])
	copy(data[guardOffset:], guards)
	data[5], data[6], data[7] = uint32(v.Queries), 0, uint32(v.Results)
	data[12], data[15] = uint32(v.CameraOffset), MaxQueries
	copy(v.Header[:], data[:headerWords])
	v.Camera[0], v.Camera[1], v.Camera[2], v.Camera[3] = uint32(guardOffset), uint32(width), uint32(height), uint32(v.Owners)
	copy(data[v.CameraOffset:], v.Camera[:])
	data[v.Display], data[v.Display+1], data[v.Display+2], data[v.Display+3] = 1, uint32(width), VisibleTag, uint32(height)
	return v, data, nil
}

// Update builds rays for an ordinary perspective projection and Vulkan's
// positive-height viewport. Reject shifted, orthographic and nonfinite
// projections until the owner pass and reconstruction support them.
func (v *Visible) Update(view, proj matrix.Mat4, lights []incident.Source, samples int) error {
	if v == nil || v.Size == 0 || view[3] != 0 || view[7] != 0 || view[11] != 0 || view[15] != 1 ||
		!(proj[0] > 0 && proj[5] < 0 && proj[11] == -1 && proj[15] == 0) {
		return errors.New("firsthit: unsupported camera")
	}
	for i := range proj {
		for _, x := range [2]matrix.Float{proj[i], view[i]} {
			if !(x >= -1e6 && x <= 1e6) {
				return errors.New("firsthit: nonfinite camera or range")
			}
		}
		if i != 0 && i != 5 && i != 10 && i != 11 && i != 14 && proj[i] != 0 {
			return errors.New("firsthit: asymmetric projection")
		}
	}
	axis := func(i int) matrix.Vec3T[float64] {
		return matrix.Vec3T[float64]{float64(view[i]), float64(view[i+4]), float64(view[i+8])}
	}
	x, y, z := axis(0), axis(1), axis(2)
	det := x.Dot(y.Cross(z))
	if !(math.Abs(det) > 1e-10) {
		return errors.New("firsthit: singular camera")
	}
	right, up, back := y.Cross(z).Scale(1/det), z.Cross(x).Scale(1/det), x.Cross(y).Scale(1/det)
	eye := right.Scale(-float64(view[12])).Add(up.Scale(-float64(view[13]))).Add(back.Scale(-float64(view[14])))
	dx, dy := right.Scale(2/(float64(proj[0])*float64(v.Width))), up.Scale(2/(float64(proj[5])*float64(v.Height)))
	first := back.Negative().Add(dx.Scale(.5 - .5*float64(v.Width))).Add(dy.Scale(.5 - .5*float64(v.Height)))
	next := v.Camera
	for i, a := range [4]matrix.Vec3T[float64]{eye, first, dx, dy} {
		p := matrix.NewVec3(a[0], a[1], a[2])
		if !vectorBound(p) {
			return errors.New("firsthit: unrepresentable camera ray")
		}
		put3(next[4+4*i:], p)
	}
	if _, err := updateHeader(v.Header[:], MaxQueries, v.area, lights, samples, MaxVisits, 29); err != nil {
		return err
	}
	v.Camera = next
	return nil
}
