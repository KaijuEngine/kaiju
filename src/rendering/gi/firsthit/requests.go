// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"errors"
	"math"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

const (
	requestFaceWords = 12
	maxRequestBins   = 1 << 18
)

// Requests adds stable per-triangle 25 cm bins to the Visible binding.
// Nearest is the absolute word offset of Bins packed scores, immediately
// followed by Bins query IDs. Both arrays are writable per frame.
type Requests struct {
	*Visible
	Nearest, Bins int
}

// RequestAxes chooses the first longest directed edge so the whole triangle projects
// into a positive rectangle. The shader dots (point-origin) with each
// scaled axis and clamps both indices to the final bin on a far edge.
func RequestAxes(f incident.Triangle) (origin, u, v matrix.Vec3, cols, rows int) {
	edge := func(i int) matrix.Vec3 { return f.P[(i+1)%3].Subtract(f.P[i]) }
	best := 0
	for i := 1; i < 3; i++ {
		if edge(i).LengthSquared() > edge(best).LengthSquared() {
			best = i
		}
	}
	origin = f.P[best]
	d, c := edge(best), f.P[(best+2)%3].Subtract(origin)
	u = d.Normal()
	v = d.Cross(c).Normal().Cross(u)
	x, y := 4*d.Length(), 4*c.Dot(v)
	if !(x > 0 && x <= maxRequestBins && y > 0 && y <= maxRequestBins) || !vectorBound(u) || !vectorBound(v) {
		return
	}
	return origin, u.Scale(4), v.Scale(4), int(math.Ceil(float64(x))), int(math.Ceil(float64(y)))
}

// PrepareRequests returns the immutable prefix through the display header.
// As in PrepareVisible, allocate Size words and refresh Header and Camera
// after Update. Camera's four vec3 padding words point to the face table,
// bin-to-face map, first score, and bin count. Scores use 20-bit pixel IDs.
func PrepareRequests(faces []incident.Triangle, materials []MaterialFace, guards []uint32, width, height, align int) (*Requests, []uint32, error) {
	if width < 1 || height < 1 || width > (1<<20)/height {
		return nil, nil, errors.New("firsthit: invalid request pixel count")
	}
	v, prefix, err := PrepareVisible(faces, materials, guards, width, height, align)
	if err != nil {
		return nil, nil, err
	}
	// Count before allocation. Recomputing axes avoids a second face table
	// during upload. Check the product before multiplication on 32-bit hosts.
	bins := 0
	for _, f := range faces {
		_, _, _, cols, rows := RequestAxes(f)
		if cols < 1 || rows < 1 || cols > (maxRequestBins-bins)/rows {
			return nil, nil, errors.New("firsthit: invalid or oversized request grid")
		}
		bins += cols * rows
	}
	table := int(v.Camera[0]) + len(guards)
	ids := table + requestFaceWords*len(faces)
	oldDisplay := v.Display
	v.Display = (ids + bins + align/4 - 1) &^ (align/4 - 1)
	shift := v.Display - oldDisplay
	v.Owners += shift
	v.Queries += shift
	v.Results += shift
	r := &Requests{Visible: v, Nearest: v.Size + shift, Bins: bins}
	r.Size = r.Nearest + 2*bins
	r.Header[5], r.Header[7] = uint32(r.Queries), uint32(r.Results)
	r.Camera[3], r.Camera[7], r.Camera[11] = uint32(r.Owners), uint32(table), uint32(ids)
	r.Camera[15], r.Camera[19] = uint32(r.Nearest), uint32(bins)

	data := make([]uint32, r.Owners)
	copy(data, prefix[:table])
	copy(data, r.Header[:])
	copy(data[r.CameraOffset:], r.Camera[:])
	copy(data[r.Display:], prefix[oldDisplay:])
	base := 0
	for i, f := range faces {
		o, u, v, cols, rows := RequestAxes(f)
		row := data[table+i*requestFaceWords:]
		put3(row, o)
		put3(row[4:], u)
		put3(row[8:], v)
		row[3], row[7], row[11] = uint32(r.Nearest+base), uint32(cols), uint32(rows)
		for j := range cols * rows {
			data[ids+base+j] = uint32(i)
		}
		base += cols * rows
	}
	return r, data, nil
}

