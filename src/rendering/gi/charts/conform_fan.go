// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"errors"
	"io"
	"math"

	"kaijuengine.com/matrix"
)

// The atlas and prepared stream retain the original contact proof. Only
// row identities are needed to regenerate the list of conflicting cells.
// No data from the file is used directly as a shader offset.
func (a *PieceAtlas) PrepareFans(parts []Placement, l Layout, reader io.Reader, writer io.Writer) error {
	return a.prepareFans(parts, l, reader, writer, 40000)
}

// PreparePrivateFans assigns additional output texels only when the
// caller has reserved a variable-size pool. No file-backed aliases.
func (a *PieceAtlas) PreparePrivateFans(parts []Placement, l Layout, limit int) error {
	if a == nil || !a.privateRows || limit < 1 || limit > 65535 {
		return badPrepared
	}
	return a.prepareFans(parts, l, nil, nil, limit)
}

func (a *PieceAtlas) prepareFans(parts []Placement, l Layout, reader io.Reader, writer io.Writer, limit int) error {
	if a == nil || len(a.Taps) > limit || a.fans != nil {
		return badPrepared
	}
	n := len(a.Taps) - len(a.bands)
	if reader != nil {
		var err error
		l, err = BuildCompact(parts, 512, 256, 4)
		if err != nil {
			return err
		}
		a.shared = make([]uint32, n)
	}
	if len(a.shared) != n {
		return badPrepared
	}
	if reader != nil || writer != nil {
		s := preparedStream{r: reader, w: writer}
		preparedRows(&s, a.shared)
		if s.err != nil {
			return s.err
		}
	}
	for _, src := range a.shared {
		if src > uint32(n) || src != 0 && a.shared[src-1] != src {
			return badPrepared
		}
	}
	geo, err := contactGeometry(parts, l)
	if err != nil {
		return err
	}
	patches, err := a.conformPatches(geo)
	if err != nil {
		return err
	}
	if err := a.fanTables(geo, patches, limit); err != nil || !a.ring || a.privateRows {
		return err
	}
	return a.alignRing(geo, patches)
}

// MatchRing selects perimeter interpolation before preparing the atlas.
// Keep all the control sites, even those replaced on ordinary edges,
// to compare the two readers on byte-identical transport.
func (a *PieceAtlas) MatchRing() { a.ring = true }

func (a *PieceAtlas) alignRing(geo []contactFace, patches []conformPatch) error {
	type cell struct{ key, x, y int }
	regular := make(map[cell]bool)
	offset := func(k, x, y int) int {
		dir, r := int(a.fans[k]), a.Rects[k]
		if dir == 0 {
			return 0
		}
		return int(a.fans[dir+1+(y-r.V)*(r.W-1)+x-r.U])
	}
	if err := a.conformCells(geo, func(k, x, y int, _ cachePoly) error {
		if a.fans[k] != 0 && offset(k, x, y) == 0 {
			regular[cell{k, x, y}] = true
		}
		return nil
	}); err != nil {
		return err
	}
	for _, p := range patches {
		k, x, y := p.key, p.x, p.y
		at := int(a.fans[k]) + offset(k, x, y)
		for i, q := range p.vertices {
			if q[0] == float64(x) && regular[cell{k, x - 1, y}] ||
				q[0] == float64(x+1) && regular[cell{k, x + 1, y}] ||
				q[1] == float64(y) && regular[cell{k, x, y - 1}] ||
				q[1] == float64(y+1) && regular[cell{k, x, y + 1}] {
				a.fans[at+5+i*3] = cacheUnknown
			}
		}
	}
	return nil
}

func (a *PieceAtlas) FanWords() int { return len(a.fans) }

// Each flagged rectangle points to a cell directory whose first word
// saves the original packed corner. Cell pointers are directory relative.
func (a *PieceAtlas) PackFans(rects, dst []uint32) error {
	if a == nil || len(a.fans) < len(a.Rects) || len(dst) != len(a.fans) || len(rects) != 3*len(a.Rects) {
		return badPrepared
	}
	copy(dst, a.fans)
	for k, offset := range a.fans[:len(a.Rects)] {
		if offset == 0 {
			continue
		}
		if offset < uint32(len(a.Rects)) || offset >= uint32(len(dst)) {
			return badPrepared
		}
		dst[offset] = rects[3*k]
		rects[3*k] = 0x80000000 | uint32(len(rects)-3*k) + offset
	}
	return nil
}

