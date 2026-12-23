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

	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/offscreen"
)

const regPixels = splitWidth * splitHeight

// Directly address 64 records per page. Page zero in the directory means
// unavailable. Missing pages emit black. Offscreen setup deliberately uses
// a single coherent allocation. Include transfer and fence in live results.
type regUpload struct {
	data          []uint32
	file          *os.File
	slots, offset int
}

func (u regUpload) load(id, slot int) error {
	dest := u.offset + 1024*slot
	b := unsafe.Slice((*byte)(unsafe.Pointer(&u.data[dest])), 4096)
	if _, err := u.file.ReadAt(b, int64(id*4096)); err != nil {
		return err
	}
	u.data[32+id] = uint32(dest)
	return nil
}

// Keep the most requested visible pages and evict all other pages.
// Classification and demand generation are separate from replacement.
func (u regUpload) replace(pages []int, counts []int) (int, int, error) {
	order := pages[:min(len(pages), u.slots)]
	used := make([]bool, u.slots)
	for _, p := range order {
		if a := u.data[32+p]; a != 0 {
			used[(int(a)-u.offset)/1024] = true
		}
	}
	evict, read := 0, 0
	for i := range counts {
		if a := u.data[32+i]; a != 0 && !used[(int(a)-u.offset)/1024] {
			u.data[32+i] = 0
			evict++
		}
	}
	slot := 0
	for _, p := range order {
		if u.data[32+p] != 0 {
			continue
		}
		for used[slot] {
			slot++
		}
		if err := u.load(p, slot); err != nil {
			return 0, 0, err
		}
		slot++
		read++
	}
	return read, evict, nil
}

func (r *regional) light(d []uint32, l Light) {
	uv, ok := r.coord(l)
	st := r.stencil(uv)
	d[3] = 0
	if ok && r.clear(l, st) {
		d[3] = 1
	}
	for k, v := range l.Power {
		d[4+k] = splitFloat(v)
	}
	for k, i := range st.id {
		d[16+k] = uint32(i)
		d[24+k] = splitFloat(st.weight[k])
	}
}

func regHalf(t *testing.T, x uint32) scalar {
	x &= 65535
	if x >= 31744 {
		t.Fatal("invalid half", x)
	}
	if x < 1024 {
		return scalar(math.Ldexp(float64(x), -24))
	}
	return scalar(math.Ldexp(1+float64(x&1023)/1024, int(x>>10)-15))
}

// Validate every shaded pixel against the compiled CPU source, independently
// of the mapping now in the GPU page table. Measure missed resident energy.
func regParity(t *testing.T, r *regional, d, img, atlas []uint32, l Light) (int, float64, float64, float64) {
	uv, _ := r.coord(l)
	var energy, lit, parity, all float64
	missing := 0
	for j := range regPixels {
		addr := int(img[j*2]) - 1
		k := int(d[13]) + 2*j
		v := vec{regHalf(t, d[k]), regHalf(t, d[k]>>16), regHalf(t, d[k+1])}
		var cpu vec
		if addr >= 0 && d[3] != 0 {
			x := regionalContinuousAt(atlas[16*addr:16*addr+16], r.dims, uv).Multiply(l.Power).Multiply(sharedUnpack(img[2*j+1]))
			all += float64(luminance(x))
			if d[32+addr/64] != 0 {
				cpu = x
			} else {
				missing++
			}
		}
		if cpu == (vec{}) && v != (vec{}) {
			t.Fatal("stale pixel", j)
		}
		lit += float64(luminance(cpu))
		energy += float64(luminance(v))
		parity += float64(difference(cpu, v))
	}
	if !(lit > 0 && parity/lit < .002) {
		t.Fatal("GPU parity failure", lit, energy, parity)
	}
	return missing, energy, lit / all, parity / lit
}

