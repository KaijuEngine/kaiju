package rendering

import (
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/vfx"
)

// The previous path computes the entire tick directory on the host. Compare
// that byte-for-byte against device writes, including every ancestral launch,
// the direct prefix, seed, first serial, and after a gap crossing all rings.
func TestVFXEventScheduleReadback(t *testing.T) {
	spv := vfxModule(t, "vfx_schedule")
	layer := func(name string, rules ...vfx.Event) vfx.Layer {
		return vfx.Layer{Name: name, Capacity: 2048, Lifetime: matrix.Vec2{5 * vfx.Tick, 5 * vfx.Tick}, Events: rules,
			Appearance: vfx.Appearance{Shape: "glow", Size: []matrix.Float{1}, Color: []string{"#ffffff"}}}
	}
	root := layer("start")
	root.Rate = 3600
	root.Emission.Bursts = []vfx.Burst{{Count: 50, Time: 2 * vfx.Tick}}
	left := layer("left", vfx.Event{On: "threshold", Threshold: .4, Source: "start", Count: 2})
	right := layer("right", vfx.Event{On: "death", Source: "start", Count: 1})
	leaf := layer("end", vfx.Event{On: "birth", Source: "left", Count: 1}, vfx.Event{On: "death", Source: "right", Count: 2})
	leaf.EventBudget, leaf.Rate = 200, 120
	leaf.Motion = []vfx.Motion{{Type: "spline", Strength: .1, Points: []matrix.Vec3{{1, 2, 0}, {3, 4, 0}, {5, 6, 0}}}}
	leaf.WindResponse = .5
	plan, err := vfx.Compile(vfx.NewEffect("device", leaf, right, left, root))
	if err != nil {
		t.Fatal(err)
	}
	host, _ := plan.NewGPUPool(1, 1).AcquireSeeded(175)
	device, _ := plan.NewResidentGPUPool(1, 1).AcquireSeeded(175)
	buffers := make([][]uint32, plan.Layers())
	read := func(i int) {
		t.Helper()
		g := device.GPUStream(i)
		if g == nil || len(g.Plan.Schedule) == 0 {
			t.Fatalf("layer %d has no program", i)
		}
		v := vfxView{vfxStorage: &vfxStorage{}, schedule: g.Plan.Schedule, points: g.Plan.Points}
		v.words = packVFX(make([]uint32, 0, vfxInputWords(g)-vfxPointWords(len(v.points))), g, nil)
		v.initialized = buffers[i] != nil
		if !v.initialized {
			buffers[i] = make([]uint32, vfxInputWords(g)+len(v.schedule))
		}
		buf := buffers[i]
		v.tableUpdates(func(offset int, data []uint32) { copy(buf[offset:], data) })
		if v.words[vfxLayerWords+7] != 0 {
			t.Fatal("host uploaded cohort counts")
		}
		out := []uint32{6, 0, 0, 0, 0, 0, 0, 0, 0xdeadbeef}
		if err := offscreen.RunBindings(spv, [][]uint32{buf, out, {0}}, 1, 1); err != nil {
			t.Fatal(err)
		}
		if out[0] != 6 || out[1] != 0 || out[5] != vfxDispatchGroups(g.Live) || out[6] != 1 || out[7] != 1 || out[8] != 0xdeadbeef {
			t.Fatalf("invalid indirect dispatch %v, live %d", out, g.Live)
		}
		want := make([]uint32, vfxInputWords(g))
		packVFXPoints(want, v.points)
		prefix := packVFX(want, host.GPUStream(i), nil)
		// Unused history between the active prefix and immutable motion
		// points may still hold records from the previous lease.
		if k := cap(v.words); !slices.Equal(want[k:], buf[k:len(want)]) {
			t.Fatal("changed immutable motion points")
		}
		if buf[len(want)+1] != 1 || !slices.Equal(prefix, buf[:len(prefix)]) {
			for j, w := range prefix {
				if buf[j] != w {
					t.Fatalf("tick %d layer %d word %d: %x want %x", g.Tick, i, j, buf[j], w)
				}
			}
			t.Fatal("program not initialized")
		}
	}
	step := func(n int) {
		for i := range n {
			for _, h := range []vfx.Player{host, device} {
				h.SetWind(matrix.Vec3{1, matrix.Float(i), 0})
				h.Step(vfx.Tick, matrix.Vec3{matrix.Float(i), 2, -1})
			}
		}
	}
	step(3)
	read(0)
	step(42)
	for i := range plan.Layers() {
		read(i)
	}
	host.Stop()
	device.Stop()
	step(3)
	read(0)
	var reference, stopped vfx.Checkpoint
	if !host.CaptureCheckpoint(&reference) || !device.CaptureCheckpoint(&stopped) {
		t.Fatal("capture during drain")
	}
	host.Restart()
	device.Restart()
	step(6)
	read(0)
	if !host.RestoreCheckpoint(&reference) || !device.RestoreCheckpoint(&stopped) {
		t.Fatal("restore after restart")
	}
	step(1)
	for i := range plan.Layers() {
		read(i)
	}
}

