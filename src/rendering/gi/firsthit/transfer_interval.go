// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"errors"
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

const intervalStride = 96

type intervalRows struct {
	words   []uint32
	pages   [][]uint32
	prefix  [][3]float64
	inverse [64]float64
}

func (r *intervalRows) bytes() int {
	if r == nil {
		return 0
	}
	n := int(unsafe.Sizeof(*r)) + 4*cap(r.words) + 24*cap(r.prefix) + cap(r.pages)*int(unsafe.Sizeof([]uint32{}))
	for _, page := range r.pages {
		n += 4 * cap(page)
	}
	return n
}

// NewIntervalTransfer takes ownership of intervals on success. The caller
// must certify visibility from the sampled receiver footprint to every
// member of each interval, and rebuild for geometry or material changes.
// Each row has 96 words. Zero is a miss. A nonzero word stores the first
// donor in bits 0..13, length minus one in 14..19 and total mass in 20..31.
// Donors stay in the original basis order. The remaining inputs are copied
// or sampled during construction and may be released on return.
func NewIntervalTransfer(faces []incident.Triangle, materials []MaterialFace, receivers, basis []Query, intervals []uint32) (*Transfer, error) {
	if len(receivers) > pieceRows || len(intervals) != len(receivers)*intervalStride {
		return nil, errors.New("firsthit: invalid fixed interval count")
	}
	return newIntervalTransfer(faces, materials, receivers, basis, nil, intervals)
}

// NewIntervalRanges is NewIntervalTransfer with variable row widths. On
// success ownership of offsets and intervals passes to the transfer.
// Receiver i uses intervals[offsets[i]:offsets[i+1]], possibly empty.
func NewIntervalRanges(faces []incident.Triangle, materials []MaterialFace, receivers, basis []Query, offsets, intervals []uint32) (*Transfer, error) {
	if err := intervalDirectory(len(receivers), offsets, intervals, math.MaxUint32); err != nil {
		return nil, err
	}
	return newIntervalTransfer(faces, materials, receivers, basis, offsets, intervals)
}

func intervalDirectory(rows int, offsets, intervals []uint32, maxWidth uint32) error {
	if rows > pieceRows || len(offsets) != rows+1 || offsets[0] != 0 ||
		uint64(offsets[rows]) != uint64(len(intervals)) {
		return errors.New("firsthit: invalid interval directory")
	}
	for i := range rows {
		if offsets[i] > offsets[i+1] || offsets[i+1]-offsets[i] > maxWidth {
			return errors.New("firsthit: invalid interval range")
		}
	}
	return nil
}

// NewIntervalPages accepts the same flat directory as NewIntervalRanges.
// Each page holds the complete words for up to 256 adjacent receivers.
// No receiver crosses a page. The caller transfers ownership on success.
func NewIntervalPages(faces []incident.Triangle, materials []MaterialFace, receivers, basis []Query, offsets []uint32, pages [][]uint32) (*Transfer, error) {
	n := len(receivers)
	if n == 0 || n > 40000 || len(offsets) != n+1 || offsets[0] != 0 || offsets[n] > 5250000 || len(pages) != (n+255)/256 {
		return nil, errors.New("firsthit: invalid interval page directory")
	}
	for i := range n {
		if offsets[i+1]-offsets[i] > 512 || offsets[i+1] < offsets[i] {
			return nil, errors.New("firsthit: invalid paged interval width")
		}
	}
	for i, page := range pages {
		if len(page) != int(offsets[min(n, (i+1)*256)]-offsets[i*256]) {
			return nil, errors.New("firsthit: invalid interval page length")
		}
	}
	return (&intervalRows{pages: pages}).build(faces, materials, receivers, basis, offsets)
}

func (r *intervalRows) row(offsets []uint32, i int) []uint32 {
	if r.pages != nil {
		base := offsets[i&^255]
		return r.pages[i>>8][offsets[i]-base : offsets[i+1]-base]
	}
	if offsets != nil {
		return r.words[offsets[i]:offsets[i+1]]
	}
	return r.words[i*intervalStride:][:intervalStride]
}

