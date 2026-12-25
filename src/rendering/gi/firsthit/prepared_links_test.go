// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	"bytes"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

func TestUnlitPrepared(t *testing.T) {
	f, m, q := transferRoom()
	basis := []Query{{Face: 1, U: .5, V: .25}}
	original, err := NewPieceTransfer(f, m, q, basis)
	if err != nil {
		t.Fatal(err)
	}
	var w bytes.Buffer
	if err = original.WritePieceLinks(&w); err != nil {
		t.Fatal(err)
	}
	raw := w.Bytes()
	var invalid [][]byte
	for _, idx := range []int{0, 4, 8, 12} {
		bad := slices.Clone(raw)
		bad[idx] = 255
		invalid = append(invalid, bad)
	}
	for _, b := range append(invalid, raw[:len(raw)-1]) {
		if _, err = ReadPieceTransfer(bytes.NewReader(b), f, m, q, basis); err == nil {
			t.Fatal("invalid links accepted")
		}
	}
	for _, rho := range []matrix.Vec3{{.5, .25, 0}, {}, {0, .25, .75}} {
		m[1] = ConstantFace(rho, matrix.Vec3{})
		restored, err := ReadPieceTransfer(bytes.NewReader(raw), f, m, q, basis)
		if err != nil {
			t.Fatal(err)
		}
		fresh, err := NewPieceTransfer(f, m, q, basis)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(restored.links, fresh.links) || restored.Unsupported() != fresh.Unsupported() {
			t.Fatal("changed paths")
		}
		lamp := incident.Source{Position: matrix.Vec3{0, 0, .5}, Radiance: matrix.Vec3One(), Constant: 1}
		for _, lights := range [][]incident.Source{{lamp}, nil, {lamp}} {
			a, _, err := fresh.Update(lights)
			b, _, err2 := restored.Update(lights)
			if err != nil || err2 != nil || !slices.Equal(a, b) || (b[0] == matrix.Vec3{}) != (lights == nil || rho == matrix.Vec3{}) {
				t.Fatal("stale material or lamp", a, b, err, err2)
			}
		}
	}
}
