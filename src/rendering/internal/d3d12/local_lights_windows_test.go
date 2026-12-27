//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"encoding/binary"
	"math"
	"syscall"
	"testing"

	"kaijuengine.com/rendering/dxil"
)

func TestLocalLightDescriptorIdentity(t *testing.T) {
	layout := []binding{{localLightBinding, 1, viewBuffer}}
	view := LocalLightBuffer{data: cameraBuffer{resource: 1, bytes: 64}}
	b := Bindings{LocalLights: &view, Buffers: map[uint32][]byte{localLightBinding: nil}}
	s := descriptorSnapshot{valid: true, localLights: b.bufferView(localLightBinding)}
	if !s.matches(layout, b) {
		t.Fatal("unchanged light buffer missed")
	}
	for _, value := range []cameraBuffer{{resource: 1, bytes: 128}, {resource: 2, bytes: 64}, {resource: 1}} {
		view.data = value
		if s.matches(layout, b) {
			t.Fatal("stale light descriptor for changed view", value)
		}
	}
	if b.bufferView(localLightBinding).resource != 0 {
		t.Fatal("empty view must expose a null resource")
	}
}

func TestWARPLocalShadowTiles(t *testing.T) {
	d, _ := warpWindow(t, 80, 64)
	var lights LocalLightBuffer
	defer d.ReleaseLocalLights(&lights)
	atlas, err := d.NewTarget(128, 128, true)
	if err != nil {
		t.Fatal(err)
	}
	defer atlas.Close()
	if err := d.Begin(80, 64, [4]float32{}); err != nil {
		t.Fatal(err)
	}
	for _, count := range []int{16, 4096, 32, 0} {
		if err := d.UploadLocalLights(&lights, make([]uint32, count)); err != nil {
			t.Fatal(err)
		}
		if lights.data.bytes != uint32(count*4) {
			t.Fatal("invalid view size")
		}
	}
	if err := d.BeginShadow(atlas, nil); err != nil {
		t.Fatal(err)
	}
	syscall.SyscallN(method(d.list, 47), d.list, cpuStart(atlas.views), 1, uintptr(math.Float32bits(.25)), 0, 0, 0)
	if err := d.EndTarget(nil, atlas); err != nil {
		t.Fatal(err)
	}
	a, b := [4]int32{0, 0, 64, 64}, [4]int32{64, 64, 128, 128}
	if err := d.BeginShadow(atlas, &a); err != nil {
		t.Fatal(err)
	}
	if err := d.ShadowTile(a, false); err != nil {
		t.Fatal(err)
	}
	if err := d.ShadowTile(b, true); err != nil {
		t.Fatal(err)
	}
	if err := d.ShadowTile([4]int32{1, 1, 129, 129}, true); err == nil {
		t.Fatal("accepted out-of-bounds tile")
	}
	if err := d.EndTarget(nil, atlas); err != nil {
		t.Fatal(err)
	}
	if err := d.End(); err != nil {
		t.Fatal(err)
	}
	data, err := d.ReadTexture(atlas.Sample(), 63, 63, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []float32{1, .25, .25, 1} {
		if got := math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:])); got != want {
			t.Fatalf("tile edge %d depth %f, want %f", i, got, want)
		}
	}
}

// Exercise the actual signed offset, vertex storage lookup and face viewport.
// A translated z and invalid directional index make it impossible to pass by
// accidentally using a directional projection or a clear-only path.
func TestWARPLocalShadowProjection(t *testing.T) {
	d, _ := warpWindow(t, 80, 64)
	mesh, base, b := unlitTriangle(t, d)
	p := Program{DepthOnly: true, VS: dxil.LookupName("depth.vert.spv"), PS: dxil.LookupName("depth.frag.spv"),
		Inputs: append(base.Inputs[:12], Input{12, 43, 1, 64})}
	const offset = 16
	var words [offset + 16]uint32
	var model [68]byte
	for i := range 4 {
		words[offset+i*5] = math.Float32bits(1)
		binary.LittleEndian.PutUint32(model[i*20:], math.Float32bits(1))
	}
	words[offset+14] = math.Float32bits(.125)
	binary.LittleEndian.PutUint32(model[64:], ^uint32(0))
	b.Textures, b.Cubes = nil, nil
	b.Push = binary.LittleEndian.AppendUint32(nil, ^uint32(offset))
	b.Buffers = map[uint32][]byte{localLightBinding: nil}
	b.LocalLights = new(LocalLightBuffer)
	defer d.ReleaseLocalLights(b.LocalLights)
	target, err := d.NewTarget(128, 128, true)
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	if err := d.Begin(80, 64, [4]float32{}); err != nil {
		t.Fatal(err)
	}
	if err := d.UploadLocalLights(b.LocalLights, words[:]); err != nil {
		t.Fatal(err)
	}
	if err := d.BeginShadow(target, nil); err != nil {
		t.Fatal(err)
	}
	face := [4]int32{64, 64, 128, 128}
	if err := d.ShadowTile(face, false); err != nil {
		t.Fatal(err)
	}
	if err := d.DrawProgram(&p, mesh, model[:], 68, b); err != nil {
		t.Fatal(err)
	}
	if err := d.EndTarget(nil, target); err != nil {
		t.Fatal(err)
	}
	if err := d.End(); err != nil {
		t.Fatal(err)
	}
	px, err := d.ReadTexture(target.Sample(), 63, 63, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []float32{1, 1, 1, .625} {
		if got := math.Float32frombits(binary.LittleEndian.Uint32(px[4*i:])); got != want {
			t.Fatalf("projected tile depth at %d was %f, want %f", i, got, want)
		}
	}
}
