//go:build gisplit

package meshgi

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/offscreen"
)

const pathSlotWords = 4 + 12*pathWidth*pathHeight

// Fixed-view diagnostic. Each live submit waits for the previous result,
// uploads the current CPU solution and resolves all 1280x720 pixels.
// Replay repeats the same resolve with resident data. No presentation.
func TestPathGPU(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_GPU")
	if dir == "" {
		t.Skip("set KAIJU_GI_GPU to directory containing path.spv")
	}
	start := time.Now()
	names, w, c, l, _ := experiment27(t)
	load := ms(time.Since(start))
	if len(w.Instances) > 255 || pathWidth != 28 || pathHeight != 16 || splitWidth != 1280 || splitHeight != 720 {
		t.Fatal("unsupported path.comp layout")
	}
	spv, err := os.ReadFile(filepath.Join(dir, "path.spv"))
	if err != nil {
		t.Fatal(err)
	}
	passes := []offscreen.Pass{{SPIRV: spv, GroupsX: splitWidth / 8, GroupsY: splitHeight / 8}}
	start = time.Now()
	g := splitGBuffer(w, c, 40, false, false)
	primary := ms(time.Since(start))
	start = time.Now()
	const pixels = splitWidth * splitHeight
	words := make([]uint32, 32+pathSlotWords+5*pixels)
	words[1], words[2], words[13] = 32, 32+pathSlotWords, 32+pathSlotWords+3*pixels
	copy(words[words[2]:], g.depth)
	forward := c.Target.Subtract(c.Eye).Normal()
	right := forward.Cross(c.Up).Normal()
	up := right.Cross(forward)
	spread := 2 * matrix.Tan(c.FovY*math.Pi/360)
	for i, v := range []vec{c.Eye, forward, right.Scale(spread * c.Aspect), up.Scale(spread)} {
		for j, x := range v {
			words[16+3*i+j] = splitFloat(x)
		}
	}
	pack := ms(time.Since(start))
	// Preallocate validation captures. Read them on two extra submissions
	// outside the timed blocks. Readback is a diagnostic, not display work.
	var frames [2]pathGPUCapture
	for i, idx := range []int{29, 89} {
		_, lamp := moved27(c, l, "relight", idx)
		frames[i] = pathGPUCapture{frame: idx, lamp: lamp, ref: referenceGrid27(w, c, lamp, 1024), data: make([]uint32, 16+2*pixels)}
		frames[i].data[13] = 16
	}
	stage := words[words[1]:words[2]]
	buf := unsafe.Slice((*byte)(unsafe.Pointer(&stage[0])), len(stage)*4)
	for _, name := range names {
		p := newPathSolver(w, name)
		var timer chrono.HighResolutionTimer
		timer.Start()
		st := p.Update(c, l, Screen{})
		cold := ms(timer.Elapsed())
		words[0] = 0
		packSlots(p, buf)
		var initMS float64
		var end time.Time
		start = time.Now()
		err = offscreen.RunMappedSequence(passes, words, func(mapped []uint32, submit func() error) error {
			initMS = ms(time.Since(start))
			upload := func(lamp Light) (solve, packed float64) {
				p.Update(c, lamp, Screen{})
				solve = ms(timer.Elapsed())
				packSlots(p, buf)
				copy(mapped[words[1]:words[2]], stage)
				return solve, ms(timer.Elapsed())
			}
			for trial := 1; trial <= 3; trial++ {
				phases := []string{"live", "replay"}
				if trial == 2 {
					slices.Reverse(phases)
				}
				for _, phase := range phases {
					var durations [120]float64
					var first, total, cpu, transfer float64
					for i := -32; i < 120; i++ {
						_, lamp := moved27(c, l, "relight", i)
						var solved, packed float64
						timer.Start()
						if phase == "live" {
							solved, packed = upload(lamp)
						}
						if err := submit(); err != nil {
							return err
						}
						elapsed := ms(timer.Elapsed())
						if i == -32 {
							first = elapsed
						}
						if i >= 0 {
							durations[i] = elapsed
							total += elapsed
							cpu += solved
							transfer += packed - solved
						}
					}
					slices.Sort(durations[:])
					t.Logf("PATHGPURUN,%s,%s,%d,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f", name, phase, trial, total/120, durations[113], durations[118], durations[119], cpu/120, transfer/120, (total-cpu-transfer)/120, first)
				}
			}
			for i := range frames {
				f := &frames[i]
				timer.Start()
				upload(f.lamp)
				if err := submit(); err != nil {
					return err
				}
				timer.Start()
				copy(f.data[16:], mapped[words[13]:])
				f.readMS = ms(timer.Elapsed())
				for j, r := range f.ref {
					if r.hit.Instance >= 0 {
						f.cpu[j] = screenBlend(p, r.hit, j)
					}
				}
			}
			end = time.Now()
			return nil
		})
		teardown := ms(time.Since(end))
		if err != nil {
			t.Fatal(err)
		}
		if words[0] != 3*2*(32+120)+2 {
			t.Fatalf("incomplete path GPU run: %d", words[0])
		}
		t.Logf("PATHGPUSETUP,%s,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%d,%d,%d,%d", name, load, primary, pack, cold, initMS, teardown, st.Bytes, len(words)*4, len(buf), words[0])
		if slices.Equal(frames[0].data, frames[1].data) {
			t.Fatal("identical moving-light frames", name)
		}
		for i := range frames {
			frames[i].check(t, name)
			if runtime.GOOS != "android" {
				splitImage(t, filepath.Join(dir, fmt.Sprintf("path-%s-%d.png", name, frames[i].frame)), frames[i].data)
			}
		}
	}
}

