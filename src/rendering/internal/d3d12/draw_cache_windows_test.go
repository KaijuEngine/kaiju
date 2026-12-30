//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

import (
	"testing"
	"unsafe"
)

func TestBakedProbeDescriptorIdentity(t *testing.T) {
	layout := []binding{{8, 1, viewBuffer}, {14, 1, viewBuffer}}
	b := Bindings{
		Sky:     &SkyField{data: cameraBuffer{resource: 1, bytes: 64}},
		Probes:  &SkyField{data: cameraBuffer{resource: 2, bytes: 512}},
		Buffers: map[uint32][]byte{8: nil, 14: nil},
	}
	snapshot := descriptorSnapshot{valid: true, sky: b.bufferView(8), probes: b.bufferView(14)}
	if !snapshot.matches(layout, b) {
		t.Fatal("unchanged probe field missed")
	}
	b.Probes.data.resource++
	if snapshot.matches(layout, b) {
		t.Fatal("reused old Stage's probe descriptor")
	}
	b.Probes = nil
	if snapshot.matches(layout, b) || b.bufferView(14).resource != 0 || b.bufferView(8) != snapshot.sky {
		t.Fatal("disabling probes failed to preserve the independent sky field")
	}
}

func TestDrawCacheIdentity(t *testing.T) {
	var g graphicsCache
	code := []byte{1, 2, 3}
	sum := g.digest(code)
	if g.digest(code[:2]) == sum || g.digest([]byte{1, 2, 3}) != sum {
		t.Fatal("shader length or contents ignored")
	}
	// The caller can mutate the view and the buffer map between draws.
	tex := &Texture{image: 1, format: RGBA8UNorm, levels: 1}
	layout := []binding{{1, 1, view2D}, {8, 1, viewBuffer}}
	b := Bindings{Textures: map[uint32][]*Texture{1: {tex}}, Buffers: map[uint32][]byte{8: nil}}
	s := &g.bound.descriptors
	*s = descriptorSnapshot{views: []descriptorView{textureView(tex)}, valid: true}
	if !s.matches(layout, b) {
		t.Fatal("identical views missed")
	}
	b.MaxAnisotropy = 2
	if s.matches(layout, b) {
		t.Fatal("reused descriptors after a view changed its filtering")
	}
	b.MaxAnisotropy = 0
	tex.firstMip++
	if s.matches(layout, b) {
		t.Fatal("reused prior mip view")
	}
	tex.firstMip--
	b.Buffers[8] = []byte{1, 2, 3, 4}
	if s.matches(layout, b) {
		t.Fatal("reused null raw buffer for host payload")
	}
	b.Buffers[8] = nil
	b.Sky = &SkyField{data: cameraBuffer{resource: 2, bytes: 8}}
	if s.matches(layout, b) {
		t.Fatal("reused null raw buffer for GPU payload")
	}
	g.bound.state.state = 1
	g.globals.gpu, g.push.gpu, g.instance.gpu = 1, 2, 3
	g.reset()
	if len(g.digests) != 0 || s.valid || g.bound.state.state != 0 || g.globals.gpu|g.push.gpu|g.instance.gpu != 0 {
		t.Fatal("cached command-list state survived reset")
	}
	if len(g.lastDigests) != 3 || g.digest(code) != sum {
		t.Fatal("active shaders lost between frames")
	}
	g.reset()
	if len(g.lastDigests) != 1 || len(g.digests) != 0 {
		t.Fatal("unused shader references retained")
	}
}

func TestWARPDrawCache(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	mesh, program, b := unlitTriangle(t, d)
	color, err := d.NewTarget(4, 4, false)
	if err != nil {
		t.Fatal(err)
	}
	defer color.Close()
	depth, err := d.NewTarget(4, 4, true)
	if err != nil {
		t.Fatal(err)
	}
	defer depth.Close()
	b.Buffers[8] = nil
	inst := [25]float32{0: 1, 5: 1, 10: 1, 15: 1, 16: 1, 19: 1, 22: 1, 23: 1}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&inst)), 100)
	if err := d.Begin(64, 64, [4]float32{}); err != nil {
		t.Fatal(err)
	}
	draw := func(x int32) {
		t.Helper()
		d.Scissor(x, 0, 16, 64)
		if err := d.DrawProgram(&program, mesh, raw, 100, b); err != nil {
			t.Fatal(err)
		}
	}
	draw(0)
	used := d.graphics.tables[0].used
	inst[17], inst[18] = 1, 1
	draw(16)
	if d.graphics.tables[0].used != used {
		t.Fatal("instance change forced a new descriptor table")
	}

	// Reuse the caller's texture slice, first switching the resource and
	// then overwriting that same resource while it is an RTV between draws.
	for i, value := range [][4]float32{{0, 1, 0, 1}, {0, 0, 1, 1}} {
		if err := d.BeginTarget(color, depth, value); err != nil {
			t.Fatal(err)
		}
		if color.Sample() != nil {
			t.Fatal("active render target exposed as SRV")
		}
		if err := d.EndTarget(color, depth); err != nil {
			t.Fatal(err)
		}
		b.Textures[1][0] = color.Sample()
		draw(32 + int32(i)*16)
		if d.graphics.tables[0].used != 2*used {
			t.Fatal("expected exactly one table per texture view")
		}
	}
	// Dynamic storage must force fresh upload descriptors, including when
	// the backing slice changes in place. Cross a heap boundary as well.
	b.Buffers[8] = []byte{1, 2, 3, 4}
	for i := range tableCapacity / used {
		b.Buffers[8][0] = byte(i)
		draw(48)
	}
	if len(d.graphics.tables) < 2 || d.graphics.bound.heaps != d.graphics.tables[1].heaps {
		t.Fatal("failed to switch descriptor heaps")
	}
	b.Buffers[8] = nil
	draw(48)
	if !d.graphics.bound.descriptors.valid {
		t.Fatal("null storage descriptor not restored")
	}
	if err := d.End(); err != nil {
		t.Fatal(err)
	}
	data, w, h, err := d.ScreenshotRGBA()
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][4]byte{{255, 0, 0, 255}, {255, 255, 255, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}} {
		got := [4]byte(data[(w*(h/2)+i*16+8)*4:])
		if got != want {
			t.Errorf("stripe %d got %v, want %v", i, got, want)
		}
	}
}

