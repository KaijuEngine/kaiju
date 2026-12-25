//go:build gireference

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"errors"
	"sync/atomic"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/gi/incident"
)

// AttributionDonors reuses the original scene BVH for a direct-light-only
// cost screen. Point order is the supplied surface order. No fake gather
// or transfer of one operator's weights onto a different basis.
func (t *Transfer) AttributionDonors(points []Query, materials []MaterialFace) (*Transfer, error) {
	if len(points) == 0 || len(points) > 65535 || len(materials)*3 != len(t.vertices) {
		return nil, errors.New("invalid attribution basis")
	}
	x := &Transfer{vertices: t.vertices, tree: t.tree, samples: 1, donors: make([]transferDonor, len(points)), radiance: make([]matrix.Vec3, len(points)+1)}
	b := transferBuilder{t: x}
	for i, q := range points {
		if int(q.Face) >= len(materials) || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
			return nil, errors.New("invalid attribution point")
		}
		p := x.vertices[3*q.Face:]
		n := p[1].Subtract(p[0]).Cross(p[2].Subtract(p[0])).Normal()
		extent := matrix.Vec3Max(p[0].Abs(), p[1].Abs(), p[2].Abs())
		lift := n.Scale(max(1e-6, 16*0x1p-23*n.Abs().Dot(extent)))
		pos := b.point(q)
		rho, emission := materials[q.Face].Sample(q.U, q.V)
		x.donors[i] = transferDonor{pos, n, pos.Add(lift), rho, emission}
	}
	return x, nil
}

// AttributionSignals exposes donor outputs only for offline verification
// of the lamp-only screen against Update. The caller may not mutate them.
func (t *Transfer) AttributionSignals() []matrix.Vec3 { return t.radiance[1 : len(t.donors)+1] }

// AttributionStages returns elapsed milliseconds for changed point lamps.
// Mirror Update's uniform and shared branches, including dispatch and join.
// Always recompute, permitting an untimed same-input check against Update.
// Deliberately invalidate the result cache to prevent stale publication.
func (t *Transfer) AttributionStages(lights []incident.Source, timer *chrono.HighResolutionTimer) (stages [3]float64, values []matrix.Vec3, err error) {
	if len(lights) != 1 || lights[0].Kind != incident.PointSource || t.weights != nil || t.offsets != nil || t.quad != nil || t.intervals != nil {
		return stages, nil, errors.New("unsupported attribution case")
	}
	timer.Start()
	var hdr [headerWords]uint32
	if _, err = updateHeader(hdr[:], t.Donors(), 0, lights, 1, 1, 0); err != nil {
		return stages, nil, err
	}
	t.valid = false
	t.count = copy(t.sources[:], lights)
	active := t.sources
	transferWorkers(len(t.donors), func(start, end int) {
		for i := start; i < end; i++ {
			d := &t.donors[i]
			v := d.emission
			if d.diffuse != (matrix.Vec3{}) {
				for _, light := range active[:t.count] {
					if light.Radiance != (matrix.Vec3{}) {
						v.AddAssign(t.direct(d, light).Multiply(d.diffuse))
					}
				}
			}
			t.radiance[i+1] = v
		}
	})
	stages[0] = timer.Stop() * 1000
	if len(t.values) == 0 {
		return stages, nil, nil
	}
	if len(t.radiance) > len(t.donors)+1 {
		t.reduceDonors()
		stages[1] = timer.Stop()*1000 - stages[0]
	}
	var failed atomic.Bool
	transferWorkers(len(t.values), func(start, end int) {
		if t.shared != nil {
			if !t.gatherShared(start, end) {
				failed.Store(true)
			}
			return
		}
		weight := 1 / matrix.Float(t.samples)
		for i := start; i < end; i++ {
			var r, g, b matrix.Float
			for _, id := range t.links[i*t.samples:][:t.samples] {
				v := &t.radiance[id]
				r += v[0]
				g += v[1]
				b += v[2]
			}
			value := matrix.Vec3{r * weight, g * weight, b * weight}
			if !materialRange(value, 65504) {
				failed.Store(true)
				return
			}
			t.values[i] = value
		}
	})
	if failed.Load() {
		return stages, nil, errors.New("attributed transfer outside publication range")
	}
	stages[2] = timer.Stop()*1000 - stages[0] - stages[1]
	return stages, t.values, nil
}
