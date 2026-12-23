// Copyright (c) 2015-present Brent Farris. MIT License.

package gi30

import (
	"image"
	"image/png"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"kaijuengine.com/integration_testing/gi29"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
	"kaijuengine.com/rendering/gi/trace"
	"kaijuengine.com/tinybvh"
)

const qW, qH = 320, 200

type qV = matrix.Vec3
type qF = matrix.Float

// Independent CPU paths. Build a binary tree from the original vertices.
// Only the scene, camera, radiance units and display transform are shared.
type oracle struct {
	tris                      []gi.Triangle
	light                     gi.Lighting
	cam                       raster.Camera
	tree                      *tinybvh.BVH
	normal                    []qV
	forward, right, down, sun qV
}

func newOracle(t *testing.T, tris []gi.Triangle, l gi.Lighting, cam raster.Camera) *oracle {
	r := &oracle{tris: tris, light: l, cam: cam}
	verts := make([]qV, 0, 3*len(tris))
	for _, tri := range tris {
		a, b, c := tri.P[0], tri.P[1], tri.P[2]
		verts = append(verts, a, b, c)
		n := b.Subtract(a).Cross(c.Subtract(a))
		if n != (qV{}) {
			n = n.Normal()
		}
		r.normal = append(r.normal, n)
	}
	tree, err := tinybvh.New(verts, nil, tinybvh.Options{Layout: tinybvh.Binary})
	if err != nil {
		t.Fatal(err)
	}
	r.tree = tree
	r.forward = cam.Target.Subtract(cam.Eye).Normal()
	r.right = r.forward.Cross(qV{0, 1, 0}).Normal()
	r.down = r.forward.Cross(r.right)
	if l.Sun != (qV{}) {
		r.sun = l.SunDirection.Normal()
	}
	return r
}

type receiver struct {
	face  uint32
	point qV
}

func (r *oracle) primary(i int) (receiver, bool) {
	step := 2 * matrix.Tan(matrix.Deg2Rad(r.cam.FovY/2)) / qH
	d := r.forward.Add(r.right.Scale((qF(i%qW) + .5 - qW/2) * step)).Add(r.down.Scale((qF(i/qW) + .5 - qH/2) * step))
	h, ok := r.tree.IntersectFront(tinybvh.Ray{Origin: r.cam.Eye, Direction: d, Limit: matrix.FloatMax}, false)
	return receiver{h.Prim, r.cam.Eye.Add(d.Scale(h.T))}, ok
}

// Evaluate point and sun visibility. The bit mask identifies shadow
// transitions without relying on either renderer's output.
func (r *oracle) sources(s receiver) (qV, uint64) {
	var light qV
	var mask uint64
	normal := r.normal[s.face]
	origin := s.point.Add(normal.Scale(1e-5))
	for i, p := range r.light.Points {
		d := p.Position.Subtract(origin)
		if d.LengthSquared() == 0 {
			continue
		}
		if c := normal.Dot(d.Normal()); c > 0 && !r.tree.IsOccluded(tinybvh.Ray{Origin: origin, Direction: d, Limit: 1}) {
			mask |= 1 << i
			light.AddAssign(p.Power.Scale(c / max(.04, d.LengthSquared())))
		}
	}
	if c := normal.Dot(r.sun); c > 0 && !r.tree.IsOccluded(tinybvh.Ray{Origin: origin, Direction: r.sun, Limit: matrix.FloatMax}) {
		mask |= 1 << 32
		light.AddAssign(r.light.Sun.Scale(c))
	}
	light.MultiplyAssign(r.tris[s.face].Albedo)
	if len(r.light.Emission) > 0 {
		light.AddAssign(r.light.Emission[s.face])
	}
	return light, mask
}

