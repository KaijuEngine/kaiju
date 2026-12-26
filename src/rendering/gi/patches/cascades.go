// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"errors"

	"kaijuengine.com/matrix"
)

// Each cascade is an equal-sized cube of cells in world space. A cell
// can contain a different surface on each side of each principal axis.
// The level and signed world coordinates remain stable as the grid moves.
const (
	CascadeTag   = 0x53475032
	Side         = 32
	orientations = 6
	cells        = Side * Side * Side
)

type Volume struct {
	Center matrix.Vec3
	Step   matrix.Float
	Levels int
}

func Around(eye matrix.Vec3, step matrix.Float, levels int) (Volume, error) {
	if levels < 1 || levels > 6 || !(step >= .001 && step <= 1000) {
		return Volume{}, errors.New("patches: invalid cascade configuration")
	}
	// Snap all origins to the coarsest cell so overlapping grids retain
	// the same world-space cell boundaries at every level.
	snap := step * matrix.Float(uint32(1)<<(levels-1))
	for i, x := range eye {
		if !(matrix.Abs(x/step) < 1<<22) {
			return Volume{}, errors.New("patches: invalid cascade focus")
		}
		eye[i] = matrix.Floor(x/snap+.5) * snap
	}
	return Volume{eye, step, levels}, nil
}

// Key distinguishes overlapping coarse and fine cells. Position and
// normal also have to agree before history can be transferred.
type Key struct {
	Level            uint32
	Position, Normal matrix.Vec3
}
type History struct {
	Start uint32
	Sites []Key
}

func (v Volume) lower(step matrix.Float) [3]int {
	var lo [3]int
	for k, c := range v.Center {
		lo[k] = int(matrix.Floor(c/step+.5)) - Side/2
	}
	return lo
}

func (s *Scene) Cascades(faces []Face, v Volume, samples int, mode uint32) (Grid, History, error) {
	return s.cascades(len(faces), v, samples, mode, func(i int) (Face, MappedFace) { return faces[i], MappedFace{} }, nil, nil, Transport{}, nil, nil)
}

// MappedCascades measures coverage before reserving a single packed snapshot.
// The source must be repeatable. Each pass visits faces in primitive order.
// Reserve supplies writable storage that is no longer in use by any GPU reader.
func (s *Scene) MappedCascades(count int, v Volume, samples int, mode uint32, get func(int) (Face, MappedFace), materials []Material, reserve func(int) ([]uint32, error)) (Grid, History, error) {
	return s.MappedTransport(count, v, samples, mode, get, materials, reserve, Transport{})
}

const ProbeSamples = 64
const probeWords = 6 * 4

// Transport enables a second dispatch. The first reads only published
// incident light and writes private temporal samples. Publication then
// reads those samples and writes only the display and feedback field.
type Transport struct {
	DistanceFallback                bool
	DenoisePasses, WarmupMultiplier int
	MultiBounce, SpatialFilter      bool
	TemporalFrames                  int
}

func (t Transport) Enabled() bool {
	return t.MultiBounce || t.SpatialFilter || t.TemporalFrames != 0 || t.DistanceFallback || t.DenoisePasses != 0 || t.WarmupMultiplier != 0
}

func (s *Scene) MappedTransport(count int, v Volume, samples int, mode uint32, get func(int) (Face, MappedFace), materials []Material, reserve func(int) ([]uint32, error), transport Transport) (Grid, History, error) {
	return s.MappedRigid(count, v, samples, mode, get, materials, reserve, transport, nil)
}

// MappedRigid optionally reuses per-instance mesh and coverage data.
// A non-nil cache requires one material per immutable mesh placement
// in scene order, and a source supporting random access. The uncached
// path retains the streaming contract of MappedTransport.
func (s *Scene) MappedRigid(count int, v Volume, samples int, mode uint32, get func(int) (Face, MappedFace), materials []Material, reserve func(int) ([]uint32, error), transport Transport, cache *RigidCache) (Grid, History, error) {
	return s.MappedResident(count, v, samples, mode, get, materials, reserve, transport, cache, nil)
}

