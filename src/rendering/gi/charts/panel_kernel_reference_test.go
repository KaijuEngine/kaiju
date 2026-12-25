//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package charts

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
	"math"
	"sync"
)

type responseVector [64]float32
type panelKernel struct {
	features []responseVector
	first    []int
}

func (e *panelExchange) buildKernel(parts []Placement, shift bool) *panelKernel {
	k := &panelKernel{features: make([]responseVector, len(e.basis))}
	var face uint32
	j := 0
	for _, p := range parts {
		k.first = append(k.first, j)
		face += uint32(len(p.Indices) / 3)
		for j < len(e.basis) && e.basis[j].Face < face {
			j++
		}
	}
	k.first = append(k.first, j)
	if j != len(e.basis) {
		panic("incomplete kernel support")
	}
	// Select synthetic endpoints by surface area and clearance only.
	var area float64
	for _, p := range e.poly {
		_, a := panelCentroid(p)
		area += a
	}
	var ends [len(responseVector{})]matrix.Vec3
	start := .25
	if shift {
		start = .75
	}
	j = 0
	mass := 0.
	for i := range ends {
		target := (float64(i) + start) * area / float64(len(ends))
		for j < len(e.poly) && mass <= target {
			_, a := panelCentroid(e.poly[j])
			mass += a
			j++
		}
		p, n, l := e.data(e.basis[j-1])
		o := p.Add(l)
		d := matrix.Float(4)
		if hit, ok := e.tree.Intersect(tinybvh.Ray{Origin: o, Direction: n, Limit: d}); ok {
			d = hit.T
		}
		frac := .2 + .6*math.Mod((float64(i)+start)*.61803398875, 1)
		ends[i] = o.Add(n.Scale(d * matrix.Float(frac)))
	}
	var wg sync.WaitGroup
	for thread := range 4 {
		wg.Go(func() {
			for i := thread; i < len(k.features); i += 4 {
				p, n, l := e.data(e.basis[i])
				o := p.Add(l)
				for z, q := range ends {
					dir := q.Subtract(o)
					dot := dir.Dot(n)
					if dot <= 0 || e.tree.IsOccluded(tinybvh.Ray{Origin: o, Direction: dir, Limit: 1}) {
						continue
					}
					d := float64(dir.LengthSquared())
					if d > 0 {
						k.features[i][z] = float32(float64(dot) / (math.Sqrt(d) * (1 + d)))
					}
				}
			}
		})
	}
	wg.Wait()
	return k
}

type fitObject struct {
	ids   []int
	mass  float64
	slots int
}

func (k *panelKernel) fit(weights []float64, light []matrix.Vec3, limit int) (contactPoint, int, float64) {
	var objects []fitObject
	var total float64
	for i, a := range k.first[:len(k.first)-1] {
		obj := fitObject{slots: 1}
		for j := a; j < k.first[i+1]; j++ {
			if weights[j] > 0 {
				obj.mass += weights[j]
				obj.ids = append(obj.ids, j)
			}
		}
		if obj.mass > 0 {
			total += obj.mass
			objects = append(objects, obj)
		}
	}
	if len(objects) > limit {
		panic("insufficient slots for distinct placements")
	}
	used := len(objects)
	for used < limit {
		high, best := 0., -1
		for j, g := range objects {
			if len(g.ids) <= g.slots {
				continue
			}
			score := g.mass / float64(g.slots*(g.slots+1))
			if score > high {
				high, best = score, j
			}
		}
		if best < 0 {
			break
		}
		objects[best].slots++
		used++
	}
	var rgb contactPoint
	for _, g := range objects {
		if g.slots == len(g.ids) {
			for _, i := range g.ids {
				rgb = rgb.Add(cacheWorld(light[i]).Scale(weights[i]))
			}
			continue
		}
		var mean, remain responseVector
		for _, i := range g.ids {
			w := float32(weights[i] / g.mass)
			for a, v := range k.features[i] {
				mean[a] += w * v
			}
		}
		nearest := func() (best int) {
			cost := float32(math.Inf(1))
			for _, i := range g.ids {
				var d float32
				for a, v := range k.features[i] {
					x := v - remain[a]
					d += x * x
				}
				if d < cost {
					cost, best = d, i
				}
			}
			return best
		}
		// Equal positive coefficients. Minimize the residual moment with each
		// new sample, then exchange samples without ever consuming extra mass.
		slots := make([]int, g.slots)
		for j := range slots {
			for a, v := range mean {
				remain[a] += v
			}
			id := nearest()
			slots[j] = id
			for a, v := range k.features[id] {
				remain[a] -= v
			}
		}
		for range 2 {
			for j, prev := range slots {
				for a, v := range k.features[prev] {
					remain[a] += v
				}
				id := nearest()
				slots[j] = id
				for a, v := range k.features[id] {
					remain[a] -= v
				}
			}
		}
		for _, id := range slots {
			rgb = rgb.Add(cacheWorld(light[id]).Scale(g.mass / float64(g.slots)))
		}
	}
	return rgb, used, total
}
