// Copyright (c) 2015-present Brent Farris. MIT License.
package patches

import (
	"errors"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

// RigidCache keeps only the most recent placements. A BLAS identifies
// immutable mesh positions, indices and UVs. No visibility or radiance
// passes between different placements, even if their cell IDs coincide.
type RigidCache struct {
	volume        Volume
	objects       map[tinybvh.Instance]rigidObject
	Bytes, Reused int
}

type rigidObject struct {
	spans     []receiverRange
	indices   []uint32
	sites     []Key
	triangles []uint32
}

func (obj *rigidObject) bytes() int {
	return cap(obj.spans)*int(unsafe.Sizeof(receiverRange{})) +
		4*(cap(obj.indices)+cap(obj.triangles)) + int(unsafe.Sizeof(Key{}))*cap(obj.sites) +
		int(unsafe.Sizeof(*obj)+unsafe.Sizeof(tinybvh.Instance{}))
}

// Keep each mesh's winning candidate in first-encounter order. Reducing
// those lists in placement order yields the same first ID and nearest
// representative as a single scan, including ties.
func (s *Scene) collectRigid(cache *RigidCache, v Volume, count int, get func(int) (Face, MappedFace), ids []uint32, h *History) ([]rigidObject, error) {
	next := RigidCache{volume: v, objects: make(map[tinybvh.Instance]rigidObject, s.count)}
	objects := make([]rigidObject, s.count)
	move := movement(cache.volume, v)
	first := 0
	for i := range objects {
		p := s.Tree.InstanceAt(uint32(i))
		n := p.BLAS.PrimitiveCount()
		if first+n > count {
			return nil, errors.New("patches: invalid rigid range")
		}
		obj, duplicate := next.objects[p]
		if !duplicate {
			stored, found := cache.objects[p]
			if found {
				obj = stored
				next.Reused += n
			}
			if !found {
				obj.triangles = make([]uint32, n*18)
				if n > rangeFaces {
					obj.spans = make([]receiverRange, (n+rangeFaces-1)/rangeFaces)
				}
				for j := range n {
					f, m := get(first + j)
					if m.Material != i {
						return nil, errors.New("patches: rigid material must follow placement order")
					}
					at := obj.triangles[j*18:]
					packTriangle(at, f)
					if obj.spans != nil {
						obj.spans[j/rangeFaces].include(f.Points, j%rangeFaces == 0)
					}
					for k, uv := range m.UV {
						if !(matrix.Abs(uv[0]) <= matrix.FloatMax && matrix.Abs(uv[1]) <= matrix.FloatMax) {
							return nil, errors.New("patches: invalid rigid UV")
						}
						at[12+2*k], at[13+2*k] = bits(uv[0]), bits(uv[1])
					}
				}
			}
			if !found || v != cache.volume {
				var shift *gridMove
				if found {
					shift = &move
				}
				if err := obj.refresh(v, shift, first, n, get, ids); err != nil {
					return nil, err
				}
			}
			next.Bytes += obj.bytes()
			next.objects[p] = obj
		}
		objects[i] = obj
		first += n
	}
	if first != count {
		return nil, errors.New("patches: inconsistent rigid geometry")
	}
	for _, o := range objects {
		for i, idx := range o.indices {
			id := ids[idx]
			k := o.sites[i]
			if id == 0 {
				h.Sites = append(h.Sites, k)
				ids[idx] = uint32(len(h.Sites))
				continue
			}
			// Recover the original projected center from the linear cell
			// and level. The order of floating-point operations matters.
			axis := int(idx%orientations) / 2
			u, t := (axis+1)%3, (axis+2)%3
			cell := int(idx) / orientations % cells
			xyz := [3]int{cell % Side, cell / Side % Side, cell / (Side * Side)}
			step := v.Step * matrix.Float(uint32(1)<<k.Level)
			base := v.lower(step)
			if closer(k.Position, h.Sites[id-1].Position, u, t, base[u]+xyz[u], base[t]+xyz[t], step) {
				h.Sites[id-1] = k
			}
		}
	}
	*cache = next
	return objects, nil
}

func closer(candidate, previous matrix.Vec3, u, t, x, y int, step matrix.Float) bool {
	center := matrix.Vec2{(matrix.Float(x) + .5) * step, (matrix.Float(y) + .5) * step}
	score := func(p matrix.Vec3) matrix.Float {
		du, dv := p[u]-center[0], p[t]-center[1]
		return du*du + dv*dv
	}
	return score(candidate) < score(previous)
}

func packTriangle(dst []uint32, f Face) {
	a, b, c := f.Points[0], f.Points[1], f.Points[2]
	e, r := b.Subtract(a), c.Subtract(a)
	put(dst, a)
	put(dst[3:], e)
	put(dst[6:], r)
	n := e.Cross(r)
	if n.LengthSquared() != 0 {
		put(dst[9:], n.Normal())
		put(dst[12:], f.Diffuse)
		put(dst[15:], f.Emission)
	}
}
