// Package trace evaluates three diffuse orders directly at visible samples.
// It uses portable Vulkan compute, without hardware ray tracing extensions.
package trace

import (
	_ "embed"
	"errors"
	"math"
	"slices"
	"time"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gi/raster"
	"kaijuengine.com/rendering/offscreen"
)

//go:generate glslc -O --target-env=vulkan1.1 path.comp -o path.spv
//go:generate glslc -O --target-env=vulkan1.1 resolve.comp -o resolve.spv
//go:embed path.spv
var path []byte

//go:embed resolve.spv
var resolve []byte

//go:generate glslc -O --target-env=vulkan1.1 primary.comp -o primary.spv
//go:generate glslc -O --target-env=vulkan1.1 diffuse.comp -o diffuse.spv
//go:generate glslc -O --target-env=vulkan1.1 filtered.comp -o filtered.spv
//go:embed primary.spv
var primary []byte

//go:embed diffuse.spv
var diffuse []byte

//go:embed filtered.spv
var filtered []byte

type vec = matrix.Vec3
type Draw func(raster.Camera, []gi.Triangle, gi.Lighting, int, bool) ([]uint32, error)
type Options struct {
	TwoSided bool
	// Range is the outer radius of a smooth point light cutoff. Zero is unlimited.
	Range matrix.Float
	Raw   bool
}
type Render func(raster.Camera, []gi.Triangle, gi.Lighting, int, bool, Options) ([]uint32, error)

const header = 240
const stride = 15
const pixel = 10

func size(w, h, n int) int {
	if w < 1 || h < 1 || w > 2048 || h > 2048 || n < 1 || n > 65536 {
		return 0
	}
	words := header + (16+stride)*n + (pixel+1)*w*h
	if words > 1<<25 {
		return 0
	}
	return words
}

// Bytes includes mapped and host buffers, triangle snapshot and build scratch.
func Bytes(w, h, n int) int {
	words := size(w, h, n)
	if words == 0 {
		return 0
	}
	return words*8 + n*int(unsafe.Sizeof(gi.Triangle{})+unsafe.Sizeof(item{})+unsafe.Sizeof(vec{})) + 32*int(unsafe.Sizeof(gi.Light{}))
}
func Run(w, h, n int, run func(Draw) error) error {
	if run == nil {
		return errors.New("trace: nil callback")
	}
	return Session(w, h, n, func(render Render) error {
		return run(func(c raster.Camera, t []gi.Triangle, l gi.Lighting, m int, r bool) ([]uint32, error) {
			return render(c, t, l, m, r, Options{})
		})
	})
}
func bits(x matrix.Float) uint32 { return math.Float32bits(float32(x)) }
func store(dst []uint32, v vec)  { dst[0], dst[1], dst[2] = bits(v[0]), bits(v[1]), bits(v[2]) }
func valid(v vec, min, max matrix.Float) bool {
	for _, x := range v {
		if !(x >= min && x <= max) {
			return false
		}
	}
	return true
}
func position(v vec) bool { return valid(v, -1e5, 1e5) }
func energy(v vec) bool   { return valid(v, 0, 1e10) }

// Session lends the renderer to a serial callback. Copy returned pixels before
// drawing the next pose. The buffer expires when the callback returns.
func Session(w, h, n int, run func(Render) error) error {
	return execute(w, h, n, Policy{}, run)
}

// Policy selects opt-in storage and sampling for the hardware comparison.
// Sparse requires Split. Report is optional and runs synchronously on submission.
type Policy struct {
	Info                          *offscreen.ResidentInfo
	Resident, Split, Sparse, RGBA bool
	Report                        func(Cost)
}
type Cost struct {
	Upload, Readback, Nodes int
	Prepare, Dispatch, Copy time.Duration
}

// Execute runs a configured trace session. A failure to open the resident
// backend can fall back before the caller receives the draw function.
func Execute(w, h, n int, policy Policy, run func(Render) error) error {
	if policy.Sparse && !policy.Split {
		return errors.New("trace: sparse requires split")
	}
	if !policy.Resident {
		return execute(w, h, n, policy, run)
	}
	entered := false
	if run == nil {
		return errors.New("trace: no driver")
	}
	err := execute(w, h, n, policy, func(draw Render) error { entered = true; return run(draw) })
	if err == nil || entered {
		return err
	}
	if policy.Info != nil {
		policy.Info.Fallback = true
	}
	policy.Resident = false
	return execute(w, h, n, policy, run)
}