func TestVFXEventScheduleWrap(t *testing.T) {
	spv := vfxModule(t, "vfx_schedule")
	style := vfx.Appearance{Shape: "glow", Size: []matrix.Float{1}, Color: []string{"#ffffff"}}
	root := vfx.Layer{Name: "root", Capacity: 8192, Rate: 4096 * 60,
		Lifetime: matrix.Vec2{2 * vfx.Tick, 2 * vfx.Tick}, Appearance: style}
	const budget = 333
	child := vfx.Layer{Name: "child", EventBudget: budget, Capacity: 1001, WindResponse: .1, Appearance: style,
		Lifetime: matrix.Vec2{3 * vfx.Tick, 3 * vfx.Tick},
		Events:   []vfx.Event{{On: "birth", Source: "root", Count: vfx.MaxParticles}}}
	p, err := vfx.Compile(vfx.NewEffect("overflow", root, child))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := p.NewResidentGPUPool(1, 1).Acquire()
	h.Step(8*vfx.Tick, matrix.Vec3{})
	g := h.GPUStream(1)
	if g == nil || len(g.Plan.Schedule) == 0 || h.Dropped(1) == 0 {
		t.Fatal("expected budget clipping with a device scheduler")
	}
	// 4096 * MaxParticles wraps to zero in uint32. Jump directly to a
	// full window crossing tick rollover and use a non-power-of-two cache.
	g.Tick = 1<<32 + 1
	for _, limit := range []int{0, 80} {
		buf := make([]uint32, vfxInputWords(g)+len(g.Plan.Schedule))
		prefix := packVFX(buf, g, nil)
		copy(buf[vfxInputWords(g):], g.Plan.Schedule)
		batch := SpriteBatch{GPU: g, MaxDraw: limit}
		n := batch.gpuDrawCount(prefix, nil)
		out := make([]uint32, 8)
		if err := offscreen.RunBindings(spv, [][]uint32{buf, out, {0}}, 1, 1); err != nil {
			t.Fatal(err)
		}
		first := (g.Tick + 1 - uint64(g.HistoryCapacity())) * budget
		if n != min(3*budget, batch.DrawCapacity()) || buf[0] != uint32(n) || out[5] != vfxDispatchGroups(n) ||
			buf[4] != uint32(first) || buf[5] != uint32(first>>32) || buf[6] != uint32(first%uint64(child.Capacity)) {
			t.Fatalf("header %v, dispatch %v, expected serial %d, draws %d", buf[:8], out, first, n)
		}
		for i := range g.HistoryCapacity() {
			tick := buf[vfxLayerWords+i*vfxTickWords:]
			if tick[3] != uint32(first)+uint32(i)*budget || tick[7] != budget {
				t.Fatalf("cohort %d: %v", i, tick[:8])
			}
		}
	}
}