// A uniform sphere direction plus the surface normal samples a cosine
// hemisphere. Sky on a primary escape is direct light as in E29.
func (r *oracle) walk(s receiver, rng *rand.Rand) (result gi.Sample) {
	throughput := qV{1, 1, 1}
	for depth := 0; depth <= 3; depth++ {
		term := &result.Indirect
		if depth == 0 {
			term = &result.Direct
		}
		radiance, _ := r.sources(s)
		term.AddAssign(radiance.Multiply(throughput))
		throughput.MultiplyAssign(r.tris[s.face].Albedo)
		n := r.normal[s.face]
		z := qF(rng.Float32())*2 - 1
		rad := matrix.Sqrt(1 - z*z)
		angle := qF(rng.Float32()) * 6.28318530718
		d := n.Add(qV{rad * matrix.Cos(angle), rad * matrix.Sin(angle), z})
		o := s.point.Add(n.Scale(1e-5))
		hit, ok := r.tree.Intersect(tinybvh.Ray{Origin: o, Direction: d, Limit: matrix.FloatMax})
		if !ok {
			term.AddAssign(r.light.Sky.Multiply(throughput))
			break
		}
		if r.normal[hit.Prim].Dot(d) >= 0 {
			break
		}
		s = receiver{hit.Prim, o.Add(d.Scale(hit.T))}
	}
	return
}

func display(v qV) uint32 {
	out := uint32(0xff000000)
	for i, x := range v {
		out |= uint32(matrix.Round(255*matrix.Pow(x/(1+x), 1/2.2))) << (16 - 8*i)
	}
	return out
}

type pathProbe struct {
	index int
	receiver
	stream [2]gi.Sample
}

func (r *oracle) reference() []pathProbe {
	var probes []pathProbe
	for y := 5; y < qH; y += 10 {
		for x := 5; x < qW; x += 10 {
			if hit, ok := r.primary(y*qW + x); ok {
				probes = append(probes, pathProbe{index: y*qW + x, receiver: hit})
			}
		}
	}
	var wg sync.WaitGroup
	for worker := range 4 {
		wg.Go(func() {
			for k := worker; k < len(probes); k += 4 {
				p := &probes[k]
				for j := range p.stream {
					rng := rand.New(rand.NewPCG(uint64(1+p.index), uint64(j+77)))
					const n = 1024
					for range n {
						sample := r.walk(p.receiver, rng)
						p.stream[j].Direct.AddAssign(sample.Direct.Scale(1. / n))
						p.stream[j].Indirect.AddAssign(sample.Indirect.Scale(1. / n))
					}
				}
			}
		})
	}
	wg.Wait()
	return probes
}

func rgbError(a, b uint32) int {
	var total int
	for k := range 3 {
		diff := int(byte(a>>(8*k))) - int(byte(b>>(8*k)))
		total += max(diff, -diff)
	}
	return total
}

func probeMAE(probes []pathProbe, pixels []uint32, combined bool) qF {
	var total int
	for _, p := range probes {
		v := p.stream[0].Indirect.Add(p.stream[1].Indirect)
		if combined {
			v.AddAssign(p.stream[0].Direct.Add(p.stream[1].Direct))
		}
		total += rgbError(pixels[p.index], display(v.Scale(.5)))
	}
	return qF(total) / qF(3*len(probes))
}

func saveQuality(t *testing.T, name string, pixels []uint32) {
	dir := os.Getenv("KAIJU_GI30_IMAGES")
	if dir == "" {
		return
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, qW, qH))
	for i, v := range pixels {
		img.Pix[4*i], img.Pix[4*i+1], img.Pix[4*i+2], img.Pix[4*i+3] = byte(v>>16), byte(v>>8), byte(v), 255
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, img)
	if closeErr := f.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// Ignore sky in this diagnostic alone. Stochastic sky visibility would