// EnableSecondary borrows the second incident plane until publication.
// It holds one count, one score per bin and a compact pixel list. On
// small targets assignment keeps the original private-pixel path.
func (r *Requests) EnableSecondary() bool {
	if r == nil || r.Visible == nil || r.Bins < 1 || r.Bins > maxRequestBins || r.Width*r.Height < 1+r.Bins+MaxQueries {
		return false
	}
	r.Header[13] = uint32(r.Owners + r.Width*r.Height)
	return true
}

// AnchorRequests packs an interior barycentric pair in the otherwise
// unused upper half of each inverse face ID. Zero keeps the original
// covered point. The shader still needs a clear segment for every use.
// Call only with the exact geometry and prefix from PrepareRequests.
func (r *Requests) AnchorRequests(faces []incident.Triangle, prefix []uint32) error {
	if r == nil || r.Visible == nil || len(prefix) != r.Owners || len(faces) == 0 ||
		len(faces) > 65536 || r.Bins < 1 || r.Bins > maxRequestBins ||
		uint64(r.Camera[11])+uint64(r.Bins) > uint64(len(prefix)) || int(r.Camera[11])-int(r.Camera[7]) != 12*len(faces) {
		return errors.New("firsthit: invalid anchor layout")
	}
	ids := prefix[r.Camera[11]:][:r.Bins]
	for i, f := range faces {
		o, u, v, cols, rows := RequestAxes(f)
		if cols < 1 || rows < 1 || cols > len(ids)/rows {
			return errors.New("firsthit: mismatched anchor geometry")
		}
		// The directed longest edge occupies [0,w] at y=0. Its
		// opposite vertex (a,h) has a in [0,w] in exact arithmetic.
		k := 0
		for f.P[k] != o {
			k++
		}
		w := f.P[(k+1)%3].Subtract(o).Dot(u)
		c := f.P[(k+2)%3].Subtract(o)
		a, h := c.Dot(u), c.Dot(v)
		if !(w > 0 && h > 0) {
			return errors.New("firsthit: degenerate anchor geometry")
		}
		a = min(w, max(0, a))
		for y := range rows {
			for x := range cols {
				dst := &ids[y*cols+x]
				if *dst != uint32(i) {
					return errors.New("firsthit: invalid anchor face")
				}
				lo, hi := matrix.Float(x), matrix.Float(x+1)
				// Intersect the triangle with this vertical strip. Pick
				// half way up its occupied height in this cell, then at
				// the midpoint of the remaining horizontal interval.
				top := h
				if hi < a {
					top = h * hi / a
				} else if lo >= w {
					continue
				} else if lo > a {
					top = h * (w - lo) / (w - a)
				}
				top = min(top, matrix.Float(y+1))
				if !(top > matrix.Float(y)) {
					continue
				}
				z := (matrix.Float(y) + top) * .5 / h
				left, right := max(lo, z*a), min(hi, w+z*(a-w))
				if !(left < right) {
					continue
				}
				b := ((left+right)*.5 - z*a) / w
				var weights [3]matrix.Float
				weights[k], weights[(k+1)%3], weights[(k+2)%3] = 1-b-z, b, z
				s, t := int(weights[1]*255+.5), int(weights[2]*255+.5)
				if s <= 0 || t <= 0 || s+t >= 255 {
					continue
				}
				p := f.P[0].Add(f.P[1].Subtract(f.P[0]).Scale(matrix.Float(s) / 255)).Add(f.P[2].Subtract(f.P[0]).Scale(matrix.Float(t) / 255))
				d := p.Subtract(o)
				dx, dy := d.Dot(u)-lo, d.Dot(v)-matrix.Float(y)
				if dx > .001 && dx < .999 && dy > .001 && dy < .999 {
					*dst |= uint32(s)<<16 | uint32(t)<<24
				}
			}
		}
		ids = ids[cols*rows:]
	}
	if len(ids) != 0 {
		return errors.New("firsthit: anchor count mismatch")
	}
	return nil
}