func execute(w, h, n int, policy Policy, run func(Render) error) error {
	words := size(w, h, n)
	if words == 0 || run == nil {
		return errors.New("trace: invalid configuration")
	}
	if policy.Split {
		words += w * h
		if words > 1<<25 {
			return errors.New("trace: split storage exceeds cap")
		}
	}
	data := make([]uint32, words)
	history := header + (16+stride)*n
	pixels := words - w*h
	copy(data, []uint32{uint32(w), uint32(h), uint32(header + 16*n), uint32(history), uint32(pixels)})
	groupsX, groupsY := uint32((w+7)/8), uint32((h+7)/8)
	passes := []offscreen.Pass{{SPIRV: path, GroupsX: groupsX, GroupsY: groupsY}, {SPIRV: resolve, GroupsX: groupsX, GroupsY: groupsY}}
	if policy.Split {
		x, y := groupsX, groupsY
		if policy.Sparse {
			x = (x + 1) / 2
			y = (y + 1) / 2
			data[33] = 1
		}
		passes = []offscreen.Pass{{SPIRV: primary, GroupsX: groupsX, GroupsY: groupsY}, {SPIRV: diffuse, GroupsX: x, GroupsY: y}, {SPIRV: filtered, GroupsX: groupsX, GroupsY: groupsY}}
	}
	if policy.RGBA && policy.Split {
		data[34] = 1
	}
	replay := func(mapped []uint32, submit func(int) error) error {
		defer func() { mapped = nil }()
		var camera raster.Camera
		var prev Options
		var mode, frame int
		tris := make([]gi.Triangle, 0, n)
		lights := gi.Lighting{Points: make([]gi.Light, 0, 32), Emission: make([]vec, 0, n)}
		b := builder{items: make([]item, 0, n), nodes: data[header : header+16*n], faces: data[header+16*n : history]}
		return run(func(cam raster.Camera, t []gi.Triangle, l gi.Lighting, m int, reset bool, opt Options) ([]uint32, error) {
			var timer chrono.HighResolutionTimer
			if policy.Report != nil {
				timer.Start()
			}
			upload := header
			if mapped == nil || len(t) == 0 || len(t) > n || len(l.Points) > 32 || len(l.Emission) != 0 && len(l.Emission) != len(t) || m < 0 || m > 2 || !(opt.Range >= 0 && opt.Range <= 1e5) || !energy(l.Sky) || !energy(l.Sun) || !position(l.SunDirection) || l.Sun != (vec{}) && l.SunDirection.LengthSquared() < 1e-10 {
				return nil, errors.New("trace: invalid frame")
			}
			f := cam.Target.Subtract(cam.Eye)
			r := f.Cross(vec{0, 1, 0})
			if !position(cam.Eye) || !position(cam.Target) || !(cam.FovY > 1 && cam.FovY < 179) || f.LengthSquared() < 1e-10 || r.LengthSquared() < 1e-10 {
				return nil, errors.New("trace: invalid camera")
			}
			for _, p := range l.Points {
				if !position(p.Position) || !energy(p.Power) {
					return nil, errors.New("trace: invalid lamp")
				}
			}
			geometry := !slices.Equal(t, tris) || !slices.Equal(l.Emission, lights.Emission)
			if geometry {
				for _, tri := range t {
					if !valid(tri.Albedo, 0, 1) || !position(tri.P[0]) || !position(tri.P[1]) || !position(tri.P[2]) {
						return nil, errors.New("trace: invalid surface")
					}
				}
				for _, v := range l.Emission {
					if !energy(v) {
						return nil, errors.New("trace: invalid emission")
					}
				}
				tris = append(tris[:0], t...)
				lights.Emission = append(lights.Emission[:0], l.Emission...)
				b.build(t, l.Emission)
				data[5] = uint32(b.count)
				copy(mapped[header:], b.nodes[:8*b.count])
				// Place the active triangles directly behind the occupied nodes.
				// No per-edit copy of the gallery capacity for a small scene.
				start := header + 8*b.count
				data[2] = uint32(start)
				upload = start + stride*len(b.items)
				copy(mapped[start:upload], b.faces[:stride*len(b.items)])
			}
			if geometry || reset || cam != camera || m != mode || opt != prev || l.Sun != lights.Sun || l.Sky != lights.Sky || l.SunDirection != lights.SunDirection || !slices.Equal(lights.Points, l.Points) {
				frame = 0
				lights.Points = append(lights.Points[:0], l.Points...)
				lights.Sun, lights.Sky, lights.SunDirection = l.Sun, l.Sky, l.SunDirection
				camera, mode, prev = cam, m, opt
			}
			if frame == 64 {
				return data[pixels:], nil
			}
			f, r = f.Normal(), r.Normal()
			step := 2 * matrix.Tan(matrix.Deg2Rad(cam.FovY)*.5) / matrix.Float(h)
			data[6], data[7], data[8], data[9] = uint32(frame), uint32(mode), uint32(len(l.Points)), bits(opt.Range)
			data[10], data[11] = 0, 0
			if opt.TwoSided {
				data[10] = 1
			}
			if opt.Raw {
				data[11] = 1
			}
			store(data[12:], cam.Eye)
			store(data[15:], f)
			store(data[18:], r.Scale(step))
			store(data[21:], f.Cross(r).Scale(step))
			store(data[24:], l.Sky)
			store(data[27:], l.Sun)
			if l.Sun != (vec{}) {
				store(data[30:], l.SunDirection.Normal())
			} else {
				clear(data[30:33])
			}
			for i, p := range l.Points {
				store(data[36+i*6:], p.Position)
				store(data[39+i*6:], p.Power)
			}
			copy(mapped[:header], data[:header])
			var prep, dispatch time.Duration
			if policy.Report != nil {
				prep = timer.Elapsed()
			}
			if err := submit(upload); err != nil {
				// Device state is uncertain. Reject retries with cached snapshots.
				mapped = nil
				return nil, err
			}
			if policy.Report != nil {
				dispatch = timer.Elapsed() - prep
			}
			copy(data[pixels:], mapped[pixels:])
			if policy.RGBA && !policy.Split {
				for i, v := range data[pixels:] {
					data[pixels+i] = v&0xff00ff00 | v<<16&0xff0000 | v>>16&255
				}
			}
			if policy.Report != nil {
				policy.Report(Cost{4 * upload, 4 * w * h, b.count, prep, dispatch, timer.Elapsed() - prep - dispatch})
			}
			frame++
			return data[pixels:], nil
		})
	}
	if policy.Resident {
		return offscreen.RunResidentSequenceInfo(passes, data, replay, pixels, policy.Info)
	}
	return offscreen.RunMappedSequence(passes, data, func(m []uint32, submit func() error) error { return replay(m, func(int) error { return submit() }) })
}