// MappedResident can retain immutable mesh and triangle ranges at the
// same offsets in a persistent allocation. Reserve must wait for previous
// readers and zero *resident before returning different storage.
func (s *Scene) MappedResident(count int, v Volume, samples int, mode uint32, get func(int) (Face, MappedFace), materials []Material, reserve func(int) ([]uint32, error), transport Transport, cache *RigidCache, resident *Residency) (Grid, History, error) {
	if resident != nil && cache == nil {
		return Grid{}, History{}, errors.New("patches: residency requires a rigid cache")
	}
	if transport.DenoisePasses < 0 || transport.DenoisePasses > 4 || transport.WarmupMultiplier < 0 || transport.WarmupMultiplier > 8 || (transport.WarmupMultiplier > 0 && samples > 256/transport.WarmupMultiplier) {
		return Grid{}, History{}, errors.New("patches: invalid reconstruction or warm-up settings")
	}
	if transport.TemporalFrames < 0 || transport.TemporalFrames > 256 {
		return Grid{}, History{}, errors.New("patches: temporal frames outside 0..256")
	}
	if len(materials) == 0 || reserve == nil || get == nil {
		return Grid{}, History{}, errors.New("patches: missing mapped input")
	}
	if cache != nil && len(materials) != s.count {
		return Grid{}, History{}, errors.New("patches: missing rigid materials")
	}
	return s.cascades(count, v, samples, mode, get, materials, reserve, transport, cache, resident)
}

