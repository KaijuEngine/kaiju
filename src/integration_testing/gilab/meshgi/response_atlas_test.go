package meshgi

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"testing"
	"time"
	"unsafe"
)

// One resident cell, implicit corner positions. The whole table is
// disposable when geometry changes or a lamp exits the cell. Compare
// isolated warm interpolation with the full cost of building a new cell.
type responseAtlas struct {
	*connected
	cell  sourceCell
	table [][8][3]vec
}

func newResponseAtlas(w *Scene, c Camera, l Light, cfg Config) (*responseAtlas, Stats) {
	g := newStratified(w, cfg)
	g.revision = w.revision
	g.lamp = l
	var st Stats
	g.strata(c, &st)
	n := len(g.points) / g.samples
	a := &responseAtlas{connected: g.connected, table: make([][8][3]vec, n)}
	a.first, a.four, a.total = make([]vec, n), make([]vec, n), make([]vec, n)
	st.Bytes = int(unsafe.Sizeof(*a)+unsafe.Sizeof(*g.connected)) + size(a.table) + size(g.points) + size(g.tree) + size(g.start) + size(g.roots) + size(g.total)*3
	return a, st
}

func (a *responseAtlas) bake(cell sourceCell, walks int) (int, int) {
	a.cell = cell
	s := Solver{scene: a.w}
	clear(a.table)
	counts := make([][2]int, len(a.table))
	parallel(len(a.table), func(i int) {
		for j := range walks {
			h := a.points[i*a.samples+j%a.samples]
			weight := vec{1, 1, 1}.Scale(1 / scalar(walks))
			for order := range depth {
				seed := hash(uint32(i*a.samples+j%a.samples) ^ 0x35e1)
				if order > 0 {
					seed = hash(seed + uint32(j*depth+order))
				}
				d := direction(h.Normal, seed, uint32(j/a.samples))
				next, ok := a.w.Trace(h.Position.Add(h.Normal.Scale(offset)), d, matrix.FloatMax)
				counts[i][0]++
				if !ok {
					break
				}
				term := 1
				if order == 0 {
					term = 0
				} else if order == depth-1 {
					term = 2
				}
				for k, l := range cell.lights {
					l.Power = vec{1, 1, 1}
					a.table[i][k][term].AddAssign(weight.Multiply(s.Direct(next, l)))
				}
				counts[i][1] += 8
				h = next
				weight.MultiplyAssign(h.Albedo)
			}
		}
	})
	var traces, checks int
	for _, n := range counts {
		traces += n[0]
		checks += n[1]
	}
	return traces, checks
}

func (a *responseAtlas) blend(l Light, mask bool) scalar {
	cell := responseCell(l, a.cell.pitch, a.cell.shift)
	var lost scalar
	for k, q := range cell.lights {
		if q.Position != a.cell.lights[k].Position || a.w.revision != a.revision {
			panic("response cell invalid")
		}
		if mask && a.w.Occluded(l.Position, q.Position.Subtract(l.Position), .99999) {
			lost += cell.weight[k]
			cell.weight[k] = 0
		}
	}
	a.lamp = l
	parallel(len(a.table), func(i int) {
		var sum [3]vec
		for k, b := range cell.weight {
			for j := range sum {
				sum[j].AddAssign(a.table[i][k][j].Scale(b))
			}
		}
		a.first[i] = sum[0]
		a.four[i] = sum[0].Add(sum[1])
		a.total[i] = a.four[i].Add(sum[2])
	})
	return lost
}

func TestResponseDivider(t *testing.T) {
	w, _ := closure27(t)
	if err := w.SetTransform(1, matrix.Mat4Identity()); err != nil {
		t.Fatal(err)
	}
	c, l := pose(0)
	l.Position = vec{.23, 1.41, .03}
	a, _ := newResponseAtlas(w, c, l, Config{Pages: 8})
	a.bake(responseCell(l, .5, .37), 64)
	for _, test := range []struct {
		z    scalar
		mask bool
	}{{.03, false}, {.03, true}, {-.03, true}} {
		mask := test.mask
		l.Position[2] = test.z
		lost := a.blend(l, mask)
		var sum scalar
		n := 0
		for _, h := range wallProbes27(t, w) {
			if v, ok := a.Lookup(h); ok {
				n++
				sum += luminance(v)
			}
		}
		if n != deltaProbeCount || ((test.z < 0 || !mask) && sum <= 0) || (test.z > 0 && mask && sum != 0) {
			t.Fatalf("mask=%t energy=%g n=%d", mask, sum, n)
		}
		t.Logf("DIVIDER,%.2f,%t,%d,%.9g,%.9g", test.z, mask, n, lost, sum/scalar(n))
	}
}

func TestResponseAtlas(t *testing.T) { testResponseAtlas(t, 256) }
func TestResponseDense(t *testing.T) { testResponseAtlas(t, 2048) }
func testResponseAtlas(t *testing.T, walks int) {
	_, g, c, l, cfg := experiment27(t)
	w, base, views := pleatedScene(t)
	run := func(w *Scene, seed heldView, views []heldView) {
		start := time.Now()
		a, st := newResponseAtlas(w, seed.c, seed.l, cfg)
		t.Logf("ATLASLAYOUT,%s,%d,%d,%d,%d,%.6f", views[0].name, len(a.table), st.Bytes, st.Fresh, st.Discovery+st.LightDiscovery, ms(time.Since(start)))
		for _, v := range views {
			cell := responseCell(v.l, .5, 0)
			if cell.lights[0].Position != a.cell.lights[0].Position || a.cell.pitch == 0 {
				start = time.Now()
				paths, direct := a.bake(cell, walks)
				t.Logf("ATLASBAKE,%s,%d,%d,%.6f", v.name, paths, direct, ms(time.Since(start)))
				for j := range 3 {
					var sum float64
					for frame := -32; frame < 120; frame++ {
						lamp := v.l
						lamp.Position[0] = cell.lights[0].Position[0] + .5*(scalar(frame+32)+.5)/152
						var clock chrono.HighResolutionTimer
						clock.Start()
						a.blend(lamp, true)
						if frame >= 0 {
							sum += float64(ms(clock.Elapsed()))
						}
					}
					t.Logf("ATLASWARM,%s,%d,%.8f", v.name, j, sum/120)
				}
			}
			ref := responseReference(w, v, 4096)
			for _, mask := range []bool{false, true} {
				lost := a.blend(v.l, mask)
				mode := "cell"
				if mask {
					mode = "masked"
				}
				t.Logf("ATLASMASK,%s,%s,%.8f", mode, v.name, lost)
				scoreResponse(t, a, mode, v.name, 64, ref)
			}
		}
	}
	if walks == 256 {
		run(w, base, views)
	}
	run(g, heldView{"seed", c, l}, responseGallery(c))
}
