//go:build gisplit

package meshgi

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/offscreen"
)

const splitWidth, splitHeight = 1280, 720

func splitFloat(v scalar) uint32 { return math.Float32bits(float32(v)) }
func splitVec(d []uint32, i uint32) vec {
	return vec{scalar(math.Float32frombits(d[i])), scalar(math.Float32frombits(d[i+1])), scalar(math.Float32frombits(d[i+2]))}
}
func splitPacked(v vec, k float64) uint32 {
	var p uint32
	for i := range 3 {
		p |= uint32(uint8(int(math.Round(float64(v[i])*k)))) << (i * 8)
	}
	return p
}

type splitView struct {
	depth []uint32
	tiles []Hit
	pitch int
}

func splitGBuffer(w *Scene, c Camera, pitch int, atlas, stagger bool) splitView {
	// Trace the primary surface once for this fixed view. The static
	// G-buffer stands in for the renderer's existing depth and normals.
	s := &Solver{scene: w, cfg: Config{Width: splitWidth, Height: splitHeight}, view: make([]Hit, splitWidth*splitHeight)}
	// Shift the raster origin half a pixel so probes read exactly the
	// same rays as the independent CPU walk. The 8-pixel control aliases the
	// grid. The staggered run moves both tile coordinates by two pixels.
	forward := c.Target.Subtract(c.Eye).Normal()
	c.Right = forward.Cross(c.Up).Normal()
	c.Up = c.Right.Cross(forward)
	c.CenterX, c.CenterY = .5+.5/splitWidth, .5+.5/splitHeight
	s.discover(c)
	v := splitView{make([]uint32, len(s.view)*3), make([]Hit, len(s.view)/(pitch*pitch)), pitch}
	base := splitStarts(w)
	parallel(len(s.view), func(i int) {
		h := s.view[i]
		if h.Instance < 0 {
			return
		}
		v.depth[i*3] = splitFloat(h.T)
		v.depth[i*3+1] = splitPacked(h.Normal, 127) | uint32(h.Instance+1)<<24
		if atlas {
			v.depth[i*3] = uint32(splitFace(h, base) + 1)
			v.depth[i*3+1] = splitUV(h)
		}
		v.depth[i*3+2] = splitPacked(h.Albedo, 255)
	})
	center := pitch / 2
	if stagger {
		center += 2
	}
	for i := range v.tiles {
		x, y := i%(splitWidth/pitch), i/(splitWidth/pitch)
		v.tiles[i] = s.view[(y*pitch+center)*splitWidth+x*pitch+center]
	}
	return v
}

// Screen receivers have independent cosine stencils. A miss stays zero.
// Sites and trace budgets are independent of the reference grid.
func (v splitView) links(w *Scene, g splitGraph, taps int) []uint16 {
	links := make([]uint16, len(v.tiles)*taps)
	parallel(len(v.tiles), func(i int) {
		h := v.tiles[i]
		if h.Instance < 0 {
			return
		}
		a := h.Position.Add(h.Normal.Scale(offset))
		for k := range taps {
			q, ok := w.Trace(a, direction(h.Normal, hash(uint32(i)^0x563d), uint32(k)), matrix.FloatMax)
			if ok {
				links[i*taps+k] = g.gpuID(q)
			}
		}
	})
	return links
}

