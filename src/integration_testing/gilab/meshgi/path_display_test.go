//go:build gisplit

package meshgi

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"testing"
	"time"
)

// Same triangle stream as the response control with a flat instance ID.
func pathMesh(w *Scene) []float32 {
	out := make([]float32, 0, w.Triangles*3*11)
	for i, inst := range w.Instances {
		m := inst.Mesh
		count := len(m.Indices)
		if count == 0 {
			count = len(m.Positions)
		}
		for j := range count / 3 {
			a, b, c := w.Triangle(i, j)
			n := b.Subtract(a).Cross(c.Subtract(a))
			if n.LengthSquared() == 0 {
				continue
			}
			n = n.Normal()
			x, y, z := m.vertices(j)
			for k, p := range []vec{a, b, c} {
				rho := m.Albedo
				if len(m.Colors) > 0 {
					rho = m.Colors[[]int{x, y, z}[k]]
				}
				for _, v := range []vec{p, n, rho} {
					for _, q := range v {
						out = append(out, float32(q))
					}
				}
				out = append(out, float32(i+1), 0)
			}
		}
	}
	return out
}

func TestPathDisplay(t *testing.T) {
	if os.Getenv("KAIJU_GI_RASTER") != "1" {
		t.Skip("foreground activity only")
	}
	start := time.Now()
	names, w, c, l, cfg := experiment27(t)
	load := ms(time.Since(start))
	f, ok := NewOperator27(names[0], w, cfg).(*pathSolver)
	if !ok {
		t.Fatal("need path raster source")
	}
	start = time.Now()
	st := f.Update(c, l, Screen{})
	cold := ms(time.Since(start))
	start = time.Now()
	mesh := pathMesh(w)
	build := ms(time.Since(start))
	if err := func() error {
		file, e := os.Create("scene.bin")
		if e != nil {
			return e
		}
		defer file.Close()
		return binary.Write(file, binary.LittleEndian, mesh)
	}(); err != nil {
		t.Fatal(err)
	}
	rows := (3*len(f.slots) + 256) / 256
	buf := make([]byte, 256*rows*16)
	t.Logf("RASTERBUILD,%s,%.6f,%.6f,%.6f,%d,%d,%d", names[0], load, cold, build, st.Bytes, len(mesh)*4, len(buf))
	fmt.Println("READY", rows)
	var command [1]byte
	for {
		if _, err := io.ReadFull(os.Stdin, command[:]); err != nil {
			t.Fatal(err)
		}
		if command[0] == 255 {
			break
		}
		i := int(command[0])
		eye, lamp := moved27(c, l, "relight", i)
		if i >= 120 {
			eye, _ = moved27(c, l, "orbit", i-120)
			_, lamp = moved27(c, l, "relight", 29)
		}
		tick := time.Now()
		f.Update(eye, lamp, Screen{})
		packSlots(f, buf)
		// Slot zero is never lit. Use its unused alpha as a timing side channel
		// without another IPC transfer or a per-frame log in the measured loop.
		binary.LittleEndian.PutUint32(buf[12:], uint32(time.Since(tick).Nanoseconds()))
		if _, err := os.Stdout.Write(buf); err != nil {
			t.Fatal(err)
		}
	}
	// Read actual indirect-only output. The shader writes sqrt(linear)
	// in RGBA8. Probe centers are shifted by half a pixel in projection.
	for _, i := range []int{29, 89, 59} {
		_, lamp := moved27(c, l, "relight", i)
		eye := c
		if i == 59 {
			eye, _ = moved27(c, l, "orbit", 59)
			_, lamp = moved27(c, l, "relight", 29)
		}
		ref := referenceGrid27(w, eye, lamp, 1024)
		data, err := os.ReadFile(fmt.Sprintf("pixels%d.bin", i))
		if err != nil || len(data) != 1280*720*4 {
			t.Fatal(err, len(data))
		}
		f.Update(eye, lamp, Screen{})
		var metric, native, interpolated, parity heldMetric
		var n, saturated int
		for j, r := range ref {
			if r.hit.Instance < 0 {
				continue
			}
			index := 4 * ((719-(40*(j/32)+20))*1280 + 40*(j%32) + 20)
			var v vec
			for k := range 3 {
				x := scalar(data[index+k]) / 255
				v[k] = x * x
				if x == 1 {
					saturated++
				}
			}
			h := r.hit
			q, ok := f.Lookup(h)
			native.add(luminance(q), luminance(r.value), 0, !ok)
			blend := screenBlend(f, h, j)
			interpolated.add(luminance(blend), luminance(r.value), 0, false)
			parity.add(luminance(v), luminance(blend), 0, false)
			metric.add(luminance(v), luminance(r.value), 0, false)
			n++
		}
		if !(metric.estimate > 0) {
			t.Fatal("black output")
		}
		t.Logf("RASTERPARITY,%s,%d,%d,%.8f,%.8f,%.8f", names[0], i, saturated, native.err/native.ref, interpolated.err/interpolated.ref, parity.err/parity.ref)
		t.Logf("RASTERQUALITY,%s,%d,%d,%.8f,%.8f", names[0], i, n, metric.estimate/metric.ref, metric.err/metric.ref)
	}
}

func packSlots(f *pathSolver, buf []byte) {
	clear(buf)
	for i, id := range f.slots {
		if id < 0 {
			continue
		}
		h := &f.hits[id]
		v := &f.values[id]
		start := 16 + 48*i
		for j, p := range [3]vec{h.Position, h.Normal, v.first.Add(v.tail)} {
			for k, x := range p {
				binary.LittleEndian.PutUint32(buf[start+16*j+4*k:], splitFloat(x))
			}
		}
		binary.LittleEndian.PutUint32(buf[start+12:], splitFloat(scalar(h.Instance+1)))
	}
}
