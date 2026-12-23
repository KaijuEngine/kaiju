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

// Diagnostic only. Use one address per vertex and side. Interpolation
// cannot reconstruct shadow boundaries inside large triangles.
func rasterMesh(g *connected) []float32 {
	out := make([]float32, 0, g.w.Triangles*3*11)
	for i, inst := range g.w.Instances {
		m := inst.Mesh
		for j := range g.start[i+1] - g.start[i] {
			a, b, c := g.w.Triangle(i, j)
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
				for _, s := range []int{1, -1} {
					id := g.locate(Hit{Instance: i, Triangle: j, Side: s, Position: p, Normal: n.Scale(scalar(s))})
					if id > 0 {
						id = uint16(1 + (int(id)-1)/g.samples)
					}
					out = append(out, float32(id))
				}
			}
		}
	}
	return out
}

func TestResponseRaster(t *testing.T) {
	if os.Getenv("KAIJU_GI_RASTER") != "1" {
		t.Skip("foreground activity only")
	}
	start := time.Now()
	names, w, c, l, cfg := experiment27(t)
	load := ms(time.Since(start))
	f, ok := NewOperator27(names[0], w, cfg).(*factored)
	if !ok {
		t.Fatal("need factored raster source")
	}
	start = time.Now()
	st := f.Update(c, l, Screen{})
	cold := ms(time.Since(start))
	start = time.Now()
	g := &f.fine
	mesh := rasterMesh(g)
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
	rows := (len(g.total) + 256) / 256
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
		_, lamp := moved27(c, l, "relight", int(command[0]))
		tick := time.Now()
		f.Update(c, lamp, Screen{})
		for i, v := range g.total {
			for k, x := range v.Multiply(lamp.Power) {
				binary.LittleEndian.PutUint32(buf[16*(i+1)+4*k:], splitFloat(x))
			}
		}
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
			q, ok := g.Lookup(h)
			native.add(luminance(q), luminance(r.value), 0, !ok)
			a, b, d := w.Triangle(h.Instance, h.Triangle)
			var blend vec
			for k, p := range []vec{a, b, d} {
				h.Position = p
				sample, _ := g.Lookup(h)
				blend.AddAssign(sample.Scale([]scalar{1 - h.U - h.V, h.U, h.V}[k]))
			}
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