func (s *Scene) cascades(count int, v Volume, samples int, mode uint32, get func(int) (Face, MappedFace), materials []Material, reserve func(int) ([]uint32, error), transport Transport, cache *RigidCache, resident *Residency) (Grid, History, error) {
	var out Grid
	var h History
	check, err := Around(v.Center, v.Step, v.Levels)
	if err != nil || check != v || s.Tree == nil || count <= 0 || count > 1<<24 || samples < 1 || samples > 256 {
		return out, h, errors.New("patches: invalid cascaded scene")
	}

	ids := make([]uint32, v.Levels*cells*orientations)
	var objects []rigidObject
	if cache == nil {
		err = v.collect(0, count, get, ids, &h, nil)
	} else {
		objects, err = s.collectRigid(cache, v, count, get, ids, &h)
	}
	if err != nil {
		return Grid{}, History{}, err
	}
	if len(h.Sites) == 0 {
		return Grid{}, History{}, errors.New("patches: empty cache volume")
	}

	var dst []uint32
	var layout *packing
	if reserve != nil {
		if resident != nil {
			layout = newPacking(s.count)
		}
		treeWords := s.treeWords(nil)
		n := int64(treeWords) + int64(count)*19 + int64(len(ids)+len(h.Sites)*patchWords+len(materials)*materialWords)
		if transport.Enabled() {
			n += int64(len(h.Sites)) * 4
			if transport.DistanceFallback {
				n += probeWords
			}
		}
		seen := make(map[*Tile]bool)
		for _, m := range materials {
			for _, t := range []*Tile{m.Base, m.ORM, m.Emissive} {
				if t != nil && !seen[t] {
					n += 2 + int64(len(t.Pixels))
					seen[t] = true
				}
			}
		}
		if n > 1<<30-1 {
			return Grid{}, History{}, errors.New("patches: storage range exceeded")
		}
		if layout != nil && n >= 1<<20 && n+5*(1<<14) < 1<<30 {
			layout.align = 1 << 14
			prefix := count*18 + len(ids) + len(h.Sites)*patchWords
			header := layout.end(s.treeWords(layout) + prefix)
			table := layout.end(header + count)
			pool := layout.end(table + len(materials)*materialWords)
			padded := int(n) + pool - (treeWords + prefix + count + len(materials)*materialWords)
			if resident.MaxWords > 0 && padded > resident.MaxWords {
				layout.align = 0
			} else {
				n = int64(padded)
			}
		}
		dst, err = reserve(int(n))
		if layout != nil {
			layout.next.ImmutableTiles = resident.ImmutableTiles
			layout.next.MaxWords = resident.MaxWords
			layout.old = *resident
			*resident = Residency{}
		}
		if err != nil {
			return Grid{}, History{}, err
		}
		if len(dst) < int(n) {
			return Grid{}, History{}, errors.New("patches: short snapshot allocation")
		}
		dst = dst[:n:n]
	}
	w, err := s.packInto(dst, count, layout)
	if err != nil {
		return out, h, err
	}
	out.triangles = count
	out.BVHBytes = (len(w) - int(w[16])) * 4
	start := len(w)
	table := start + count*18
	if objects != nil {
		// All triangle ranges and cell IDs below are supplied explicitly.
		// Clearing this span would erase the unchanged GPU data.
		w = w[:table+len(ids)]
	} else {
		w = append(w, make([]uint32, table-start+v.Levels*cells*orientations)...)
	}
	w[0], w[2], w[3] = mode, CascadeTag, uint32(v.Levels)
	put(w[4:], v.Center)
	w[7] = Side
	w[20], w[21], w[22] = bits(v.Step), uint32(samples), uint32(table)

	copy(w[table:], ids)
	if objects == nil {
		for i := range count {
			f, _ := get(i)
			packTriangle(w[start+i*18:], f)
		}
	} else {
		cursor := start
		for _, o := range objects {
			layout.triangles(w[:table], cursor, o.triangles)
			cursor += len(o.triangles)
		}
	}
	h.Start = uint32(len(w))
	w[1], w[19] = uint32(len(h.Sites)), h.Start
	w = append(w, make([]uint32, len(h.Sites)*patchWords)...)
	for i, k := range h.Sites {
		at := int(h.Start) + i*patchWords
		put(w[at:], k.Position)
		put(w[at+3:], k.Normal)
	}
	out.Words = w
	if reserve != nil {
		if err = out.mapMaterials(materials, count, func(i int) MappedFace { _, m := get(i); return m }, objects, layout); err != nil {
			return Grid{}, History{}, err
		}
		if transport.Enabled() {
			w := out.Words
			w[10] = uint32(len(w))
			if transport.MultiBounce {
				w[11] |= 1
			}
			if transport.SpatialFilter {
				w[11] |= 2
			}
			w[12] = uint32(transport.TemporalFrames)
			if w[12] == 0 {
				w[12] = 64
			}
			at := len(w)
			w = append(w, make([]uint32, len(h.Sites)*4)...)
			for i, k := range h.Sites {
				w[at+i*4+3] = k.Level
			}
			w[14] = uint32(transport.DenoisePasses)
			w[15] = uint32(transport.WarmupMultiplier)
			if transport.DistanceFallback {
				w[13] = uint32(len(w))
				w = append(w, make([]uint32, probeWords)...)
			}
			out.Words = w
		}
		if len(out.Words) != len(dst) || &out.Words[0] != &dst[0] {
			return Grid{}, History{}, errors.New("patches: snapshot layout mismatch")
		}
	}
	if layout != nil {
		out.BVHBytes = (s.treeWords(nil) - LightOffset - LightWords) * 4
		*resident = layout.next
	}
	return out, h, nil
}

// Saved copies only the persistent site records before reusing a mapped
// snapshot. Callers must make shader writes visible to the host first.
func (h History) Saved(snapshot []uint32) []uint32 {
	return append([]uint32(nil), snapshot[int(h.Start):int(h.Start)+len(h.Sites)*patchWords]...)
}

// Restore reads from a compact Saved slice, so overlapping moves are safe.
func (h History) Restore(dst []uint32, old History, saved []uint32) int {
	count := 0
	h.Carry(old, func(from, to, words uint32) {
		offset := from - old.Start
		copy(dst[to:to+words], saved[offset:offset+words])
		count += int(words) / patchWords
	})
	return count
}