// conflate Monte Carlo noise with deterministic shadow boundary error.
func (r *oracle) compareShadows(t *testing.T, name string, old, current []uint32) {
	ref := make([]uint32, qW*qH)
	type tag struct {
		face   uint32
		lights uint64
	}
	ids := make([]tag, len(ref))
	var full, edge [2]int
	var hits, edges int
	for i := range ref {
		hit, ok := r.primary(i)
		if !ok {
			continue
		}
		hits++
		value, mask := r.sources(hit)
		ref[i] = display(value)
		ids[i] = tag{hit.face, mask}
		full[0] += rgbError(ref[i], old[i])
		full[1] += rgbError(ref[i], current[i])
	}
	for i, c := range ref {
		if c == 0 {
			continue
		}
		for _, j := range [...]int{i - 1, i + 1, i - qW, i + qW} {
			if j < 0 || j >= len(ref) || (i/qW != j/qW && i%qW != j%qW) || ref[j] == 0 {
				continue
			}
			if ids[i].face == ids[j].face && ids[i].lights != ids[j].lights && rgbError(c, ref[j]) >= 18 {
				edges++
				edge[0] += rgbError(c, old[i])
				edge[1] += rgbError(c, current[i])
				break
			}
		}
	}
	saveQuality(t, name+"-shadow-ref", ref)
	saveQuality(t, name+"-shadow-29", old)
	saveQuality(t, name+"-shadow-30", current)
	t.Logf("%s shadows hits=%d edge_pixels=%d RGB_MAE all29=%.4f all30=%.4f edge29=%.4f edge30=%.4f", name, hits, edges, qF(full[0])/qF(3*hits), qF(full[1])/qF(3*hits), qF(edge[0])/qF(3*edges), qF(edge[1])/qF(3*edges))
	if edges == 0 || full[1] >= full[0] || edge[1] >= edge[0] {
		t.Errorf("%s no improvement in direct or shadow edge error", name)
	}
}

// Match the E29 solver and compute display at the same resolution. The
// gallery uses the E28 gallery settings and its single point source.
type control struct {
	shadow, indirect, combined, firstIndirect, firstCombined []uint32
}

