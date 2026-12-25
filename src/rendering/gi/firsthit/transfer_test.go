// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func transferRoom() ([]incident.Triangle, []MaterialFace, []Query) {
	faces := []incident.Triangle{
		{P: [3]matrix.Vec3{{-32, -32, 0}, {32, -32, 0}, {0, 32, 0}}},
		{P: [3]matrix.Vec3{{-32, -32, 1}, {0, 32, 1}, {32, -32, 1}}},
	}
	mats := []MaterialFace{ConstantFace(matrix.Vec3{}, matrix.Vec3{}), ConstantFace(matrix.Vec3{.5, .25, 0}, matrix.Vec3{})}
	return faces, mats, []Query{{Face: 0, U: .25, V: .5}}
}

func TestTransferChange(t *testing.T) {
	f, m, q := transferRoom()
	for _, n := range []int{16, 32, 64} {
		x, err := NewTransfer(f, m, q, n)
		if err != nil {
			t.Fatal(err)
		}
		if x.Donors() != n || x.Unsupported() != 0 || x.Bytes() < n*2 {
			t.Fatal(x.Donors(), x.Unsupported(), x.Bytes())
		}
		l := incident.Source{Position: matrix.Vec3{0, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}
		apply := func(changed bool, lights ...incident.Source) matrix.Vec3 {
			got, updated, err := x.Update(lights)
			if err != nil || updated != changed || len(got) != 1 {
				t.Fatal(got, updated, err)
			}
			return got[0]
		}
		lit := apply(true, l)
		if lit[0] <= 0 || lit[0] > .5/math.Pi || lit[0] != 2*lit[1] || lit[2] != 0 || apply(false, l) != lit {
			t.Fatal(lit)
		}
		moved := l
		moved.Position[0] = 6
		if v := apply(true, moved); v[0] <= 0 || v[0] >= lit[0] {
			t.Fatal(v)
		}
		moved.Position[2] = -1 // the receiver now blocks every donor shadow
		if apply(true, moved) != (matrix.Vec3{}) || apply(true, l) != lit || apply(true) != (matrix.Vec3{}) || apply(true, l) != lit {
			t.Fatal("lamp response, shadow, or restoration")
		}
		spot := l
		spot.Kind = incident.SpotSource
		spot.Cutoff, spot.OuterCutoff = .7, .5
		spot.Direction = matrix.Vec3{0, 0, -1}
		if apply(true, spot) != (matrix.Vec3{}) {
			t.Fatal("away spot")
		}
		spot.Direction[2] = 2
		if v := apply(true, spot); v[0] <= 0 || v[0] >= lit[0] {
			t.Fatal(v)
		}
		l.ClusterRange = .1
		if apply(true, l) != (matrix.Vec3{}) {
			t.Fatal("light beyond range")
		}
	}
}

func TestTransferPartition(t *testing.T) {
	f, m, _ := transferRoom()
	block := []incident.Triangle{
		{P: [3]matrix.Vec3{{0, -32, 0}, {0, 32, 0}, {0, 32, 1}}},
		{P: [3]matrix.Vec3{{0, -32, 0}, {0, 32, 1}, {0, -32, 1}}},
	}
	// Both receivers and all donors lie on continuous triangles. Oversubscribe
	// the donor pool so these checks include replaced first-hit positions.
	q := make([]Query, 2048)
	for i := range q {
		u := matrix.Float(.25) + (matrix.Float(i%1024)+.5)/65536
		if i < 1024 {
			u = .5 - u
		}
		q[i] = Query{Face: 0, U: u, V: .5}
	}
	l := incident.Source{Position: matrix.Vec3{1, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}
	for _, sealed := range []bool{true, false} {
		faces, materials := f, m
		if sealed {
			faces = append(faces, block...)
			materials = append(materials, m[0], m[0])
		}
		x, err := NewTransfer(faces, materials, q, 32)
		if err != nil {
			t.Fatal(err)
		}
		if x.Donors() != transferDonors {
			t.Fatal(x.Donors())
		}
		v, changed, err := x.Update([]incident.Source{l})
		if err != nil || !changed {
			t.Fatal(err)
		}
		for i, point := range v {
			if sealed && i < len(q)/2 {
				if point != (matrix.Vec3{}) {
					t.Fatalf("transfer through divider at %d: %v", i, point)
				}
			} else if point[0] <= 0 {
				t.Fatalf("missing positive at %d", i)
			}
		}
	}
}

func TestTransferReject(t *testing.T) {
	f, m, q := transferRoom()
	reject := func(f []incident.Triangle, m []MaterialFace, q []Query, n int) {
		if x, err := NewTransfer(f, m, q, n); err == nil || x != nil {
			t.Fatal("accepted malformed transfer")
		}
	}
	reject(f, m, q, 0)
	reject(f, m, q, 8)
	reject(f, m, nil, 16)
	reject(f, m, make([]Query, MaxQueries+1), 16)
	reject(f, m, []Query{{U: matrix.Float(math.NaN())}}, 16)
	reject(f, m, []Query{{U: .6, V: .5}}, 16)
	reject(f, m, []Query{{Face: 2}}, 16)
	reject(f, m[:1], q, 16)
	reject(f, []MaterialFace{m[0], {}}, q, 16)
	reject([]incident.Triangle{f[0], {}}, m, q, 16)
	x, err := NewTransfer(f, m, q, 16)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]incident.Source{
		make([]incident.Source, 33),
		{{Kind: incident.DirectionalSource}},
		{{Constant: -1}},
		{{Position: matrix.Vec3{0, matrix.Float(math.NaN()), 0}}},
		{{Position: matrix.Vec3{0, 0, .5}, Radiance: matrix.Vec3{1e10, 0, 0}}},
	} {
		if v, changed, err := x.Update(bad); err == nil || changed || v != nil {
			t.Fatal(v, changed, err)
		}
	}
	if v, change, err := x.Update(nil); err != nil || !change || v[0] != (matrix.Vec3{}) {
		t.Fatal(v, change, err)
	}
	m[1] = ConstantFace(matrix.Vec3{}, matrix.Vec3{3, 0, 0})
	x, err = NewTransfer(f, m, q, 16)
	if err != nil {
		t.Fatal(err)
	}
	m[1].Material.Strength = 0
	if v, change, err := x.Update(nil); err != nil || !change || v[0] != (matrix.Vec3{3, 0, 0}) {
		t.Fatal(v, change, err)
	}
}

// Coverage-only diagnostic. Use a uniform emitter for every face. The
// unsupported count is then the exact loss relative to the same unshared
// cosine hits. This is not a matched gameplay or actual lamp error test.
func TestTransferCoverage(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_CHART_INPUT")
	if dir == "" {
		t.Skip("requires saved public chart inputs")
	}
	for _, name := range []string{"textured", "nocturne"} {
		data, err := os.ReadFile(filepath.Join(dir, name+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var scene struct {
			Objects []struct {
				Positions   []matrix.Vec3
				Indices     []uint32
				Translation matrix.Vec3
			}
		}
		if err := json.Unmarshal(data, &scene); err != nil {
			t.Fatal(err)
		}
		var faces []incident.Triangle
		var area []matrix.Float
		var total matrix.Float
		for _, obj := range scene.Objects {
			for i := 0; i < len(obj.Indices); i += 3 {
				var f incident.Triangle
				for k := range f.P {
					f.P[k] = obj.Positions[obj.Indices[i+k]].Add(obj.Translation)
				}
				faces = append(faces, f)
				total += f.P[1].Subtract(f.P[0]).Cross(f.P[2].Subtract(f.P[0])).Length() * .5
				area = append(area, total)
			}
		}
		mats := slices.Repeat([]MaterialFace{ConstantFace(matrix.Vec3{}, matrix.Vec3{1, 0, 0})}, len(faces))
		q := make([]Query, 16384)
		for i := range q {
			face, _ := slices.BinarySearch(area, (matrix.Float(i)+.5)/matrix.Float(len(q))*total)
			a := matrix.Sqrt(matrix.Float((i*1531)%16384) / 16384)
			b := matrix.Float((i*10321)%16384) / 16384
			q[i] = Query{Face: uint32(face), U: a * (1 - b), V: a * b}
		}
		x, err := NewTransfer(faces, mats, q, 32)
		if err != nil {
			t.Fatal(err)
		}
		v, _, err := x.Update(nil)
		if err != nil {
			t.Fatal(err)
		}
		var accepted int
		for _, value := range v {
			accepted += int(value[0] * 32)
		}
		if accepted == 0 || accepted+x.Unsupported() > len(x.links) || x.Donors() > transferDonors {
			t.Fatal("invalid counters")
		}
		t.Logf("%s faces=%d sites=%d donors=%d bytes=%d supported=%d lost=%d uniform emitter loss=%.3f%%", name, len(faces), len(q), x.Donors(), x.Bytes(), accepted, x.Unsupported(), 100*float64(x.Unsupported())/float64(accepted+x.Unsupported()))
	}
}