func TestRegionalGPU(t *testing.T) {
	dir := os.Getenv("KAIJU_GI_GPU")
	if dir == "" {
		t.Skip("set KAIJU_GI_GPU")
	}
	start := time.Now()
	names, w, c, l, _ := experiment27(t)
	load := ms(time.Since(start))
	spv, err := os.ReadFile(filepath.Join(dir, "regional.spv"))
	if err != nil {
		t.Fatal(err)
	}
	pixel := []offscreen.Pass{{SPIRV: spv, GroupsX: splitWidth / 8, GroupsY: splitHeight / 8}}
	// Create an optional import file from nothing. Use the same page bytes
	// on every camera cut, with no knowledge of the views used below.
	start = time.Now()
	r := newRegional(w, Screen{}, 4, 16)
	np := (r.count() + 63) / 64
	atlas := make([]uint32, np*1024)
	calls := make([]int, r.count())
	parallel(r.count(), func(i int) {
		v, n := r.train(r.site(i), r.sources)
		calls[i] = n
		copy(atlas[16*i:], regionalContinuous(v, r.dims, 16))
	})
	build := ms(time.Since(start))
	total := 0
	for _, q := range calls {
		total += q
	}
	start = time.Now()
	f, err := os.CreateTemp(dir, "region-*.bin")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err = f.Write(unsafe.Slice((*byte)(unsafe.Pointer(&atlas[0])), 4*len(atlas))); err != nil {
		t.Fatal(err)
	}
	if err = f.Sync(); err != nil {
		t.Fatal(err)
	}
	t.Logf("RBUILD,%d,%d,%d,%d,%d,%d,%.6f,%.6f,%.6f", r.count(), np, r.count()*16, total, r.bytes(16), 4*len(atlas), load, build, ms(time.Since(start)))

	s := Solver{scene: w, cfg: Config{Width: splitWidth, Height: splitHeight}, view: make([]Hit, regPixels)}
	image := make([]uint32, 2*regPixels)
	for _, mode := range names {
		passes := pixel
		staged := mode == "staged"
		slots := np
		scratch := 0
		if staged {
			scratch = r.count() * 4
			passes = make([]offscreen.Pass, 2)
			for i := range passes {
				code, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("regional%d.spv", i+1)))
				if err != nil {
					t.Fatal(err)
				}
				passes[i] = pixel[0]
				passes[i].SPIRV = code
			}
			passes[0].GroupsX = uint32(np)
			passes[0].GroupsY = 1
		}
		if mode == "stream" {
			slots = 256
		} else if mode != "full" && !staged {
			t.Fatal(mode)
		}
		offset := 32 + np
		words := make([]uint32, offset+1024*slots+regPixels*4+scratch)
		if staged {
			words[8] = uint32(len(words) - scratch)
			words[9] = words[8] + uint32(r.count())
		}
		words[1] = uint32(offset + 1024*slots)
		words[13] = words[1] + regPixels*2
		start = time.Now()
		err = offscreen.RunMappedSequence(passes, words, func(d []uint32, submit func() error) error {
			init := ms(time.Since(start))
			cache := regUpload{d, f, slots, offset}
			t.Logf("RSETUP,%s,%d,%d,%d,%d,%d,%.6f", mode, slots, 4*len(d), 8*regPixels, size(s.view), 4*(offset+1024*slots), init)
			var initial float64
			for frame, step := range []int{-1, 0, 29, 59, -1} {
				cam := c
				lamp := l
				if step >= 0 {
					cam, _ = moved27(c, l, "orbit", step)
					_, lamp = moved27(c, l, "relight", step)
				}
				start = time.Now()
				s.discover(cam)
				discover := ms(time.Since(start))
				ids := make([]int, r.count())
				counts := make([]int, np)
				parallel(regPixels, func(i int) {
					h := s.view[i]
					image[2*i] = 0
					image[2*i+1] = 0
					if h.Instance < 0 {
						return
					}
					id, b := r.p.address(h)
					if !r.p.connected(h, b) {
						return
					}
					image[2*i] = uint32(id + 1)
					image[2*i+1] = sharedPack(h.Albedo)
				})
				unique, valid := 0, 0
				for i := range regPixels {
					if id := int(image[2*i]) - 1; id >= 0 {
						valid++
						if ids[id] == 0 {
							unique++
						}
						ids[id]++
						counts[id/64]++
					}
				}
				var pages []int
				for i, n := range counts {
					if n != 0 {
						pages = append(pages, i)
					}
				}
				slices.SortFunc(pages, func(a, b int) int {
					if counts[b] == counts[a] {
						return a - b
					}
					return counts[b] - counts[a]
				})
				classify := ms(time.Since(start)) - discover
				start = time.Now()
				reads, evictions := 0, 0
				if mode == "full" || staged {
					if frame == 0 {
						for i := range np {
							if err := cache.load(i, i); err != nil {
								return err
							}
						}
						reads = np
					}
				} else {
					var e error
					reads, evictions, e = cache.replace(pages, counts)
					if e != nil {
						return e
					}
				}
				ioMS := ms(time.Since(start))
				if staged {
					d[7] = uint32(unique)
					j := int(d[8])
					for i, n := range ids {
						if n != 0 {
							d[j] = uint32(i)
							j++
						}
					}
				}
				copy(d[d[1]:], image)
				transfer := ms(time.Since(start)) - ioMS
				r.light(d, lamp)
				if err := submit(); err != nil {
					return err
				}
				resolve := ms(time.Since(start)) - transfer - ioMS
				missing, energy, retained, parity := regParity(t, r, slices.Clone(d), image, atlas, lamp)
				if frame == 0 {
					initial = energy
				}
				if frame == 4 && initial != energy {
					t.Fatal("return drift")
				}
				t.Logf("RCUT,%s,%d,%d,%d,%d,%d,%d,%d,%.6f,%.6f,%.6f,%.6f,%.6f,%.9g,%.9g,%.9g", mode, frame, valid, unique, len(pages), reads, evictions, missing, discover, classify, ioMS, transfer, resolve, energy, retained, parity)
				if frame == 0 || frame == 3 {
					splitImage(t, filepath.Join(dir, fmt.Sprintf("regional-%s-%d.png", mode, frame)), slices.Clone(d))
				}
			}
			var timer chrono.HighResolutionTimer
			for run := 1; run <= 3; run++ {
				phases := []string{"still", "move"}
				if run == 2 {
					slices.Reverse(phases)
				}
				for _, phase := range phases {
					var frames [120]float64
					var first, sum, cpu float64
					var before, after runtime.MemStats
					for i := -32; i < 120; i++ {
						if i == 0 {
							runtime.ReadMemStats(&before)
						}
						timer.Start()
						if phase == "move" {
							_, lamp := moved27(c, l, "relight", i)
							r.light(d, lamp)
						} else if i == -32 {
							r.light(d, l)
						}
						elapsed := ms(timer.Elapsed())
						if err := submit(); err != nil {
							return err
						}
						cost := ms(timer.Elapsed())
						if i == -32 {
							first = cost
						}
						if i >= 0 {
							cpu += elapsed
							sum += cost
							frames[i] = cost
						}
					}
					runtime.ReadMemStats(&after)
					slices.Sort(frames[:])
					t.Logf("RGPU,%s,%s,%d,%.7f,%.7f,%.7f,%.7f,%.7f,%.7f,%d", mode, phase, run, first, cpu/120, sum/120, frames[113], frames[118], frames[119], after.TotalAlloc-before.TotalAlloc)
				}
			}
			if d[0] != 5+6*152 {
				t.Fatal("stale dispatches", d[0])
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
