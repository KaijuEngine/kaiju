//go:build gisplit

package meshgi

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/offscreen"
)

type sharedSegment struct {
	origin, delta vec
	limit         scalar
}

// splitBlocked stops at .99999 of its input delta. Preserve the actual
// endpoint, including Safe's extra distance, and count rounding effects
// separately by rechecking this encoding on CPU.
func (r sharedSegment) packedDelta() vec {
	return r.delta.Scale(r.limit / .99999)
}

// Replay only receiver-to-donor visibility. Each resident snapshot contains
// exactly the segments reaching the occlusion test in the live Flux gather.
// Lamp rasterization, hierarchy selection, complementary hemisphere rays,
// illumination, packing and output display are excluded from the timed loop.
func TestSharedGPU(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_GPU")
	if dir == "" {
		t.Skip("set KAIJU_GI_GPU to shared shader directory")
	}
	shader, err := os.ReadFile(filepath.Join(dir, "shared.spv"))
	if err != nil {
		t.Fatal(err)
	}
	var tm chrono.HighResolutionTimer
	tm.Start()
	names, w, c, l, _ := experiment27(t)
	load := ms(tm.Elapsed())
	tm.Start()
	hits := areaPack(w, c, false)
	discover := ms(tm.Elapsed())
	if len(hits) != 474 {
		t.Fatal("unexpected receiver count", len(hits))
	}
	tm.Start()
	bvh := splitBVH(w)
	build := ms(tm.Elapsed())
	frames := [2]int{29, 89}
	for _, name := range names {
		tm.Start()
		f := newSharedWorld(name, w, Screen{}).(*sharedFlux)
		var snapshots [2][]sharedSegment
		for j, frame := range frames {
			_, lamp := moved27(c, l, "relight", frame)
			f.Relight(lamp)
			var signal scalar
			emit := func(origin, delta vec, limit scalar) {
				snapshots[j] = append(snapshots[j], sharedSegment{origin, delta, limit})
			}
			for _, h := range hits {
				signal += luminance(f.QuerySegments(h, emit))
			}
			if !(signal > 0) || len(snapshots[j]) == 0 {
				t.Fatal("empty capture", name, frame)
			}
		}
		capture := ms(tm.Elapsed())
		if slices.Equal(snapshots[0], snapshots[1]) {
			t.Fatal("unchanged light", name)
		}
		tm.Start()
		const header = 12
		a, b := len(snapshots[0]), len(snapshots[1])
		width := max(a, b)
		d := make([]uint32, header+6*(a+b)+width+len(bvh))
		d[1], d[2] = uint32(a), uint32(b)
		d[3], d[4] = header, uint32(header+6*a)
		d[5] = uint32(header + 6*(a+b))
		d[10] = d[5] + uint32(width)
		copy(d[d[10]:], bvh)
		var results [2][]uint32
		for j, records := range snapshots {
			results[j] = make([]uint32, len(records))
			for i, r := range records {
				start := int(d[3+j]) + 6*i
				for k, v := range r.origin {
					d[start+k] = splitFloat(v)
				}
				for k, v := range r.packedDelta() {
					d[start+3+k] = splitFloat(v)
				}
			}
		}
		passes := []offscreen.Pass{{SPIRV: shader, GroupsX: uint32((width + 63) / 64), GroupsY: 1}}
		pack := ms(tm.Elapsed())
		var init float64
		var submits uint32
		tm.Start()
		err := offscreen.RunMappedSequence(passes, d, func(mapped []uint32, submit func() error) error {
			init = ms(tm.Elapsed())
			dispatch := func() error {
				// The host changes only this word after the preceding fence.
				mapped[0] = submits
				submits++
				return submit()
			}
			for run := 1; run <= 3; run++ {
				var times [120]float64
				var warm, sum float64
				for i := -32; i < len(times); i++ {
					tm.Start()
					if err := dispatch(); err != nil {
						return err
					}
					dt := ms(tm.Elapsed())
					if i == -32 {
						warm = dt
					}
					if i >= 0 {
						times[i] = dt
						sum += dt
					}
				}
				slices.Sort(times[:])
				t.Logf("SHAREDGPURUN,%s,%d,%.7f,%.7f,%.7f,%.7f,%.7f", name, run, warm, sum/120, times[113], times[118], times[119])
			}
			for _, result := range results {
				if err := dispatch(); err != nil {
					return err
				}
				copy(result, mapped[d[5]:])
			}
			tm.Start()
			return nil
		})
		teardown := ms(tm.Elapsed())
		if err != nil {
			t.Fatal(err)
		}
		if submits != 458 {
			t.Fatal("wrong submission count", submits)
		}
		t.Logf("SHAREDGPUSETUP,%s,%d,%d,%d,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f,%d", name, len(hits), 4*len(d), 4*len(bvh), load, discover, build, capture, pack, init, teardown, submits)
		for j, records := range snapshots {
			var cpu, gpu, different, rescaled int
			for i, r := range records {
				word := results[j][i]
				if word>>1 != 456+uint32(j) {
					t.Fatal("stale visibility", name, j, i, word)
				}
				got := word&1 != 0
				want := w.Occluded(r.origin, r.delta, r.limit)
				if got {
					gpu++
				}
				if want {
					cpu++
				}
				if got != want {
					different++
				}
				if w.Occluded(r.origin, r.packedDelta(), .99999) != want {
					rescaled++
				}
			}
			if cpu == 0 || cpu == len(records) || gpu == 0 || gpu == len(records) {
				t.Fatal("degenerate visibility", name, j, cpu, gpu)
			}
			t.Logf("SHAREDGPUPARITY,%s,%d,%d,%d,%d,%d,%d", name, frames[j], len(records), cpu, gpu, different, rescaled)
		}
	}
}
