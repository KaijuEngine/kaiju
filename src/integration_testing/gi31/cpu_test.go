// Experiment 31 B. Test the cost of moving per-hit visibility to TinyBVH
// without changing the renderer default. Build a second binary with -tags=purego
// for the scalar control. Both use the same Wide8 layout and four workers.
package gi31

import (
	_ "embed"
	"fmt"
	"math"
	"math/bits"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
	"unsafe"

	"kaijuengine.com/integration_testing/gi29"
	"kaijuengine.com/integration_testing/gi30"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
	"kaijuengine.com/rendering/gi/trace"
	"kaijuengine.com/rendering/offscreen"
	"kaijuengine.com/tinybvh"
)

//go:generate glslc -O --target-env=vulkan1.1 cpu_lighting.comp -o cpu_lighting.spv
//go:embed cpu_lighting.spv
var cpuLighting []byte

type cpuF = matrix.Float
type cpuV = matrix.Vec3

const (
	cpuW             = 320
	cpuH             = 200
	cpuPixels        = cpuW * cpuH
	cpuHeader        = 224
	cpuFace          = cpuHeader + 3*cpuPixels
	cpuFlip   uint32 = 1 << 31
	cpuSun    uint32 = 1 << 30
)

type cpuPose struct {
	faces  []gi.Triangle
	lights gi.Lighting
	cam    raster.Camera
	opt    trace.Options
}

type cpuFrame struct {
	cpuPose
	tree              *tinybvh.BVH
	vertices, normals []cpuV
	f, dx, dy, sun    cpuV
	// Header, three words per primary, nine per face, ARGB output.
	buf []uint32
}

func newCPUFrame(n int) *cpuFrame {
	return &cpuFrame{vertices: make([]cpuV, 3*n), normals: make([]cpuV, n),
		buf: make([]uint32, cpuFace+9*n+cpuPixels)}
}

func (s *cpuFrame) prepare(p cpuPose, changed bool) error {
	if len(p.faces) != len(s.normals) || len(p.lights.Points) > 32 || (len(p.lights.Emission) > 0 && len(p.lights.Emission) != len(p.faces)) || p.lights.Sky != (cpuV{}) {
		return fmt.Errorf("unsupported CPU visibility input")
	}
	s.cpuPose = p
	f := p.cam.Target.Subtract(p.cam.Eye)
	r := f.Cross(cpuV{0, 1, 0}).Normal()
	step := 2 * matrix.Tan(matrix.Deg2Rad(p.cam.FovY)*.5) / cpuH
	s.f = f.Normal()
	s.dx, s.dy = r.Scale(step), s.f.Cross(r).Scale(step)
	s.sun = cpuV{}
	if p.lights.Sun != (cpuV{}) {
		s.sun = p.lights.SunDirection.Normal()
	}
	if s.tree != nil && !changed {
		return nil
	}
	for i, t := range p.faces {
		copy(s.vertices[3*i:], t.P[:])
		s.normals[i] = t.P[1].Subtract(t.P[0]).Cross(t.P[2].Subtract(t.P[0])).Normal()
	}
	if s.tree == nil {
		var err error
		s.tree, err = tinybvh.New(s.vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8})
		return err
	}
	return s.tree.Refit()
}

func (s *cpuFrame) direction(id int) cpuV {
	return s.f.Add(s.dx.Scale(cpuF(id%cpuW) + .5 - cpuW/2)).Add(s.dy.Scale(cpuF(id/cpuW) + .5 - cpuH/2)).Normal()
}

func (s *cpuFrame) point(d, n cpuV, t cpuF) cpuV {
	p := s.cam.Eye.Add(d.Scale(t))
	return p.Add(n.Scale(max(1e-5, 2e-7*max(matrix.Abs(p[0]), matrix.Abs(p[1]), matrix.Abs(p[2])))))
}

func cpuBits(x cpuF) uint32 { return math.Float32bits(float32(x)) }