// Carry transfers only identical patches in a static scene. All geometry
// changes invalidate the previous visibility and skip this path.
func (h History) Carry(old History, region func(from, to, words uint32)) {
	ids := make(map[Key]uint32, len(old.Sites))
	for i, key := range old.Sites {
		ids[key] = old.Start + uint32(i)*patchWords
	}
	var from, to, count uint32
	for i, key := range h.Sites {
		a, ok := ids[key]
		if !ok {
			continue
		}
		b := h.Start + uint32(i)*patchWords
		if count != 0 && (a != from+count || b != to+count) {
			region(from, to, count)
			count = 0
		}
		if count == 0 {
			from, to = a, b
		}
		count += patchWords
	}
	if count > 0 {
		region(from, to, count)
	}
}

func (v Volume) collect(first, endFace int, get func(int) (Face, MappedFace), ids []uint32, h *History, order *[]uint32) error {
	// Keep off-volume geometry in the trace scene. A receiver in view
	// can still see light from an object far outside the coarsest level.
	for i := first; i < endFace; i++ {
		f, _ := get(i)
		a, b, c := f.Points[0], f.Points[1], f.Points[2]
		e, r := b.Subtract(a), c.Subtract(a)
		n := e.Cross(r)
		lo := matrix.Vec3Min(a, matrix.Vec3Min(b, c))
		hi := matrix.Vec3Max(a, matrix.Vec3Max(b, c))
		for k := range lo {
			if !(matrix.Abs(lo[k]/v.Step) < 1<<22 && matrix.Abs(hi[k]/v.Step) < 1<<22) {
				return errors.New("patches: invalid scene coordinate")
			}
		}
		if n.LengthSquared() == 0 {
			continue
		} // degenerate, never a ray donor
		n = n.Normal()
		axis := 0
		for k := 1; k < 3; k++ {
			if matrix.Abs(n[k]) > matrix.Abs(n[axis]) {
				axis = k
			}
		}
		orientation := 2 * axis
		if n[axis] < 0 {
			orientation++
		}
		u, t := (axis+1)%3, (axis+2)%3
		step := v.Step
		for level := 0; level < v.Levels; level++ {
			base := v.lower(step)
			valid, covered := true, true
			var begin, end [3]int
			for k := range base {
				begin[k] = max(base[k], int(matrix.Floor(lo[k]/step)))
				end[k] = min(base[k]+Side-1, int(matrix.Floor(hi[k]/step)))
				valid = valid && begin[k] <= end[k]
				// Leave one cell of overlap on both sides of a cascade boundary.
				covered = covered && level > 0 && begin[k] > base[k]+Side/4 && end[k] < base[k]+3*Side/4-1
			}
			if valid && !covered {
				for y := begin[t]; y <= end[t]; y++ {
					for x := begin[u]; x <= end[u]; x++ {
						q, ok := clipped(f.Points, u, t, matrix.Float(x)*step, matrix.Float(y)*step, step)
						if !ok {
							continue
						}
						var cell [3]int
						cell[u], cell[t], cell[axis] = x-base[u], y-base[t], int(matrix.Floor(q[axis]/step))-base[axis]
						if cell[axis] < 0 || cell[axis] >= Side {
							continue
						}
						if level > 0 && min(cell[0], cell[1], cell[2]) > Side/4 && max(cell[0], cell[1], cell[2]) < 3*Side/4-1 {
							continue
						}
						index := orientations*(level*cells+cell[0]+Side*(cell[1]+Side*cell[2])) + orientation
						key := Key{uint32(level), q, n}
						if id := ids[index]; id != 0 {
							// Choose a representative close to the center. A small fragment
							// at a shared edge should not displace a well-covered surface.
							if closer(q, h.Sites[id-1].Position, u, t, x, y, step) {
								h.Sites[id-1] = key
							}
						} else {
							if order != nil {
								*order = append(*order, uint32(index))
							}
							h.Sites = append(h.Sites, key)
							ids[index] = uint32(len(h.Sites))
						}
					}
				}
			}
			step *= 2
		}
	}
	return nil
}
