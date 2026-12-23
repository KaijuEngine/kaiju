//go:build gisplit

package meshgi

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/offscreen"
)

// Optimistic first-order solve. The receiver rows, scene and lamp trajectory
// stay resident. Camera changes, presentation and later orders are excluded.
func TestAreaGPU(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_GPU")
	if dir == "" {
		t.Skip("set KAIJU_GI_GPU to area shader directory")
	}
	var timer chrono.HighResolutionTimer
	timer.Start()
	names, w, c, l, _ := experiment27(t)
	load := ms(timer.Elapsed())
	timer.Start()
	hits := areaPack(w, c, false)
	discover := ms(timer.Elapsed())
	if len(hits) != 474 {
		t.Fatal("unexpected gallery receivers", len(hits))
	}
	timer.Start()
	bvh := splitBVH(w)
	trace := ms(timer.Elapsed())
	passes := make([]offscreen.Pass, 3)
	for i := range passes {
		code, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("a%d.spv", i)))
		if err != nil {
			t.Fatal(err)
		}
		passes[i] = offscreen.Pass{SPIRV: code, GroupsX: 1, GroupsY: 1}
	}
	for _, name := range names {
		n, _ := areaLayout(name)
		timer.Start()
		table := compileLayout(name, w, Screen{}, hits)
		build := ms(timer.Elapsed())
		donors := len(table.Donors)
		// Pre-recording lamp visibility is a counterfactual. This does
		// not support arbitrary lighting. Include its build and storage.
		extra := 0
		if name == "mask" {
			extra = 4 * donors
		}

		if donors <= 1 || len(table.Links) != n*len(hits) {
			t.Fatal("invalid area table", name)
		}
		passes[1].GroupsX = uint32((donors - 1 + 63) / 64)
		passes[2].GroupsX = uint32(len(hits))
		timer.Start()
		// d[0] is advanced by pass zero. d[11:14] is the current lamp,
		// d[14:17] its power and d[17:137] the 120 sampled lamp x positions.
		const header = 17 + 120 + 2
		d := make([]uint32, header+n+12*donors+len(table.Links)+6*len(hits)+len(bvh)+extra)
		d[1], d[2], d[3] = uint32(donors), uint32(len(hits)), uint32(n)
		d[4] = header
		d[5] = d[4] + 9*d[1]
		d[6] = d[5] + uint32(len(table.Links))
		d[7] = d[6] + 3*d[1]
		d[8] = d[7] + 3*d[2]
		d[9] = d[8] + 3*d[2]
		d[10] = d[9] + d[3]
		for j, weight := range table.weights {
			d[int(d[9])+j] = splitFloat(weight)
		}
		write := func(at uint32, v vec) {
			for k, x := range v {
				d[at+uint32(k)] = splitFloat(x)
			}
		}
		write(11, l.Position)
		write(14, l.Power)
		for j := range 120 {
			_, lamp := moved27(c, l, "relight", j)
			d[17+j] = splitFloat(lamp.Position[0])
		}
		for j, h := range table.Donors {
			at := d[4] + 9*uint32(j)
			write(at, h.Position)
			write(at+3, h.Normal)
			write(at+6, h.Albedo)
		}
		for j, h := range hits {
			write(d[7]+3*uint32(j), h.Albedo)
		}
		for _, id := range table.Links {
			if id >= d[1] {
				t.Fatal("out of range donor", id)
			}
		}
		copy(d[d[5]:], table.Links)
		copy(d[d[10]:], bvh)
		pack := ms(timer.Elapsed())
		if extra != 0 {
			timer.Start()
			mask := d[len(d)-extra:]
			d[137] = uint32(len(d) - extra)
			parallel(donors-1, func(i int) {
				h := table.Donors[i+1]
				origin := h.Position.Add(h.Normal.Scale(offset))
				for j := range 120 {
					_, lamp := moved27(c, l, "relight", j)
					delta := lamp.Position.Subtract(origin)
					if h.Normal.Dot(delta) > 0 && !w.Occluded(origin, delta, .99999) {
						mask[4*(i+1)+j/32] |= 1 << uint(j%32)
					}
				}
			})
			t.Logf("AREAMASK,%s,%d,%d,%.7f", name, 120*(donors-1), 4*extra, ms(timer.Elapsed()))
		}
		var captures [2][]uint32
		for j := range captures {
			captures[j] = make([]uint32, 3*len(hits))
		}
		var setup float64
		timer.Start()
		err := offscreen.RunMappedSequence(passes, d, func(mapped []uint32, submit func() error) error {
			setup = ms(timer.Elapsed())
			for trial := 1; trial <= 3; trial++ {
				var frames [120]float64
				var total, first float64
				for i := -32; i < 120; i++ {
					timer.Start()
					if err := submit(); err != nil {
						return err
					}
					elapsed := ms(timer.Elapsed())
					if i == -32 {
						first = elapsed
					}
					if i >= 0 {
						total += elapsed
						frames[i] = elapsed
					}
				}
				slices.Sort(frames[:])
				t.Logf("AREAGPURUN,%s,%d,%.7f,%.7f,%.7f,%.7f,%.7f", name, trial, first, total/120, frames[113], frames[118], frames[119])
			}
			for _, data := range captures {
				if err := submit(); err != nil {
					return err
				}
				copy(data, mapped[d[8]:d[9]])
			}
			timer.Start()
			return nil
		})
		teardown := ms(timer.Elapsed())
		if err != nil {
			t.Fatal(err)
		}
		if d[0] != 458 || slices.Equal(captures[0], captures[1]) {
			t.Fatal("incomplete moving sequence", name, d[0])
		}
		t.Logf("AREAGPUSETUP,%s,%d,%d,%d,%d,%d,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f,%d", name, len(hits), n, donors-1, 4*len(d), 4*len(bvh), load, discover, trace, build, pack, setup, teardown, d[0])
		cpu := make([]vec, len(hits))
		for j, frame := range []int{29, 89} {
			_, lamp := moved27(c, l, "relight", frame)
			table.Relight(lamp, cpu)
			var ref, estimate, errSum, mae, peak scalar
			for i, x := range cpu {
				y := splitVec(captures[j], 3*uint32(i))
				for k, v := range y {
					if !(v >= 0 && v < matrix.FloatMax) {
						t.Fatal("bad GPU radiance", name, y)
					}
					peak = max(peak, matrix.Abs(v-x[k]))
				}
				ref += luminance(x)
				estimate += luminance(y)
				errSum += matrix.Abs(luminance(x) - luminance(y))
				mae += difference(x, y)
			}
			if !(ref > 0 && estimate > 0) {
				t.Fatal("black comparison", name, frame)
			}
			t.Logf("AREAGPUPARITY,%s,%d,%.9g,%.9g,%.9g,%.9g,%.9g", name, frame, ref, estimate, errSum, mae/scalar(len(hits)), peak)
		}
	}
}