// Return the actual number of shadow queries issued. A separate point mask
// keeps the high lamp bits available even when sun and flipped normals occur.
func (s *cpuFrame) visibility(id int) int {
	d := s.direction(id)
	ray := tinybvh.Ray{Origin: s.cam.Eye, Direction: d, Limit: 1e20}
	var hit tinybvh.Hit
	var ok bool
	if s.opt.TwoSided {
		hit, ok = s.tree.Intersect(ray)
	} else {
		hit, ok = s.tree.IntersectFront(ray, false)
	}
	a := s.buf[cpuHeader+id*3:][:3]
	if !ok {
		clear(a)
		return 0
	}
	n := s.normals[hit.Prim]
	tag := hit.Prim + 1
	if n.Dot(d) >= 0 {
		tag |= cpuFlip
		n = n.Scale(-1)
	}
	p := s.point(d, n, hit.T)
	queries := 0
	if n.Dot(s.sun) > 0 {
		queries++
		if !s.tree.IsOccluded(tinybvh.Ray{Origin: p, Direction: s.sun, Limit: 1e20}) {
			tag |= cpuSun
		}
	}
	var mask uint32
	for i, l := range s.lights.Points {
		v := l.Position.Subtract(p)
		r := s.opt.Range
		if n.Dot(v) <= 0 || r > 0 && v.LengthSquared() >= r*r {
			continue
		}
		queries++
		if !s.tree.IsOccluded(tinybvh.Ray{Origin: p, Direction: v, Limit: 1}) {
			mask |= 1 << i
		}
	}
	a[0], a[1], a[2] = tag, mask, cpuBits(hit.T)
	return queries
}

// A complete direct-light fallback. It consumes the same visibility payload
// as cpu_lighting.comp and performs no Vulkan calls.
func (s *cpuFrame) shade(id int) uint32 {
	a := s.buf[cpuHeader+id*3:]
	color := uint32(0xff000000)
	if a[0] == 0 {
		return color
	}
	i := (a[0] &^ (cpuFlip | cpuSun)) - 1
	n := s.normals[i]
	if a[0]&cpuFlip != 0 {
		n = n.Scale(-1)
	}
	p := s.point(s.direction(id), n, cpuF(math.Float32frombits(a[2])))
	rgb := cpuV{}
	if a[0]&cpuSun != 0 {
		rgb = s.lights.Sun.Scale(min(1, n.Dot(s.sun)))
	}
	for mask := a[1]; mask != 0; mask &= mask - 1 {
		l := s.lights.Points[bits.TrailingZeros32(mask)]
		v := l.Position.Subtract(p)
		r2 := v.LengthSquared()
		t := matrix.Sqrt(max(r2, 1e-20))
		gain := matrix.Clamp(n.Dot(v)/t, 0, 1) / max(.04, r2)
		if r := s.opt.Range; r > 0 {
			lo := r * .666667
			u := matrix.Clamp((t-lo)/(r-lo), 0, 1)
			gain *= 1 - u*u*(3-2*u)
		}
		rgb.AddAssign(l.Power.Scale(gain))
	}
	rgb.MultiplyAssign(s.faces[i].Albedo)
	if len(s.lights.Emission) > 0 {
		rgb.AddAssign(s.lights.Emission[i])
	}
	for c, v := range rgb {
		color |= uint32(matrix.Round(255*matrix.Pow(v/(1+v), 1/2.2))) << (16 - 8*c)
	}
	return color
}

func (s *cpuFrame) workers(output []uint32) int {
	var counts [4]int
	var wg sync.WaitGroup
	for worker := range counts {
		wg.Go(func() {
			count := 0
			for y := worker; y < cpuH; y += len(counts) {
				for id := y * cpuW; id < (y+1)*cpuW; id++ {
					if output == nil {
						count += s.visibility(id)
					} else {
						output[id] = s.shade(id)
					}
				}
			}
			counts[worker] = count
		})
	}
	wg.Wait()
	return counts[0] + counts[1] + counts[2] + counts[3]
}

func (s *cpuFrame) upload(mapped []uint32, changed bool) int {
	put := func(i int, v cpuV) { s.buf[i], s.buf[i+1], s.buf[i+2] = cpuBits(v[0]), cpuBits(v[1]), cpuBits(v[2]) }
	put(0, s.cam.Eye)
	put(3, s.f)
	put(6, s.dx)
	put(9, s.dy)
	put(12, s.sun)
	put(15, s.lights.Sun)
	s.buf[19], s.buf[20], s.buf[21] = cpuBits(s.opt.Range), cpuFace, uint32(len(s.buf)-cpuPixels)
	for i, l := range s.lights.Points {
		put(24+6*i, l.Position)
		put(27+6*i, l.Power)
	}
	end := cpuFace
	if changed {
		for i, f := range s.faces {
			put(end, s.normals[i])
			put(end+3, f.Albedo)
			e := cpuV{}
			if len(s.lights.Emission) > 0 {
				e = s.lights.Emission[i]
			}
			put(end+6, e)
			end += 9
		}
	}
	return 4 * copy(mapped, s.buf[:end])
}

