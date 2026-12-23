//go:build gisplit

package meshgi

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A deliberately optimistic raster path. Each microtriangle carries the
// addresses of both oriented records. It does not test the segment from
// each fragment to the chart site. Measure this approximation explicitly.
func regTriangles(r *regional) []float32 {
	mesh := make([]float32, 0, r.count()/2*33)
	for face, n := range r.p.cuts {
		base := r.p.base[face]
		for j := range n {
			for i := range n - j {
				for side := range 2 {
					if side == 1 && i+j+1 == n {
						continue
					}
					id := base + j*(2*n-j) + 2*i + side
					for _, a := range [3][2]int{{0, 0}, {1, 0}, {0, 1}} {
						u, v := a[0], a[1]
						if side != 0 {
							u, v = 1-u, 1-v
						}
						h := r.p.field.Hit(face, scalar(i+u)/scalar(n), scalar(j+v)/scalar(n))
						for _, x := range []vec{h.Position, h.Normal, h.Albedo} {
							for _, w := range x {
								mesh = append(mesh, float32(w))
							}
						}
						mesh = append(mesh, float32(id), float32(id+n*n))
					}
				}
			}
		}
	}
	return mesh
}

func TestRegionalImport(t *testing.T) {
	_, w, _, _, _ := experiment27(t)
	dir := os.Getenv("KAIJU_GI_GPU")
	if dir == "" {
		t.Skip("set KAIJU_GI_GPU")
	}
	start := time.Now()
	r := newRegional(w, Screen{}, 4, 16)
	atlas := make([]uint32, 1024*((r.count()+63)/64))
	parallel(r.count(), func(i int) {
		data, _ := r.train(r.site(i), r.sources)
		copy(atlas[i*16:], regionalContinuous(data, r.dims, 16))
	})
	build := ms(time.Since(start))
	f, err := os.Create(filepath.Join(dir, "regional.bin"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = binary.Write(f, binary.LittleEndian, atlas); err != nil {
		t.Fatal(err)
	}
	t.Logf("RIMPORT,%d,%.6f,%.6f", len(atlas)*4, build, ms(time.Since(start))-build)
}

func TestRegionalDisplay(t *testing.T) {
	if os.Getenv("KAIJU_GI_RASTER") != "1" {
		t.Skip("foreground only")
	}
	_, w, c, l, _ := experiment27(t)
	start := time.Now()
	r := newRegional(w, Screen{}, 4, 16)
	mesh := regTriangles(r)
	if os.Getenv("KAIJU_GI_PAIRS") == "1" {
		src := pathMesh(w)
		original, e := os.Create("original.bin")
		if e != nil {
			t.Fatal(e)
		}
		if e = binary.Write(original, binary.LittleEndian, src); e != nil {
			t.Fatal(e)
		}
		if e = original.Close(); e != nil {
			t.Fatal(e)
		}
		t.Logf("RORIGINAL,%d,%d", len(src)/33, len(src)*4)
	}
	f, err := os.Create("scene.bin")
	if err != nil {
		t.Fatal(err)
	}
	if err = binary.Write(f, binary.LittleEndian, mesh); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat("regional.bin")
	rows := (r.count() + 63) / 64
	if err != nil || info.Size() != int64(rows*4096) {
		t.Fatal("atlas size", err)
	}
	t.Logf("RMESH,%d,%d,%d,%.6f", w.Triangles, len(mesh)/33, len(mesh)*4, ms(time.Since(start)))
	fmt.Println("READY", rows)
	var done [1]byte
	if _, err := io.ReadFull(os.Stdin, done[:]); err != nil || done[0] != 255 {
		t.Fatal(err, done)
	}
	data, err := os.ReadFile("regional.bin")
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []int{29, 89, 59} {
		_, lamp := moved27(c, l, "relight", step)
		eye := c
		if step == 59 {
			eye, _ = moved27(c, l, "orbit", 59)
			_, lamp = moved27(c, l, "relight", 29)
		}
		uv, _ := r.coord(lamp)
		pixels, err := os.ReadFile(fmt.Sprintf("pixels%d.bin", step))
		if err != nil || len(pixels) != 1280*720*4 {
			t.Fatal(err, len(pixels))
		}
		hits := areaReceivers(w, eye, false)
		var visible []Hit
		var actual, cpu []vec
		var errSum, signal scalar
		sat := 0
		for i, h := range hits {
			if h.Instance < 0 {
				continue
			}
			idx := 4 * ((719-(40*(i/32)+20))*1280 + 40*(i%32) + 20)
			var v vec
			for k := range 3 {
				x := scalar(pixels[idx+k]) / 255
				v[k] = x * x
				if x == 1 {
					sat++
				}
			}
			id, _ := r.p.address(h)
			var code [16]uint32
			for j := range code {
				code[j] = binary.LittleEndian.Uint32(data[64*id+4*j:])
			}
			est := regionalContinuousAt(code[:], r.dims, uv).Multiply(h.Albedo.Multiply(lamp.Power))
			signal += luminance(est)
			errSum += difference(est, v)
			visible = append(visible, h)
			actual = append(actual, v)
			cpu = append(cpu, est)
		}
		if signal <= 0 {
			t.Fatal("no raster signal")
		}
		ref := areaReference(newAreaField(w, Screen{}, lamp), visible, 4096, 0x728a53, nil)
		sharedScore(t, "raster", "gallery", fmt.Sprint(step), 4096, ref, actual)
		sharedScore(t, "cpu", "gallery", fmt.Sprint(step), 4096, ref, cpu)
		t.Logf("RPIXELS,%d,%d,%d,%.9g", step, len(cpu), sat, errSum/signal)
	}
}

func TestRegionalTriangles(t *testing.T) {
	w, _ := closure27(t)
	r := newRegional(w, Screen{}, 2, 16)
	mesh := regTriangles(r)
	if os.Getenv("KAIJU_GI_PAIRS") == "1" {
		src := pathMesh(w)
		original, e := os.Create("original.bin")
		if e != nil {
			t.Fatal(e)
		}
		if e = binary.Write(original, binary.LittleEndian, src); e != nil {
			t.Fatal(e)
		}
		if e = original.Close(); e != nil {
			t.Fatal(e)
		}
		t.Logf("RORIGINAL,%d,%d", len(src)/33, len(src)*4)
	}
	if len(mesh) != r.count()/2*33 {
		t.Fatal("incomplete chart")
	}
	for i := 0; i < len(mesh); i += 33 {
		var p vec
		for j := range 3 {
			for k := range 3 {
				p[k] += scalar(mesh[i+11*j+k]) / 3
			}
		}
		for j := range 2 {
			h := r.site(int(mesh[i+9+j]))
			if p.Subtract(h.Position).Length() > .0001 || h.Side != 1-2*j {
				t.Fatal("cell mismatch", i, j)
			}
		}
	}
}