func splitBuffer(g splitGraph, v splitView, visible []uint16, bvh []uint32, l Light, atlas splitAtlas) []uint32 {
	sites, edges, stride := g.gpuGraph()
	rows := len(edges) / stride
	if len(sites)%rows != 0 || len(edges)%2 != 0 || len(visible)%2 != 0 {
		panic("invalid graph")
	}
	d := make([]uint32, 32, splitWidth*splitHeight*5+len(edges)/2+len(visible)/2+len(bvh)+len(sites)*18+len(v.tiles)*6+4096)
	d[1], d[2], d[3] = uint32(len(sites)), uint32(rows), uint32(stride)
	d[14], d[15], d[16], d[17] = uint32(v.pitch), uint32(len(visible)/len(v.tiles)), splitWidth, splitHeight
	for i := range 3 {
		d[22+i] = splitFloat(l.Position[i])
		d[25+i] = splitFloat(l.Power[i])
	}
	if len(atlas.addresses) > 0 {
		d[28] = uint32(len(d))
		d = append(d, atlas.addresses...)
	}
	d[4] = uint32(len(d))
	for _, h := range sites {
		for _, p := range []vec{h.Position, h.Normal, h.Albedo} {
			d = append(d, splitFloat(p[0]), splitFloat(p[1]), splitFloat(p[2]))
		}
	}
	for j, links := range [][]uint16{edges, visible} {
		d[5+j*4] = uint32(len(d))
		for k := 0; k < len(links); k += 2 {
			if int(links[k]) > len(sites) || int(links[k+1]) > len(sites) {
				panic("donor outside graph")
			}
			d = append(d, uint32(links[k])|uint32(links[k+1])<<16)
		}
	}
	reserve := func(slot, n int) { d[slot] = uint32(len(d)); d = append(d, make([]uint32, n)...) }
	reserve(6, len(sites)*3)
	reserve(7, rows*3)
	reserve(8, rows*3)
	if d[28] != 0 {
		reserve(11, rows*6)
	} else {
		reserve(11, len(v.tiles)*6)
	}
	reserve(18, 120)
	reserve(20, 6*576)
	d[10] = uint32(len(d))
	d = append(d, bvh...)
	d[12] = uint32(len(d))
	d = append(d, v.depth...)
	reserve(13, 2*splitWidth*splitHeight)
	return d
}

func splitImage(t *testing.T, path string, d []uint32) {
	im := image.NewRGBA(image.Rect(0, 0, splitWidth, splitHeight))
	channel := func(q uint32) uint8 {
		q &= 65535
		// Radiance is nonnegative binary16, including subnormals.
		v := math.Ldexp(float64(q&1023), -24)
		if q >= 1024 {
			v = math.Ldexp(1+float64(q&1023)/1024, int(q>>10)-15)
		}
		if q >= 31744 {
			t.Fatalf("invalid radiance %x", q)
		}
		return uint8(255*math.Pow(1-math.Exp(-6*v), 1/2.2) + .5)
	}
	for i := range splitWidth * splitHeight {
		a, b := d[d[13]+uint32(i*2)], d[d[13]+uint32(i*2+1)]
		im.SetRGBA(i%splitWidth, i/splitWidth, color.RGBA{channel(a), channel(a >> 16), channel(b), 255})
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
}

func splitPasses(t *testing.T, dir string, d []uint32) []offscreen.Pass {
	size := []uint32{1, d[1], d[2], d[2], d[2], d[2], d[16] * d[17] / (d[14] * d[14]), d[16] * d[17]}
	if d[28] != 0 {
		size[6] = d[2]
	}
	var passes []offscreen.Pass
	for i, count := range size {
		spv, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("p%d.spv", i)))
		if err != nil {
			t.Fatal(err)
		}
		groups := (count + 63) / 64
		if os.Getenv("KAIJU_GI_DETAIL") == "team" && i >= 2 && i <= 6 {
			groups = count
		}
		passes = append(passes, offscreen.Pass{SPIRV: spv, GroupsX: groups, GroupsY: 1})
	}
	return passes
}