func TestCPUFallback(t *testing.T) {
	// A bright lamp in slot 31 above a front-facing receiver. Refit an
	// off-axis triangle over its light path without blocking the camera.
	faces := []gi.Triangle{
		{P: [3]cpuV{{-4, -4, 0}, {4, -4, 0}, {0, 4, 0}}, Albedo: cpuV{1, 1, 1}},
		{P: [3]cpuV{{4, -1, 1}, {5, -1, 1}, {4.5, 1, 1}}},
	}
	p := cpuPose{faces: faces, cam: raster.Camera{Eye: cpuV{0, 0, 3}, FovY: 55}}
	p.lights.Points = make([]gi.Light, 32)
	p.lights.Points[31] = gi.Light{Position: cpuV{2, 0, 2}, Power: cpuV{20, 0, 0}}
	s := newCPUFrame(len(faces))
	const center = cpuPixels/2 + cpuW/2
	if err := s.prepare(p, true); err != nil {
		t.Fatal(err)
	}
	s.visibility(center)
	if s.buf[cpuHeader+3*center+1] != 1<<31 || s.shade(center) <= 0xff000000 {
		t.Fatal("high point mask lost")
	}
	for j := range faces[1].P {
		faces[1].P[j][0] -= 3.5
	}
	if err := s.prepare(p, true); err != nil {
		t.Fatal(err)
	}
	s.visibility(center)
	if s.shade(center) != 0xff000000 {
		t.Fatal("refitted blocker failed")
	}
	p.lights.Points = append(p.lights.Points, gi.Light{})
	if err := s.prepare(p, true); err == nil {
		t.Fatal("accepted mask overflow")
	}
}

func cpuError(a, b []uint32) float64 {
	var total int64
	for i, x := range a {
		for _, k := range [...]int{0, 8, 16} {
			total += int64(matrix.AbsInt(int((x>>k)&255) - int((b[i]>>k)&255)))
		}
	}
	return float64(total) / (3 * float64(len(a)))
}