func (rows *intervalRows) validate(faces, receivers int, basis []Query, offsets []uint32) error {
	if receivers == 0 || len(basis) == 0 || len(basis) > transferDonors {
		return errors.New("firsthit: invalid interval dimensions")
	}
	// Certify the complete run in O(1) per word, including discontiguous
	// occurrences of the same face that would fool an endpoint check.
	run := make([]uint8, len(basis))
	for i, q := range basis {
		if q.Face >= uint32(faces) || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
			return errors.New("firsthit: interval donor outside triangle")
		}
		run[i] = 1
		if i > 0 && basis[i-1].Face == q.Face {
			run[i] = min(64, run[i-1]+1)
		}
	}
	for i := range receivers {
		// Every encoded weight is a multiple of 2^-37. Up to the first
		// unit-gain violation the sum is exact, including all subnormals.
		var gain float64
		for _, w := range rows.row(offsets, i) {
			if w == 0 {
				continue
			}
			n := int(w>>14&63) + 1
			last := int(w&16383) + n - 1
			if last >= len(run) || int(run[last]) < n || w>>20 == 0 {
				return errors.New("firsthit: invalid interval membership or mass")
			}
			gain += intervalMass(w)
			if gain > 1 {
				return errors.New("firsthit: interval row exceeds unit mass")
			}
		}
	}
	return nil
}

func newIntervalTransfer(faces []incident.Triangle, materials []MaterialFace, receivers, basis []Query, offsets, intervals []uint32) (*Transfer, error) {
	return (&intervalRows{words: intervals}).build(faces, materials, receivers, basis, offsets)
}

func (rows *intervalRows) build(faces []incident.Triangle, materials []MaterialFace, receivers, basis []Query, offsets []uint32) (*Transfer, error) {
	if err := rows.validate(len(faces), len(receivers), basis, offsets); err != nil {
		return nil, err
	}
	b, err := newTransferBuilder(faces, materials, receivers, pieceRows)
	if err != nil {
		return nil, err
	}
	t := b.t
	t.offsets = offsets
	if offsets == nil {
		t.samples = intervalStride
	}
	t.donors = make([]transferDonor, len(basis))
	for i, q := range basis {
		f, p := b.faces[q.Face], b.point(q)
		rho, emission := materials[q.Face].Sample(q.U, q.V)
		t.donors[i] = transferDonor{p, f.normal, p.Add(f.lift), rho, emission}
	}
	t.radiance = make([]matrix.Vec3, len(basis)+1)
	t.values = make([]matrix.Vec3, len(receivers))
	t.intervals = rows
	rows.prefix = make([][3]float64, len(basis)+1)
	for i := range t.intervals.inverse {
		t.intervals.inverse[i] = 1 / float64(i+1)
	}
	return t, nil
}

// Shift the seven fraction bits into a binary64 mantissa and adjust the
// five-bit biased exponent. Exponent 31 is finite and zero is subnormal.
func intervalMass(w uint32) float64 {
	bits := w >> 20
	if bits < 128 {
		return float64(bits) * 0x1p-37
	}
	return math.Float64frombits((uint64(bits) + (1023-31)<<7) << 45)
}

func (r *intervalRows) integrate(signals []matrix.Vec3) bool {
	var sum [3]float64
	for i, s := range signals {
		if !materialRange(s, math.MaxFloat32) {
			return false
		}
		sum[0] += float64(s[0])
		sum[1] += float64(s[1])
		sum[2] += float64(s[2])
		r.prefix[i+1] = sum
	}
	return true
}

func (t *Transfer) gatherIntervals(start, end int) bool {
	rows := t.intervals
	for i := start; i < end; i++ {
		var r, g, b float64
		for _, w := range rows.row(t.offsets, i) {
			if w == 0 {
				continue
			}
			lo, n := w&16383, w>>14&63
			a, z := &rows.prefix[lo], &rows.prefix[lo+n+1]
			weight := intervalMass(w) * rows.inverse[n]
			r += (z[0] - a[0]) * weight
			g += (z[1] - a[1]) * weight
			b += (z[2] - a[2]) * weight
		}
		v := matrix.Vec3{matrix.Float(r), matrix.Float(g), matrix.Float(b)}
		if !materialRange(v, 65504) {
			return false
		}
		t.values[i] = v
	}
	return true
}