// Preorder with an escape index per subtree. A miss jumps directly to the
// next sibling, so traversal needs no per-thread stack or depth truncation.
type item struct {
	center vec
	id     int
}
type builder struct {
	items        []item
	nodes, faces []uint32
	count        int
}

func (b *builder) build(t []gi.Triangle, e []vec) {
	b.count = 0
	b.items = b.items[:0]
	for i, v := range t {
		a, c, d := v.P[0], v.P[1], v.P[2]
		if c.Subtract(a).Cross(d.Subtract(a)).LengthSquared() < 1e-20 {
			continue
		}
		b.items = append(b.items, item{a.Add(c).Add(d).Scale(1.0 / 3), i})
	}
	if len(b.items) > 0 {
		b.split(t, 0, len(b.items), 0)
	}
	for i, it := range b.items {
		v := t[it.id]
		dst := b.faces[i*stride:]
		store(dst, v.P[0])
		store(dst[3:], v.P[1].Subtract(v.P[0]))
		store(dst[6:], v.P[2].Subtract(v.P[0]))
		store(dst[9:], v.Albedo)
		if len(e) > 0 {
			store(dst[12:], e[it.id])
		} else {
			clear(dst[12:15])
		}
	}
}
func (b *builder) split(t []gi.Triangle, start, end, depth int) {
	idx := b.count
	b.count++
	node := b.nodes[idx*8:]
	lo := b.items[start].center
	hi, cmin, cmax := lo, lo, lo
	for _, it := range b.items[start:end] {
		cmin = matrix.Vec3Min(cmin, it.center)
		cmax = matrix.Vec3Max(cmax, it.center)
		for _, p := range t[it.id].P {
			lo = matrix.Vec3Min(lo, p)
			hi = matrix.Vec3Max(hi, p)
		}
	}
	store(node, lo)
	store(node[3:], hi)
	node[6] = 0
	if end-start <= 4 {
		node[6] = uint32(start<<3 | (end - start))
	} else {
		span := cmax.Subtract(cmin)
		axis := 0
		if span[1] > span[axis] {
			axis = 1
		}
		if span[2] > span[axis] {
			axis = 2
		}
		mid := (cmin[axis] + cmax[axis]) * .5
		cut := start
		for i := start; i < end; i++ {
			if b.items[i].center[axis] < mid {
				b.items[i], b.items[cut] = b.items[cut], b.items[i]
				cut++
			}
		}
		if cut == start || cut == end || depth >= 32 {
			cut = (start + end) / 2
		}
		b.split(t, start, cut, depth+1)
		b.split(t, cut, end, depth+1)
	}
	node[7] = uint32(b.count)
}