func (r *oracle) lattice(t *testing.T, n, dirs int) (old control) {
	graph, err := gi.NewDynamic(r.tris, len(r.tris), n, dirs, false)
	if err != nil {
		t.Fatal(err)
	}
	err = raster.Run(r.tris, n, qW, qH, func(draw func(raster.Camera, []gi.Sample, int) ([]uint32, error)) error {
		l := r.light
		l.Sky = qV{}
		direct, _, err := graph.Update(r.tris, l, 0)
		if err != nil {
			return err
		}
		pixels, err := draw(r.cam, direct, 1)
		if err != nil {
			return err
		}
		old.shadow = slices.Clone(pixels)
		if _, _, err = graph.Update(r.tris, r.light, 3); err != nil {
			return err
		}
		pixels, err = draw(r.cam, graph.Filtered(), 2)
		if err != nil {
			return err
		}
		old.firstIndirect = slices.Clone(pixels)
		pixels, err = draw(r.cam, graph.Filtered(), 0)
		if err != nil {
			return err
		}
		old.firstCombined = slices.Clone(pixels)
		if _, _, err = graph.Update(r.tris, r.light, 3); err != nil {
			return err
		}
		pixels, err = draw(r.cam, graph.Filtered(), 2)
		if err != nil {
			return err
		}
		old.indirect = slices.Clone(pixels)
		pixels, err = draw(r.cam, graph.Filtered(), 0)
		old.combined = slices.Clone(pixels)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return old
}

func (r *oracle) evaluate(t *testing.T, draw trace.Draw, name string, old control) {
	l := r.light
	l.Sky = qV{}
	render := func(mode int, reset bool) []uint32 {
		pixels, err := draw(r.cam, r.tris, l, mode, reset)
		if err != nil {
			t.Fatal(err)
		}
		return pixels
	}
	r.compareShadows(t, name, old.shadow, render(1, false))
	l = r.light
	probes := r.reference()
	if len(probes) == 0 {
		t.Fatal("no visible reference hits")
	}
	var split int
	for _, p := range probes {
		split += rgbError(display(p.stream[0].Indirect), display(p.stream[1].Indirect))
	}
	var first, settled []uint32
	var curve []qF
	for frame := 1; frame <= 64; frame++ {
		pixels := render(2, false)
		switch frame {
		case 1, 4, 32, 64:
			curve = append(curve, probeMAE(probes, pixels, false))
		}
		if frame == 1 {
			first = slices.Clone(pixels)
		}
		if frame == 64 {
			settled = slices.Clone(pixels)
		}
	}
	if !slices.Equal(settled, render(2, false)) {
		t.Error("changed after accumulation cap", name)
	}
	if !slices.Equal(first, render(2, true)) {
		t.Error("reset did not restore first frame", name)
	}
	var combined []uint32
	var firstCombined []uint32
	for i := range 32 {
		combined = render(0, false)
		if i == 0 {
			firstCombined = slices.Clone(combined)
		}
	}
	t.Logf("%s first update RGB_MAE indirect29=%.3f indirect30=%.3f combined29=%.3f combined30=%.3f",
		name, probeMAE(probes, old.firstIndirect, false), curve[0], probeMAE(probes, old.firstCombined, true), probeMAE(probes, firstCombined, true))
	saveQuality(t, name+"-first-29", old.firstCombined)
	saveQuality(t, name+"-first-30", firstCombined)
	saveQuality(t, name+"-combined-29", old.combined)
	saveQuality(t, name+"-combined-30", combined)
	saveQuality(t, name+"-indirect-30", settled)
	t.Logf("%s probes=%d RGB_MAE split=%.3f indirect29=%.3f indirect30_1_4_32_64=%.3f combined29=%.3f combined30_32=%.3f",
		name, len(probes), qF(split)/qF(3*len(probes)), probeMAE(probes, old.indirect, false), curve, probeMAE(probes, old.combined, true), probeMAE(probes, combined, true))
	if curve[3] >= curve[0] {
		t.Errorf("%s no convergence after 64 frames", name)
	}
}

func TestRoomQuality(t *testing.T) {
	if os.Getenv("KAIJU_GI30_REFERENCE") != "1" {
		t.Skip("set KAIJU_GI30_REFERENCE=1 for Vulkan readback and offline paths")
	}
	type view struct {
		name string
		r    *oracle
		old  control
	}
	var views []view
	for _, shot := range gi29.Shots() {
		switch shot.Name {
		case "combined", "motion", "cut":
		default:
			continue
		}
		s := gi29.NewScene()
		s.Set(shot.Pose)
		eye, target := shot.Pose.Camera()
		r := newOracle(t, s.Triangles, s.Lights, raster.Camera{Eye: eye, Target: target, FovY: gi29.FovY})
		views = append(views, view{shot.Name, r, r.lattice(t, gi29.N, gi29.Directions)})
	}
	err := trace.Run(qW, qH, len(views[0].r.tris), func(draw trace.Draw) error {
		for _, v := range views {
			v.r.evaluate(t, draw, v.name, v.old)
		}
		// A moving sequence reuses caller-owned memory. A cold restart must
		// agree with automatic invalidation on each edit including a cut.
		s := gi29.NewScene()
		p := gi29.Start()
		for i := range 12 {
			p.Phase = qF(i) * .17
			if i == 6 {
				p.Yaw = 31
			}
			s.Set(p)
			eye, target := p.Camera()
			cam := raster.Camera{Eye: eye, Target: target, FovY: gi29.FovY}
			frame, err := draw(cam, s.Triangles, s.Lights, 0, false)
			if err != nil {
				return err
			}
			saved := slices.Clone(frame)
			cold, err := draw(cam, s.Triangles, s.Lights, 0, true)
			if err != nil {
				return err
			}
			if !slices.Equal(saved, cold) {
				t.Fatalf("history remained on edit %d", i)
			}
			if _, err = draw(cam, s.Triangles, s.Lights, 0, false); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestImportedQuality(t *testing.T) {
	file := os.Getenv("KAIJU_GI30_GALLERY")
	if os.Getenv("KAIJU_GI30_REFERENCE") != "1" || file == "" {
		t.Skip("set KAIJU_GI30_REFERENCE=1 and KAIJU_GI30_GALLERY to the Nocturne GLB")
	}
	tris, err := Gallery(file)
	if err != nil {
		t.Fatal(err)
	}
	l, cam := GalleryPose(0, 0, 0)
	r := newOracle(t, tris, l, cam)
	old := r.lattice(t, 1, 24)
	err = trace.Run(qW, qH, len(tris), func(draw trace.Draw) error {
		r.evaluate(t, draw, "gallery", old)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Two continuous triangles span both rooms. The camera looks exactly down
// the edge of a zero-width partition at x=0, so even the first pixel across
// the seam belongs to the dark receiver. A second plane facing the receiver
// reflects the left lamp. No source can reach the right half until removal.
func TestThinWall(t *testing.T) {
	if os.Getenv("KAIJU_GI30_REFERENCE") != "1" {
		t.Skip("set KAIJU_GI30_REFERENCE=1 for the Vulkan divider")
	}
	checkDivider(t, trace.Run)
}

func checkDivider(t *testing.T, session func(int, int, int, func(trace.Draw) error) error) {
	var tris []gi.Triangle
	quad := func(a, b, c, d qV) {
		for _, p := range [][3]qV{{a, b, c}, {a, c, d}} {
			tris = append(tris, gi.Triangle{P: p, Albedo: qV{.7, .7, .7}})
		}
	}
	quad(qV{-2, -2, 0}, qV{2, -2, 0}, qV{2, 2, 0}, qV{-2, 2, 0})
	quad(qV{-2, -2, 1}, qV{-2, 2, 1}, qV{2, 2, 1}, qV{2, -2, 1})
	quad(qV{0, -3, -.1}, qV{0, 3, -.1}, qV{0, 3, 1.1}, qV{0, -3, 1.1})
	cam := raster.Camera{Eye: qV{0, 0, 2}, FovY: 56}
	l := gi.Lighting{Points: []gi.Light{{Position: qV{-.6, 0, .5}, Power: qV{1, .4, .2}}}}
	count := func(pixels []uint32) (left, right int) {
		for i, v := range pixels {
			if v&0xffffff != 0 {
				if i%qW < qW/2 {
					left++
				} else {
					right++
				}
			}
		}
		return
	}
	old := newOracle(t, tris, l, cam).lattice(t, gi29.N, gi29.Directions)
	err := session(qW, qH, len(tris), func(draw trace.Draw) error {
		for _, mode := range []int{0, 2} {
			control := old.combined
			if mode == 2 {
				control = old.indirect
			}
			_, leaks := count(control)
			var lit, escaped int
			for i := range 8 {
				pixels, err := draw(cam, tris, l, mode, false)
				if err != nil {
					return err
				}
				lit, escaped = count(pixels)
				if escaped != 0 || lit == 0 {
					t.Errorf("divider mode=%d frame=%d lit=%d leaked=%d", mode, i, lit, escaped)
				}
			}
			t.Logf("divider mode=%d dark_pixels=%d leaked29=%d leaked=%d lit=%d", mode, qW*qH/2, leaks, escaped, lit)
		}
		pixels, err := draw(cam, tris[:4], l, 2, false)
		if err != nil {
			return err
		}
		if _, right := count(pixels); right == 0 {
			t.Error("no bounce restored after removal")
		}
		pixels, err = draw(cam, tris[:4], gi.Lighting{}, 2, false)
		if err != nil {
			return err
		}
		if a, b := count(pixels); a+b != 0 {
			t.Error("stale light after blackout")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
