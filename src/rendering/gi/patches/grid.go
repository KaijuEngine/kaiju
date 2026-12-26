// Copyright (c) 2015-present Brent Farris. MIT License.

// Package patches packs a world-aligned surface grid and a software ray scene
// into a single Vulkan storage buffer. The GPU owns the temporal history.
package patches

import (
	_ "embed"
	"errors"
	"math"
	"time"

	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/chrono"
	"kaijuengine.com/tinybvh"
)

//go:generate glslc -O --target-env=vulkan1.0 bounce.comp -o bounce.spv
//go:embed bounce.spv
var Shader []byte

//go:generate glslc -O -DPATCH_PREFETCH --target-env=vulkan1.0 bounce.comp -o bounce_mobile.spv
//go:embed bounce_mobile.spv
var MobileShader []byte

//go:generate glslc -O -DPATCH_PREFETCH -DPATCH_PAIR --target-env=vulkan1.0 bounce.comp -o bounce_pair.spv
//go:embed bounce_pair.spv
var PairShader []byte

//go:generate glslc -O -DPATCH_FEEDBACK --target-env=vulkan1.0 bounce.comp -o feedback.spv
//go:embed feedback.spv
var FeedbackShader []byte

//go:generate glslc -O -DPATCH_QUERY --target-env=vulkan1.2 bounce.comp -o query.spv
//go:embed query.spv
var QueryShader []byte

//go:generate glslc -O -DPATCH_QUERY -DPATCH_FEEDBACK --target-env=vulkan1.2 bounce.comp -o query_feedback.spv
//go:embed query_feedback.spv
var QueryFeedbackShader []byte

//go:generate glslc -O -DPATCH_QUERY -DPATCH_FEEDBACK -DPATCH_SITE --target-env=vulkan1.2 bounce.comp -o query_site.spv
//go:embed query_site.spv
var QuerySiteShader []byte

//go:generate glslc -O -DPATCH_QUERY -DPATCH_FEEDBACK -DPATCH_SITE -DPATCH_PARALLEL --target-env=vulkan1.2 bounce.comp -o query_parallel.spv
//go:embed query_parallel.spv
var QueryParallelShader []byte

type Face struct {
	Points            [3]matrix.Vec3
	Diffuse, Emission matrix.Vec3
}

type Grid struct {
	triangles int
	Words     []uint32
	BuildTime time.Duration
	BVHBytes  int
}

const (
	Tag        = 0x53475031
	planeWords = 10
	patchWords = 10
	nodeWords  = 9
	maxCells   = 1 << 20
)

func bits(v matrix.Float) uint32 { return math.Float32bits(float32(v)) }

func put(dst []uint32, v matrix.Vec3) {
	dst[0], dst[1], dst[2] = bits(v[0]), bits(v[1]), bits(v[2])
}

// Each grid layer covers one oriented plane. Project onto its two most
// orthogonal world axes, preserving separate layers across thin partitions.
type plane struct {
	normal matrix.Vec3
	offset matrix.Float
}
type layer struct {
	plane
	u, v   int
	lo, hi [2]int
	faces  []int
}

func project(faces []Face, step matrix.Float) ([]layer, error) {
	ids := make(map[plane]int)
	var layers []layer
	for i, f := range faces {
		a, b, c := f.Points[0], f.Points[1], f.Points[2]
		n := b.Subtract(a).Cross(c.Subtract(a))
		if !(n.LengthSquared() > 0) || n.IsInf(0) {
			return nil, errors.New("patch grid: invalid triangle")
		}
		n = n.Normal()
		key := plane{n, n.Dot(a)}
		id, ok := ids[key]
		if !ok {
			axis := 0
			for j := 1; j < 3; j++ {
				if matrix.Abs(n[j]) > matrix.Abs(n[axis]) {
					axis = j
				}
			}
			id = len(layers)
			ids[key] = id
			layers = append(layers, layer{plane: key, u: (axis + 1) % 3, v: (axis + 2) % 3,
				lo: [2]int{maxCells, maxCells}, hi: [2]int{-maxCells, -maxCells}})
		}
		l := &layers[id]
		l.faces = append(l.faces, i)
		for _, p := range f.Points {
			for j, k := range [2]int{l.u, l.v} {
				x := p[k] / step
				if !(matrix.Abs(x) < maxCells) {
					return nil, errors.New("patch grid: coordinate out of range")
				}
				l.lo[j] = min(l.lo[j], int(matrix.Floor(x)))
				l.hi[j] = max(l.hi[j], int(matrix.Ceil(x)))
			}
		}
	}
	return layers, nil
}

// Clip against the four boundaries of a projected cell. The mean of the
// convex result is a valid surface point even for partially covered cells.
func clipped(points [3]matrix.Vec3, u, v int, x, y, step matrix.Float) (matrix.Vec3, bool) {
	var a, b [8]matrix.Vec3
	copy(a[:], points[:])
	n := 3
	for j, axis := range [4]int{u, u, v, v} {
		edge := [4]matrix.Float{x, x + step, y, y + step}[j]
		sign := matrix.Float(1 - 2*(j%2))
		m := 0
		last := a[n-1]
		for _, p := range a[:n] {
			d, e := (last[axis]-edge)*sign, (p[axis]-edge)*sign
			if (d < 0 && e > 0) || (d > 0 && e < 0) {
				b[m] = last.Add(p.Subtract(last).Scale(d / (d - e)))
				m++
			}
			if e >= 0 {
				b[m] = p
				m++
			}
			last = p
		}
		if m < 3 {
			return matrix.Vec3{}, false
		}
		a, b = b, a
		n = m
	}
	var sum matrix.Vec3
	for _, p := range a[:n] {
		sum = sum.Add(p)
	}
	return sum.Scale(1 / matrix.Float(n)), true
}