func TestWARPViewportShaderCache(t *testing.T) {
	d, _ := warpWindow(t, 64, 64)
	globals := make([]byte, 16384)
	var first [2]*byte
	for frame := range 4 {
		if err := d.Begin(64, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		d.SetViewportDisplay(true)
		if err := d.BeginWorld(); err != nil {
			t.Fatal(err)
		}
		pass := &d.world
		if frame%2 != 0 {
			if err := d.bindDistortion(); err != nil {
				t.Fatal(err)
			}
			pass = &d.distortion
		}
		if err := d.EndWorld(globals); err != nil {
			t.Fatal(err)
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		ps := unsafe.SliceData(pass.viewportPS)
		if frame < 2 {
			first[frame] = ps
		} else if ps == nil || first[frame%2] != ps {
			t.Fatalf("viewport PS changed on frame %d", frame)
		}
	}
}

// Measure recording costs without DXGI presentation or waiting for the GPU.
// Each instance stream changes, but geometry and material stay the same.
func BenchmarkWARPDrawProgram(b *testing.B) {
	d, _ := warpWindow(b, 64, 64)
	mesh, program, bindings := unlitTriangle(b, d)
	bindings.Buffers[8] = nil
	var data [25]float32
	data[0], data[5], data[10], data[15] = 1, 1, 1, 1
	data[19], data[22], data[23] = 1, 1, 1
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&data)), 100)
	start := func() {
		if err := d.Begin(64, 64, [4]float32{}); err != nil {
			b.Fatal(err)
		}
		d.Scissor(0, 0, 1, 1)
		if err := d.DrawProgram(&program, mesh, raw, 100, bindings); err != nil {
			b.Fatal(err)
		}
	}
	finish := func() {
		if err := d.End(); err != nil {
			b.Fatal(err)
		}
		if err := d.wait(); err != nil {
			b.Fatal(err)
		}
	}
	// Warm all per-frame caches.
	for range 3 {
		start()
		for range 1024 {
			if err := d.DrawProgram(&program, mesh, raw, 100, bindings); err != nil {
				b.Fatal(err)
			}
		}
		finish()
	}
	start()
	n := 0
	b.ReportAllocs()
	for b.Loop() {
		if n == 1024 {
			b.StopTimer()
			finish()
			start()
			n = 0
			b.StartTimer()
		}
		data[16] = float32(n) / 1024
		if err := d.DrawProgram(&program, mesh, raw, 100, bindings); err != nil {
			b.Fatal(err)
		}
		n++
	}
	finish()
}

func TestD3D12AnisotropyLimit(t *testing.T) {
	view := descriptorView{linear: true, levels: 6}
	for _, limit := range []uint32{0, 1, 2, 4, 8, 16} {
		want, filter := limit, uint32(0x55)
		if limit == 0 {
			want = 16
		} else if limit == 1 {
			filter = 0x15
		}
		if s := view.samplerWithLimit(limit); s.anisotropy != want || s.filter != filter {
			t.Errorf("limit %d: %+v", limit, s)
		}
	}
	for _, v := range []descriptorView{
		{levels: 6}, {linear: true, levels: 1}, {linear: true, depth: true, levels: 6},
	} {
		if v.samplerWithLimit(1) != v.samplerWithLimit(0) {
			t.Errorf("anisotropy override changed unrelated sampler %+v", v)
		}
	}
}

