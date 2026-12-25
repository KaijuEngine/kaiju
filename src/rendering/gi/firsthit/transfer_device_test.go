// Copyright (c) 2015-present Brent Farris. MIT License.

package firsthit

import (
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
	"kaijuengine.com/tinybvh"
)

func TestDeviceTransfer(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("device transfer requires FP32")
	}
	if len(DeviceTransferShader)%4 != 0 || len(DeviceTransferShader) < 20 || binary.LittleEndian.Uint32(DeviceTransferShader) != 0x07230203 {
		t.Fatal("invalid compute module")
	}
	f, m, q := transferRoom()
	m[1] = ConstantFace(matrix.Vec3{.5, .25, 0}, matrix.Vec3{0, 0, 1})
	field, err := NewTransfer(f, m, q, 32)
	if err != nil {
		t.Fatal(err)
	}
	const tap = 512*256 - 1
	words, err := NewDeviceTransfer(field, f, []uint32{tap}, 512, 256)
	if err != nil {
		t.Fatal(err)
	}
	push, err := DeviceTransferPush(nil, 512, 256)
	if err != nil || push != [16]uint32{0, 2 * (tap + 1)} {
		t.Fatal(push, err)
	}
	h := words[push[1]:][:12]
	if !slices.Equal(h[:4], []uint32{32, 1, 3, 2}) || h[4] != push[1]+12 || h[5] != h[4]+24 || h[6] != h[5]+24 ||
		h[7] != h[6]+15*32 || h[8] != h[7]+16 || h[9] != h[8]+1 || h[10] != 32 || h[11] != 0 ||
		words[h[8]] != tap || len(words) != int(h[9])+4*33 {
		t.Fatal("invalid field layout", h)
	}
	for _, area := range [][]uint32{words[:push[1]], words[h[9]:]} {
		for _, v := range area {
			if v != 0 {
				t.Fatal("output and scratch must start black")
			}
		}
	}
	g := Geometry{Nodes: words[h[4]:h[5]], Faces: words[h[5]:h[6]]}
	for i, d := range field.donors {
		src := words[int(h[6])+15*i:]
		for k, want := range []matrix.Vec3{d.point, d.normal, d.origin, d.diffuse, d.emission} {
			if replayXYZ(src[3*k:]) != replayVec(want) {
				t.Fatal("donor", i, k)
			}
		}
		for _, z := range []matrix.Float{.5, -1} {
			r := tinybvh.Ray{Origin: matrix.Vec3(replayXYZ(src[6:])), Limit: 1}
			r.Direction = matrix.Vec3{0, 0, z}.Subtract(r.Origin)
			_, blocked, _ := replayGeometry(g, r, true, int(h[2]))
			if blocked != (z < 0) || blocked != field.tree.IsOccluded(r) {
				t.Fatal("lifted segment", i, z, blocked)
			}
		}
	}
	// The lamp endpoint is excluded. At the origin a hit is a blocker.
	for _, s := range []struct {
		z, d    matrix.Float
		blocked bool
	}{{.5, -.5, false}, {0, -.5, true}, {.5, -.50001, true}} {
		r := tinybvh.Ray{Origin: matrix.Vec3{0, 0, s.z}, Direction: matrix.Vec3{0, 0, s.d}, Limit: 1}
		_, blocked, _ := replayGeometry(g, r, true, int(h[2]))
		if blocked != s.blocked || blocked != field.tree.IsOccluded(r) {
			t.Fatal("segment boundary", s)
		}
	}
	for i, id := range field.links {
		if uint16(words[int(h[7])+i/2]>>(16*(i&1))) != id {
			t.Fatal("link", i)
		}
	}
	empty, err := NewTransfer(f[:1], m[:1], q, 32)
	if err != nil {
		t.Fatal(err)
	}
	black, err := NewDeviceTransfer(empty, f[:1], []uint32{0}, 1, 1)
	if err != nil || black[2] != 0 || len(black) != int(black[2+9])+4 {
		t.Fatal("zero-donor sentinel", err)
	}
}

func TestDeviceTransferRejects(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("device transfer requires FP32")
	}
	f, m, q := transferRoom()
	field, err := NewTransfer(f, m, append(q, q...), 32)
	if err != nil {
		t.Fatal(err)
	}
	taps := []uint32{1, 0}
	check := func(x *Transfer, faces []incident.Triangle, indices []uint32) {
		t.Helper()
		if words, err := NewDeviceTransfer(x, faces, indices, 2, 1); err == nil || words != nil {
			t.Fatal("invalid input accepted")
		}
	}
	check(nil, f, taps)
	check(field, f, []uint32{1, 1})
	check(field, f, []uint32{0, 2})
	check(field, f, taps[:1])
	check(field, []incident.Triangle{f[1], f[0]}, taps)
	field.samples = 16
	check(field, f, taps)
	field.samples = 32
	field.weights = []uint16{1}
	check(field, f, taps)
	field.weights = nil
	field.links[0] = 65535
	check(field, f, taps)
	field.links[0] = 0
	field.donors[0].emission[0] = deviceRadianceLimit + 1
	check(field, f, taps)
}

func TestDeviceTransferPush(t *testing.T) {
	if matrix.FloatBits != 32 {
		t.Skip("device transfer requires FP32")
	}
	l := incident.Source{Position: matrix.Vec3{-.8, 2.3, 1.1}, Radiance: matrix.Vec3{16, 14, 12}, Constant: 1, Linear: .05, Quadratic: .45, ClusterRange: 10}
	p, err := DeviceTransferPush([]incident.Source{l}, 512, 256)
	if err != nil || p[0] != 0 || p[1] != 262144 || p[2] != 1 || p[3] != 0 || replayXYZ(p[4:]) != replayVec(l.Position) ||
		math.Float32frombits(p[7]) != 10 || replayXYZ(p[8:]) != replayVec(l.Radiance) || replayXYZ(p[11:]) != (replayVec{1, .05, .45}) {
		t.Fatal("point lamp layout", p, err)
	}
	l.Radiance = matrix.Vec3{}
	if p, err := DeviceTransferPush([]incident.Source{l}, 1, 1); err != nil || p[2] != 1 || replayXYZ(p[8:]) != (replayVec{}) {
		t.Fatal("blackout", p, err)
	}
	for _, lights := range [][]incident.Source{
		{l, l}, {{Kind: incident.DirectionalSource}}, {{Kind: incident.SpotSource}},
		{{Constant: -1}}, {{Radiance: matrix.Vec3{16, 0, 0}}},
		{{Position: matrix.Vec3{matrix.Float(math.NaN()), 0, 0}}}, {{ClusterRange: matrix.Float(math.Inf(1))}},
	} {
		if _, err := DeviceTransferPush(lights, 1, 1); err == nil {
			t.Fatal("invalid light", lights)
		}
	}
	for _, w := range []int{0, -1, 513, math.MaxInt} {
		if _, err := DeviceTransferPush(nil, w, 256); err == nil {
			t.Fatal("invalid extent", w)
		}
	}
}
