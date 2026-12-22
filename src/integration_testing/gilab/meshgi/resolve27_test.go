package meshgi

import (
	"os"
	"testing"
	"time"

	"kaijuengine.com/matrix"
)

// Diagnostic only. Keep the same four later bounces and directions for
// both estimates. Charge all work for the receiver gather, including misses.
func TestResolve27(t *testing.T) { resolve27(t, 1024, 42) }

func TestSensitivity27(t *testing.T) {
	if os.Getenv("KAIJU_GI_27_DEEP") != "1" {
		t.Skip("opt-in independent stream")
	}
	resolve27(t, 8192, 0xba52ac)
}

func resolve27(t *testing.T, walks int, seed uint64) {
	_, w, c, l, cfg := experiment27(t)
	views := append(views27(c, l), view27{"orbit", vec{0, c.Eye[1], -4.9}, c.Target, l.Position})
	for _, v := range views {
		camera, lamp := c, l
		camera.Eye, camera.Target, lamp.Position = v.eye, v.target, v.light
		g := NewOperator27("fine", w, cfg).(*hybrid27)
		if v.name == "orbit" {
			g.Update(c, l, Screen{})
		} else {
			g.Update(camera, lamp, Screen{})
		}
		ref := referenceStream27(w, camera, lamp, walks, seed)
		measureGrid27(t, "fine", v.name, 64, g, ref)
		s := Solver{scene: w}
		for _, samples := range []int{16, 128, 1024} {
			if walks > 1024 && samples != 1024 {
				continue
			}
			out := make([][2]vec, len(ref))
			start := time.Now()
			parallel(len(ref), func(i int) {
				h := ref[i].hit
				if h.Instance < 0 {
					return
				}
				origin := h.Position.Add(h.Normal.Scale(offset))
				var snapped, exact vec
				for k := range samples {
					d := direction(h.Normal, hash(uint32(i)+0x378195), uint32(k))
					q, ok := w.Trace(origin, d, matrix.FloatMax)
					if !ok {
						continue
					}
					id, _ := g.find(q, false)
					// bounce contains direct plus four reflected terms in unit power.
					snapped.AddAssign(g.bounce[id].Multiply(lamp.Power))
					tail := g.bounce[id].Subtract(g.direct[id]).Multiply(lamp.Power)
					exact.AddAssign(tail.Add(s.Direct(q, lamp)))
				}
				weight := h.Albedo.Scale(1 / scalar(samples))
				out[i] = [2]vec{snapped.Multiply(weight), exact.Multiply(weight)}
			})
			elapsed := ms(time.Since(start))
			var total, a, b, x, y scalar
			n := 0
			for i, p := range ref {
				if p.hit.Instance < 0 {
					continue
				}
				n++
				rho := luminance(p.value)
				u, v := luminance(out[i][0]), luminance(out[i][1])
				total += rho
				a += u
				b += v
				x += matrix.Abs(rho - u)
				y += matrix.Abs(rho - v)
			}
			if total <= 0 || n == 0 {
				t.Fatal("empty reference")
			}
			t.Logf("RESOLVE27,%s,%d,%d,%.7f,%.7f,%.7f,%.7f,%.7f", v.name, samples, n, elapsed, a/total, x/total, b/total, y/total)
		}
	}
}