func TestSingleTextureViewIdentity(t *testing.T) {
	var g graphicsCache
	tex := Texture{image: 7, levels: 1}
	before := g.singleView(&tex)
	if g.singleView(&tex) != before {
		t.Fatal("unstable view ID")
	}
	tex.firstMip++
	if g.singleView(&tex) == before {
		t.Fatal("ignored first mip change")
	}
	// Simulate a recycled COM pointer and Texture object.
	tex = Texture{image: 7, levels: 1}
	if g.singleView(&tex) == before {
		t.Fatal("reused a released resource's ID")
	}
	if g.singleView(nil) == (singleTextureView{}) {
		t.Fatal("null texture confused with unwritten descriptor")
	}

	var seen [singleSamplerCount]samplerDescription
	for _, depth := range []bool{false, true} {
		for _, linear := range []bool{false, true} {
			for _, levels := range []uint32{1, 2} {
				v := descriptorView{depth: depth, linear: linear, levels: levels}
				for _, limit := range []uint32{0, 1, 2, 4, 8, 16} {
					i := v.samplerIndex(limit)
					sampler := v.samplerWithLimit(limit)
					if seen[i] != (samplerDescription{}) && seen[i] != sampler {
						t.Fatalf("different samplers map to slot %d at limit %d", i, limit)
					}
					seen[i] = sampler
				}
			}
		}
	}
}

func TestWARPSingleTextureCache(t *testing.T) {
	checkWARPTextureCache(t, false)
}

func TestWARPInterleavedDescriptorCache(t *testing.T) {
	checkWARPTextureCache(t, true)
}

func checkWARPTextureCache(t *testing.T, mixed bool) {
	t.Helper()
	d, _ := warpWindow(t, 64, 64)
	mesh, program, b := unlitTriangle(t, d)
	white := b.Textures[1][0]
	delete(b.Textures, 2)
	if mixed {
		// Five SRVs (texture, buffer, cube, null, white), four samplers.
		b.Buffers = map[uint32][]byte{2: {1, 2, 3, 4}}
		b.Cubes[3] = 1
		b.Textures[4] = []*Texture{nil, white}
	} else {
		b.Buffers, b.Cubes = nil, nil
	}
	other, err := d.NewTexture([]byte{0, 255, 0, 255}, 1, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	inst := [25]float32{0: 1, 5: 1, 10: 1, 15: 1, 16: 1, 17: 1, 18: 1, 19: 1, 22: 1, 23: 1}
	raw := unsafe.Slice((*byte)(unsafe.Pointer(&inst)), 100)
	for frame := range 6 {
		if frame == 4 {
			other.Close()
			replacement, err := d.NewTexture([]byte{0, 0, 255, 255}, 1, 1, false)
			if err != nil {
				t.Fatal(err)
			}
			*other = *replacement
		}
		if err := d.Begin(64, 64, [4]float32{}); err != nil {
			t.Fatal(err)
		}
		if frame >= 2 {
			page := &d.graphics.tables[0]
			if page.views[0] != d.graphics.singleView(white) {
				t.Fatal("stable slot lost across frame reset")
			}
			if frame == 3 {
				// A transient writer such as a compute dispatch can claim the
				// same slots, and must invalidate just the claimed range.
				if _, err := d.tablesFor(1); err != nil {
					t.Fatal(err)
				}
				if mixed && (page.samplerKinds[0] != 0 || page.samplerKinds[1] == 0) {
					t.Fatal("incorrect transient sampler invalidation")
				}
				next := 1
				if mixed {
					next = 3
				}
				if page.views[0].id != 0 || page.views[next].id == 0 {
					t.Fatal("incorrect transient table invalidation")
				}
			}
		}
		draw := func(x int32, tex *Texture) uintptr {
			t.Helper()
			d.Scissor(x, 0, 32, 64)
			b.Textures[1][0] = tex
			if err := d.DrawProgram(&program, mesh, raw, 100, b); err != nil {
				t.Fatal(err)
			}
			if mixed {
				p := &d.graphics.tables[0]
				start := p.used - 5
				views := p.views[start:p.used]
				if views[0] != d.graphics.singleView(tex) || views[1].id != 0 || views[2].id != 0 ||
					views[3] != d.graphics.singleView(nil) || views[4] != d.graphics.singleView(white) {
					t.Fatal("interleaved SRV slots out of sync")
				}
				if p.samplerKinds[start+3] != uint8(textureView(white).samplerIndex(0)+1) {
					t.Fatal("buffer consumed a sampler slot")
				}
				return uintptr(p.samplerKinds[start])
			}
			return d.graphics.bound.descriptors.sampler
		}
		a := draw(0, white)
		c := draw(32, other)
		if a == 0 || c == 0 || (a == c) != (frame < 4) {
			t.Fatal("sampler slot did not track filter mode")
		}
		if err := d.End(); err != nil {
			t.Fatal(err)
		}
		data, w, h, err := d.ScreenshotRGBA()
		if err != nil {
			t.Fatal(err)
		}
		want := [4]byte{0, 255, 0, 255}
		if frame >= 4 {
			want = [4]byte{0, 0, 255, 255}
		}
		if left, right := [4]byte(data[(w*(h/2)+16)*4:]), [4]byte(data[(w*(h/2)+48)*4:]); left != [4]byte{255, 255, 255, 255} || right != want {
			t.Fatalf("frame %d got %v and %v", frame, left, right)
		}
	}
}