func (a *PieceAtlas) fanTables(geo []contactFace, patches []conformPatch, limit int) error {
	type site struct {
		key  int
		u, v float32
	}
	// Runtime-only rows have no packet alias. Recognize ring vertices
	// that will use ordinary bilinear support *before* reserving a tap.
	// Older packet streams retain their exact row ordering.
	type cell struct{ key, x, y int }
	var regular map[cell]bool
	if a.privateRows && a.ring {
		regular = make(map[cell]bool)
		if err := a.conformCells(geo, func(k, x, y int, _ cachePoly) error {
			regular[cell{k, x, y}] = true
			return nil
		}); err != nil {
			return err
		}
		for _, p := range patches {
			delete(regular, cell{p.key, p.x, p.y})
		}
	}
	points := make(map[site]uint32)
	used := make([]bool, a.Width*a.Height)
	for _, r := range a.Rects {
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				used[y*a.Width+x] = true
			}
		}
	}
	a.fans = make([]uint32, len(a.Rects))
	tap := 0
	for _, patch := range patches {
		k, x, y := patch.key, patch.x, patch.y
		r := a.Rects[k]
		id := a.Regions.Faces[k]
		f := geo[id]
		frame, err := makeCacheFrame(a.Axes[id], f)
		if err != nil {
			return err
		}
		if a.fans[k] == 0 {
			if a.polar {
				a.fans = append(a.fans, polarTag, 0)
			}
			a.fans[k] = uint32(len(a.fans))
			a.fans = append(a.fans, make([]uint32, 1+(r.W-1)*(r.H-1))...)
		}
		at := int(a.fans[k])
		slot := at + 1 + (y-r.V)*(r.W-1) + x - r.U
		a.fans[slot] = uint32(len(a.fans) - at)
		if len(patch.vertices) < 3 || len(patch.vertices) > 128 {
			return errors.New("charts: fan polygon size")
		}
		var mid cacheUV
		for _, v := range patch.vertices {
			mid = mid.Add(v)
		}
		mid = mid.Scale(1 / float64(len(patch.vertices)))
		local := cacheUV{float64(x), float64(y)}
		bits := func(x float64) uint32 { return math.Float32bits(float32(x)) }
		a.fans = append(a.fans, uint32(len(patch.vertices)), bits(mid[0]-local[0]), bits(mid[1]-local[1]))
		for _, v := range patch.vertices {
			// Lattice corners and the centre reuse the existing field. A
			// non-lattice edge knot approaches the cut from its certified side.
			address := uint32(0xffffffff)
			key := site{k, float32(v[0]), float32(v[1])}
			aligned := regular != nil && (v[0] == float64(x) && regular[cell{k, x - 1, y}] ||
				v[0] == float64(x+1) && regular[cell{k, x + 1, y}] ||
				v[1] == float64(y) && regular[cell{k, x, y - 1}] ||
				v[1] == float64(y+1) && regular[cell{k, x, y + 1}])
			// Near a lattice corner retain ordinary interpolation on this
			// private piece. The vertex stays at its actual position.
			if a.privateRows && !a.projected {
				u := math.Abs(v[0] - math.Round(v[0]))
				w := math.Abs(v[1] - math.Round(v[1]))
				aligned = aligned || (1-u)*(1-w) >= 15.0/16
			}
			if !aligned && (key.u != float32(math.Round(float64(key.u))) || key.v != float32(math.Round(float64(key.v)))) {
				if saved, ok := points[key]; ok {
					address = saved
				} else {
					target := frame.o.Add(frame.u.Scale(v[0])).Add(frame.v.Scale(v[1]))
					anchor := cacheWorld(a.Regions.Anchors[k])
					for shift := 0x1p-22; shift <= 1; shift *= 2 {
						pt := target.Add(anchor.Subtract(target).Scale(shift))
						q, ok := a.query(k, f, matrix.NewVec3(pt[0], pt[1], pt[2]))
						if !ok {
							continue
						}
						for tap < len(used) && used[tap] {
							tap++
						}
						if tap == len(used) || len(a.Taps) >= limit {
							return errors.New("charts: fan site capacity")
						}
						a.Taps = append(a.Taps, uint32(tap))
						a.Queries = append(a.Queries, q)
						a.nFan++
						address = uint32(tap%a.Width) | uint32(tap/a.Width)<<16
						points[key] = address
						tap++
						break
					}
					if address == 0xffffffff {
						return errors.New("charts: invalid one-sided site")
					}
				}
			}
			a.fans = append(a.fans, bits(v[0]-local[0]), bits(v[1]-local[1]), address)
		}
		if len(a.fans) > 250000 {
			return errors.New("charts: fan index capacity")
		}
	}
	return nil
}