// This is a short diagnostic on sampled E30 poses, not a sustained frame
// benchmark. The control still traces a sky escape even with black sky.
// No cache filtering, presentation, scene generation or bounce work is timed.
func TestCPUVisibility(t *testing.T) {
	if os.Getenv("KAIJU_GI31_CPU") != "1" {
		t.Skip("opt-in CPU and Vulkan split comparison")
	}
	gallery, err := gi30.Gallery(os.Getenv("KAIJU_GI30_GALLERY"))
	if err != nil {
		t.Fatal(err)
	}
	old := runtime.GOMAXPROCS(4)
	defer runtime.GOMAXPROCS(old)
	t.Logf("arch=%s backend=%s layout=Wide8 workers=4 resolution=%dx%d direct raw sky=0", runtime.GOARCH, tinybvh.Backend(), cpuW, cpuH)
	room := gi29.NewScene()
	city := gi30.NewCity(32)
	for _, scene := range []string{"gallery", "room", "crowd"} {
		t.Run(scene, func(t *testing.T) {
			pose := func(k int) cpuPose {
				var p cpuPose
				p.opt.Raw = true
				phase := cpuF(k) * .04
				switch scene {
				case "gallery":
					p.faces = gallery
					p.lights, p.cam = gi30.GalleryPose(0, phase, 0)
				case "room":
					q := gi29.Start()
					q.Phase = phase
					room.Set(q)
					p.faces, p.lights = room.Triangles, room.Lights
					p.cam.Eye, p.cam.Target = q.Camera()
					p.cam.FovY = gi29.FovY
				case "crowd":
					p.faces, p.lights, p.cam = city.Frame(0, phase, 32)
					p.opt.Range, p.opt.TwoSided = 6, true
				}
				p.lights.Sky = cpuV{}
				return p
			}
			if err := cpuCompare(t, scene != "gallery", pose); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func cpuCompare(t *testing.T, moving bool, pose func(int) cpuPose) error {
	const trials = 3
	keys := [...]int{0, 32, 72, 112, 151}
	var refs [len(keys)][]uint32
	var control [trials]time.Duration
	var timer chrono.HighResolutionTimer
	frame := newCPUFrame(len(pose(0).faces))
	err := trace.Session(cpuW, cpuH, len(frame.normals), func(draw trace.Render) error {
		for trial := range trials {
			for i, k := range keys {
				p := pose(k)
				timer.Start()
				image, err := draw(p.cam, p.faces, p.lights, 1, true, p.opt)
				dt := timer.Elapsed()
				if err != nil {
					return err
				}
				if i != 0 {
					control[trial] += dt
				}
				if trial == 0 {
					refs[i] = append([]uint32(nil), image...)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	output := make([]uint32, cpuPixels)
	hybrid := frame.buf[len(frame.buf)-cpuPixels:]
	pass := offscreen.Pass{SPIRV: cpuLighting, GroupsX: cpuW / 8, GroupsY: cpuH / 8}
	return offscreen.RunMappedSequence([]offscreen.Pass{pass}, frame.buf, func(mapped []uint32, submit func() error) error {
		var scratch tinybvh.BuildScratch
		var rebuilt tinybvh.BVH
		for trial := range trials {
			var prep, visibility, cpuLight, upload, dispatch, readback, rebuild time.Duration
			var cpuMAE, splitMAE, deltaMAE float64
			var uploadBytes, queries int
			for i, k := range keys {
				p := pose(k)
				changed := moving || frame.tree == nil
				timer.Start()
				if err := frame.prepare(p, changed); err != nil {
					return err
				}
				a := timer.Elapsed()
				count := frame.workers(nil)
				b := timer.Elapsed()
				frame.workers(output)
				c := timer.Elapsed()
				sent := frame.upload(mapped, changed)
				d := timer.Elapsed()
				if err := submit(); err != nil {
					return err
				}
				e := timer.Elapsed()
				copy(hybrid, mapped[len(mapped)-cpuPixels:])
				f := timer.Elapsed()
				var build time.Duration
				if moving {
					timer.Start()
					if err := scratch.Build(&rebuilt, frame.vertices, nil, tinybvh.Options{Layout: tinybvh.Wide8}); err != nil {
						return err
					}
					build = timer.Elapsed()
				}
				fallbackErr := cpuError(refs[i], output)
				splitErr := cpuError(refs[i], hybrid)
				delta := cpuError(output, hybrid)
				if max(fallbackErr, splitErr) > 1 || delta > .05 {
					return fmt.Errorf("pose %d direct RGB code error vs E30 CPU=%.5f split=%.5f, split vs CPU=%.5f", k, fallbackErr, splitErr, delta)
				}
				if i == 0 {
					if trial == 0 {
						treeBytes := frame.tree.StorageBytes() + (len(frame.vertices)+len(frame.normals))*int(unsafe.Sizeof(cpuV{}))
						t.Logf("triangles=%d cold_prepare_us=%.2f tree_vertices_normals_B=%d host_words_B=%d mapped_B=%d cold_upload_B=%d",
							len(p.faces), float64(a)/1e3, treeBytes, 4*len(frame.buf), 4*len(mapped), sent)
					}
					continue
				}
				prep += a
				visibility += b - a
				cpuLight += c - b
				upload += d - c
				dispatch += e - d
				readback += f - e
				rebuild += build
				uploadBytes += sent
				queries += count
				cpuMAE += fallbackErr
				splitMAE += splitErr
				deltaMAE += delta
			}
			const n = len(keys) - 1
			us := func(d time.Duration) float64 { return float64(d) / (float64(n) * 1e3) }
			t.Logf("trial=%d n=%d primary=%d shadow=%d upload_B=%d readback_B=%d prep_refit_us=%.2f rebuild_only_us=%.2f visibility_us=%.2f cpu_light_us=%.2f pack_upload_us=%.2f gpu_light_wait_us=%.2f copy_us=%.2f cpu_total_us=%.2f split_total_us=%.2f e30_us=%.2f cpu_mae=%.6f split_mae=%.6f cpu_split_mae=%.6f",
				trial+1, n, cpuPixels, queries/n, uploadBytes/n, cpuPixels*4, us(prep), us(rebuild), us(visibility), us(cpuLight), us(upload), us(dispatch), us(readback), us(prep+visibility+cpuLight), us(prep+visibility+upload+dispatch+readback), us(control[trial]), cpuMAE/float64(n), splitMAE/float64(n), deltaMAE/float64(n))
		}
		return nil
	})
}
