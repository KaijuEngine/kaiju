// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestWeightedTransferMass(t *testing.T) {
	f, m, q := transferRoom()
	// Shrink the emitter so there is significant missing angular mass.
	for i := range f[1].P {
		f[1].P[i][0] /= 16
		f[1].P[i][1] /= 16
	}
	m[1] = ConstantFace(matrix.Vec3{}, matrix.Vec3{1, 0, 1})
	q = append(q, Query{U: .26, V: .5}, Query{U: .3, V: .46})
	for _, n := range []int{16, 32, 64} {
		field, err := NewWeightedTransfer(f, m, q, n)
		if err != nil {
			t.Fatal(err)
		}
		values, changed, err := field.Update(nil)
		if err != nil || !changed || field.Unsupported() != 0 {
			t.Fatal(err, changed, field.Unsupported())
		}
		if len(field.links) != len(q)*n || len(field.weights) != len(field.links) {
			t.Fatal("link budget")
		}
		// For a horizontal receiver and emitter the intersection with
		// z=1 is explicit. No BVH, endpoint assignment or donor pool.
		for i, site := range q {
			start := f[0].P[0].Add(f[0].P[1].Subtract(f[0].P[0]).Scale(site.U)).Add(f[0].P[2].Subtract(f[0].P[0]).Scale(site.V))
			b := transferBuilder{t: field, faces: []transferFace{{normal: matrix.Vec3{0, 0, 1}, lift: matrix.Vec3{0, 0, 1e-6}}}}
			r := b.receiver(site)
			hits := 0
			for k := range weightedDirections {
				z := (matrix.Float(k) + .5) / weightedDirections
				phi := r.phase + 2.39996322973*matrix.Float(k)
				d := r.u.Scale(matrix.Cos(phi)).Add(r.v.Scale(matrix.Sin(phi)))
				p := start.Add(d.Scale((1 - r.p[2]) * matrix.Sqrt(z/(1-z))))
				if p[1] >= -2 && p[1] <= 2-2*matrix.Abs(p[0]) {
					hits++
				}
			}
			var sum int
			for j, id := range field.links[i*n:][:n] {
				w := field.weights[i*n+j]
				if (id == 0) != (w == 0) || int(id) > field.Donors() {
					t.Fatal("invalid packed link", id, w)
				}
				sum += int(w)
			}
			if hits == 0 || hits == weightedDirections || sum != hits {
				t.Fatalf("row %d got weight %d, independent hit count %d", i, sum, hits)
			}
			want := matrix.Float(hits) / weightedDirections
			if values[i] != (matrix.Vec3{want, 0, want}) {
				t.Fatal(values[i], want)
			}
		}
	}
	if _, err := NewWeightedTransfer(f, m, make([]Query, MaxQueries), 64); err == nil {
		t.Fatal("accepted excess weighted link budget")
	}
	if _, err := NewWeightedTransfer(f, m, q, -1); err == nil {
		t.Fatal("accepted negative sample count")
	}
}

func TestWeightedTransferPartition(t *testing.T) {
	t.Run("centroid", func(t *testing.T) { checkTransferPartition(t, transferCentroid) })
	t.Run("stratified", func(t *testing.T) { checkTransferPartition(t, transferStratified) })
	t.Run("shared", func(t *testing.T) { checkTransferPartition(t, transferHierarchy) })
}

func checkTransferPartition(t *testing.T, reduction transferReduction) {
	f, m, _ := transferRoom()
	q := make([]Query, 96)
	for i := range q {
		d := (matrix.Float(i/2) + 1) / 4096
		if i%2 == 0 {
			d = -d
		}
		q[i] = Query{U: .25 + d, V: .5}
	}
	light := incident.Source{Position: matrix.Vec3{1, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}
	for _, seal := range []bool{false, true} {
		if seal {
			f = append(f, incident.Triangle{P: [3]matrix.Vec3{{0, -32, 0}, {0, 32, 0}, {0, 32, 1}}},
				incident.Triangle{P: [3]matrix.Vec3{{0, -32, 0}, {0, 32, 1}, {0, -32, 1}}})
			m = append(m, m[0], m[0])
		}
		field, err := newTransfer(f, m, q, 32, reduction)
		if err != nil {
			t.Fatal(err)
		}
		if field.Donors() != transferDonors {
			t.Fatal("missing donor pressure")
		}
		apply := func(changed bool, lights ...incident.Source) []matrix.Vec3 {
			values, updated, err := field.Update(lights)
			if err != nil || updated != changed {
				t.Fatal(err, updated)
			}
			return slices.Clone(values)
		}
		first := apply(true, light)
		if !slices.Equal(first, apply(false, light)) {
			t.Fatal("idle changed")
		}
		for i, v := range first {
			if seal && i%2 == 0 {
				if v != (matrix.Vec3{}) {
					t.Fatalf("leak on opposite side %d: %v", i, v)
				}
			} else if v[0] <= 0 || v[0] != 2*v[1] || v[2] != 0 {
				t.Fatal("missing colored bounce", i, v)
			}
		}
		moved := light
		moved.Position[0] = -1
		second := apply(true, moved)
		if seal {
			for i, v := range second {
				if (i%2 == 1) != (v == matrix.Vec3{}) {
					t.Fatal("stale lamp path", i, v)
				}
			}
		}
		if !slices.Equal(apply(true), make([]matrix.Vec3, len(q))) || !slices.Equal(apply(true, light), first) {
			t.Fatal("blackout or return")
		}
	}
}

func TestWeightedStrataCapacity(t *testing.T) {
	b := transferBuilder{points: make([]transferPoint, 128)}
	var s transferScratch
	ids := s.ids[:0]
	for i := range b.points {
		b.points[i].query.Face = uint32(i)
		b.points[i].position = matrix.Vec3{matrix.Float(i), 1, 0}
		for range 1 + i%13 {
			ids = append(ids, uint16(i+1))
		}
	}
	var links, weights [32]uint16
	b.stratify(ids, s.groups[:0], links[:], weights[:], nil)
	total := 0
	for i, id := range links {
		if id == 0 || int(id) > len(b.points) || weights[i] == 0 {
			t.Fatal("unassigned stratum", i, id, weights[i])
		}
		total += int(weights[i])
	}
	if total != len(ids) {
		t.Fatal("changed angular mass", total, len(ids))
	}
}