// New builds tinybvh at runtime. Words 4..15 are intentionally zero so a
// pre-patch spatial reader finds an empty first cell. All offsets are words.
func New(faces []Face, step matrix.Float, samples int, mode uint32) (Grid, error) {
	if len(faces) == 0 || len(faces) > 4096 {
		return Grid{}, errors.New("patch grid: invalid face count")
	}
	points := make([]matrix.Vec3, 0, len(faces)*3)
	for _, f := range faces {
		points = append(points, f.Points[:]...)
	}
	var clock chrono.HighResolutionTimer
	clock.Start()
	mesh, err := tinybvh.New(points, nil, tinybvh.Options{})
	if err != nil {
		return Grid{}, err
	}
	var scene Scene
	if _, err = scene.Update([]tinybvh.Instance{{BLAS: mesh, Transform: matrix.Mat4Identity()}}); err != nil {
		return Grid{}, err
	}
	elapsed := clock.Elapsed()
	grid, err := scene.Grid(faces, step, samples, mode)
	grid.BuildTime = elapsed
	return grid, err
}

// Grid emits world-space triangles and shaded sites in instance order.
// Only changes to placement, geometry or material require new sites.
func (s *Scene) Grid(faces []Face, step matrix.Float, samples int, mode uint32) (Grid, error) {
	var out Grid
	if len(faces) == 0 || len(faces) > 4096 || !(step >= .001 && step <= 1000) || samples < 1 || samples > 256 {
		return out, errors.New("patch grid: invalid scene, patch size or sample count")
	}
	for _, f := range faces {
		for k, d := range f.Diffuse {
			if !(d >= 0 && d <= 1 && f.Emission[k] >= 0 && f.Emission[k] <= 65504) {
				return out, errors.New("patch grid: invalid material")
			}
		}
	}
	layers, err := project(faces, step)
	if err != nil {
		return out, err
	}
	w, err := s.pack(len(faces))
	if err != nil {
		return out, err
	}
	triangles := len(w)
	out.BVHBytes = (triangles - int(w[16])) * 4
	planes := triangles + 18*len(faces)
	w = append(w, make([]uint32, 18*len(faces)+planeWords*len(layers))...)
	w[0], w[2], w[3] = mode, Tag, uint32(len(layers))
	w[20], w[21], w[22] = bits(step), uint32(samples), uint32(planes)
	var sites []uint32
	cells := 0
	for i, l := range layers {
		width, height := l.hi[0]-l.lo[0], l.hi[1]-l.lo[1]
		if width <= 0 || height <= 0 || width > (maxCells-cells)/height {
			return out, errors.New("patch grid: cell capacity exceeded")
		}
		cells += width * height
		at := planes + i*planeWords
		put(w[at:], l.normal)
		w[at+3], w[at+4] = bits(l.offset), uint32(l.u)
		w[at+5], w[at+6] = uint32(l.lo[0]), uint32(l.lo[1])
		w[at+7], w[at+8], w[at+9] = uint32(width), uint32(height), uint32(len(w))
		base := len(w)
		w = append(w, make([]uint32, width*height)...)
		for _, id := range l.faces {
			f := faces[id]
			a := triangles + 18*id
			p := f.Points[0]
			put(w[a:], p)
			put(w[a+3:], f.Points[1].Subtract(p))
			put(w[a+6:], f.Points[2].Subtract(p))
			put(w[a+9:], l.normal)
			put(w[a+12:], f.Diffuse)
			put(w[a+15:], f.Emission)
			for y := l.lo[1]; y < l.hi[1]; y++ {
				for x := l.lo[0]; x < l.hi[0]; x++ {
					cell := base + (y-l.lo[1])*width + x - l.lo[0]
					if w[cell] != 0 {
						continue
					}
					q, ok := clipped(f.Points, l.u, l.v, matrix.Float(x)*step, matrix.Float(y)*step, step)
					if !ok {
						continue
					}
					n := len(sites)
					sites = append(sites, make([]uint32, patchWords)...)
					put(sites[n:], q)
					put(sites[n+3:], l.normal)
					w[cell] = uint32(n/patchWords + 1)
				}
			}
		}
	}
	if len(sites) == 0 {
		return out, errors.New("patch grid: no covered cells")
	}
	w[1], w[19] = uint32(len(sites)/patchWords), uint32(len(w))
	out.triangles = len(faces)
	out.Words = append(w, sites...)
	return out, nil
}

func Sun(direction, radiance matrix.Vec3) [8]uint32 {
	var push [8]uint32
	put(push[:], direction)
	put(push[4:], radiance)
	return push
}