type pathGPUCapture struct {
	frame  int
	lamp   Light
	ref    []reference27
	cpu    [32 * 18]vec
	data   []uint32
	readMS float64
}

func (f *pathGPUCapture) check(t *testing.T, name string) {
	// Read the same nonnegative linear binary16 pixels as splitImage.
	decode := func(word uint32) scalar {
		q := word & 65535
		if q >= 31744 {
			t.Fatalf("invalid half %x", q)
		}
		if q < 1024 {
			return scalar(math.Ldexp(float64(q), -24))
		}
		return scalar(math.Ldexp(1+float64(q&1023)/1024, int(q>>10)-15))
	}
	var gpu, cpu, parity heldMetric
	var rgb scalar
	n := 0
	for i, r := range f.ref {
		if r.hit.Instance < 0 {
			continue
		}
		idx := 16 + 2*((40*(i/32)+20)*splitWidth+40*(i%32)+20)
		a, b := f.data[idx], f.data[idx+1]
		result := vec{decode(a), decode(a >> 16), decode(b)}
		missing := b>>16 == 0
		if missing && result != (vec{}) {
			t.Fatal("uncovered pixel with radiance")
		}
		rgb += difference(result, r.value)
		gpu.add(luminance(result), luminance(r.value), r.noise, missing)
		cpu.add(luminance(f.cpu[i]), luminance(r.value), 0, false)
		parity.add(luminance(result), luminance(f.cpu[i]), 0, false)
		n++
	}
	if !(gpu.ref > 0 && gpu.estimate > 0 && parity.ref > 0) {
		t.Fatal("empty image", name, f.frame)
	}
	// Noise is absolute RGB reference split MAE. Parity is the normalized
	// luminance disagreement between actual GPU output and CPU screenBlend.
	t.Logf("PATHGPUQUALITY,%s,%d,%d,%d,%.8g,%.8g,%.8g,%.8g,%.8g,%.8g,%.8g,%.7f", name, f.frame, n, gpu.misses, gpu.estimate/gpu.ref, gpu.err/gpu.ref, gpu.noise/scalar(n), gpu.missing/gpu.ref, cpu.err/cpu.ref, parity.err/parity.ref, rgb/scalar(n), f.readMS)
}