// A/B the actual command sequences in forward, reverse, forward order.
// Keep the same mapped allocation and queue wait for every submission.
// The resolve-only control consumes the prior complete frame.
func splitProfile(t *testing.T, dir, name string, d []uint32) {
	passes := splitPasses(t, dir, d)
	d[19] = splitFloat(2)
	for trial := 1; trial <= 3; trial++ {
		order := []int{1, 2, 6, 7, 8, 0}
		if trial == 2 {
			slices.Reverse(order)
		}
		for _, end := range order {
			active := passes[:end]
			if end == 0 {
				active = passes[7:]
			}
			d[0] = 88
			var times [120]float64
			err := offscreen.RunSequence(active, d, func(submit func() error) error {
				for i := range 152 {
					var timer chrono.HighResolutionTimer
					timer.Start()
					if err := submit(); err != nil {
						return err
					}
					elapsed := float64(ms(timer.Elapsed()))
					if i >= 32 {
						times[i-32] = elapsed
					}
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if end != 0 && d[0] != 240 {
				t.Fatal("incomplete stage replay")
			}
			var total float64
			for i, x := range times {
				total += x
				t.Logf("STAGEFRAME,%s,%d,%d,%d,%.7f", name, end, trial, i, x)
			}
			slices.Sort(times[:])
			t.Logf("STAGE,%s,%d,%d,%.7f,%.7f,%.7f,%.7f", name, end, trial, total/120, times[113], times[118], times[119])
		}
	}
}
func splitRun(t *testing.T, dir, name, view string, d []uint32, n int) {
	passes := splitPasses(t, dir, d)
	initial := d[0]
	start := time.Now()
	var setup float64
	var frames []float64
	err := offscreen.RunSequence(passes, d, func(submit func() error) error {
		setup = float64(ms(time.Since(start)))
		for range n {
			var timer chrono.HighResolutionTimer
			timer.Start()
			if err := submit(); err != nil {
				return err
			}
			frames = append(frames, float64(ms(timer.Elapsed())))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if int(d[0]) != n+int(initial) {
		t.Fatalf("expected %d submits, got %d", n, d[0])
	}
	if n > 1 {
		var sum float64
		for i, v := range frames[32:] {
			sum += v
			t.Logf("GPUFRAME,%s,%s,%d,%.7f", name, view, i, v)
		}
		vals := slices.Clone(frames[32:])
		slices.Sort(vals)
		seen := map[uint32]bool{}
		for _, word := range d[d[18] : d[18]+120] {
			seen[word] = true
		}
		t.Logf("GPURUN,%s,%s,%.6f,%.6f,%.6f,%.6f,%.6f,%.6f,%d", name, view, setup, frames[0], sum/120, vals[113], vals[118], vals[119], len(seen))
	}
}

func splitCheck(t *testing.T, w *Scene, g splitGraph, l Light, name, view string, d []uint32, ref []heldPoint) {
	sites, _, _ := g.gpuGraph()
	s := Solver{scene: w}
	var a, b scalar
	l.Position[0] = scalar(math.Float32frombits(d[21]))
	for i, h := range sites {
		target := s.Direct(h, l)
		actual := splitVec(d, d[6]+uint32(i*3))
		a += difference(target, actual)
		b += luminance(target)
	}
	var first, tail, total heldMetric
	n := 0
	for i, p := range ref {
		if p.hit.Instance < 0 {
			continue
		}
		n++
		x, y := i%32*40+20, i/32*40+20
		idx := uint32(y*splitWidth + x)
		miss := d[d[13]+idx*2+1]>>16 == 0
		pos := d[20] + uint32(i*6)
		v := luminance(splitVec(d, pos))
		f := luminance(splitVec(d, pos+3))
		if !(v >= 0 && f >= 0 && v < 1e6 && f <= v+1e-5) {
			t.Fatal("invalid GPU result", v, f)
		}
		r := luminance(p.total)
		total.add(v, r, p.noise, miss)
		first.add(f, p.first, 0, miss)
		tail.add(v-f, r-p.first, 0, miss)
	}
	if !(b > 0 && total.estimate > 0) {
		t.Fatal("empty GPU result")
	}
	t.Logf("GPUQUALITY,%s,%s,%d,%d,%.8f,%.8f,%.8f,%.8f,%.8f,%.8f,%.9g", name, view, n, total.misses, total.estimate/total.ref, total.err/total.ref, first.estimate/first.ref, first.err/first.ref, tail.estimate/tail.ref, tail.err/tail.ref, a/b)
}

func TestSplitGPU(t *testing.T) {
	names, w, c, l, cfg := experiment27(t)
	dir := os.Getenv("KAIJU_GI_GPU")
	if dir == "" {
		t.Skip("set KAIJU_GI_GPU to compiled kernels")
	}
	detail := os.Getenv("KAIJU_GI_DETAIL")
	taps, pitch := 128, 16
	if detail == "dense" {
		taps = 512
	}
	if detail == "fine" || detail == "stagger" {
		pitch = 8
	}
	at := time.Now()
	bvh := splitBVH(w)
	t.Logf("GPUBVH,%d,%.6f", len(bvh)*4, ms(time.Since(at)))
	views := append(views27(c, l), view27{"turn", vec{0, c.Eye[1], -4.9}, c.Target, l.Position})
	if detail == "smoke" || detail == "stages" {
		views = views[:1]
	}
	atlases := make([]splitAtlas, len(names))
	graphs := make([]splitGraph, len(names))
	for i, name := range names {
		var g splitGraph
		if name == "compact" {
			g = compactStrata(w, cfg)
		} else {
			g = NewOperator27(name, w, cfg).(splitGraph)
		}
		at = time.Now()
		stats := g.Update(c, l, Screen{})
		t.Logf("GPUBUILD,%s,%d,%d,%.6f", name, stats.Bytes, stats.Fresh, ms(time.Since(at)))
		graphs[i] = g
		if detail == "atlas" {
			at = time.Now()
			atlases[i] = makeSplitAtlas(w, g)
			t.Logf("GPUATLAS,%s,%d,%.6f", name, len(atlases[i].addresses)*4, ms(time.Since(at)))
		}
	}
	for _, v := range views {
		eye, lamp := c, l
		eye.Eye, eye.Target, lamp.Position = v.eye, v.target, v.light
		at = time.Now()
		screen := splitGBuffer(w, eye, pitch, detail == "atlas", detail == "stagger")
		primary := ms(time.Since(at))
		ref := heldReference(w, heldView{v.name, eye, lamp}, 1024)
		var moved []heldPoint
		if v.name == "gallery" && detail != "smoke" && detail != "stages" {
			_, end := moved27(c, l, "relight", 29)
			moved = heldReference(w, heldView{"move", eye, end}, 1024)
		}
		for i, g := range graphs {
			name := names[i]
			at = time.Now()
			var links []uint16
			if detail != "atlas" {
				links = screen.links(w, g, taps)
			}
			linkTime := ms(time.Since(at))
			at = time.Now()
			d := splitBuffer(g, screen, links, bvh, lamp, atlases[i])
			if detail == "stagger" {
				d[29] = 2
			}
			t.Logf("GPUVIEW,%s,%s,%d,%d,%d,%d,%d,%.6f,%.6f,%.6f", name, v.name, pitch, taps, len(links), d[10]*4, len(d)*4, primary, linkTime, ms(time.Since(at)))
			splitRun(t, dir, name, v.name, d, 1)
			splitCheck(t, w, g, lamp, name, v.name, d, ref)
			if detail == "stages" {
				splitProfile(t, dir, name, d)
				continue
			}
			if v.name == "gallery" || v.name == "turn" {
				splitImage(t, filepath.Join(dir, name+"-"+v.name+".png"), d)
			}
			if v.name == "gallery" && detail != "smoke" && detail != "stages" {
				d[19] = splitFloat(2)
				d[0] = 29
				splitRun(t, dir, name, "move", d, 1)
				splitCheck(t, w, g, lamp, name, "move", d, moved)
				splitImage(t, filepath.Join(dir, name+"-move.png"), d)
				for j := range 3 {
					d[0] = 88 // 32 warm-up frames finish at the end of a cycle
					splitRun(t, dir, name, fmt.Sprint(j+1), d, 152)
				}
			}
		}
	}
}
