// Copyright (c) 2015-present Brent Farris. MIT License.

// Package raster renders world-space GI samples with Kaiju's standalone
// Vulkan renderer. No native window, graphics swapchain or CGO is required.
package raster

import (
	_ "embed"
	"errors"
	"math"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/offscreen"
)

//go:generate glslc --target-env=vulkan1.1 -O raster.comp -o raster.spv
//go:embed raster.spv
var shader []byte

// Camera uses a vertical field of view in degrees, with +Y up.
type Camera struct {
	Eye, Target matrix.Vec3
	FovY        matrix.Float
}

const tile = 16
const header = 10

// One buffer shared with raster.comp. Masks store one bit per face in
// each 16x16 tile. No triangle list truncation or per-frame allocation.
type layout struct {
	w, h, n, maskWords, tilesX int
	planes, light, pixels, end int
}

func plan(faces, n, w, h int) (layout, error) {
	if faces < 1 || faces > 65536 || n < 1 || n > 512 || w < 1 || h < 1 || w > 8192 || h > 8192 {
		return layout{}, errors.New("GI raster: unsupported dimensions")
	}
	a := layout{w: w, h: h, n: n, maskWords: (faces + 31) / 32, tilesX: (w + tile - 1) / tile}
	a.planes = header + a.maskWords*a.tilesX*((h+tile-1)/tile)
	a.light = a.planes + 9*faces
	length := int64(a.light) + int64(faces)*int64(gi.Stride(n))*3 + int64(w*h)
	if length > 128<<18 { // 128 MiB in 32-bit words
		return layout{}, errors.New("GI raster: storage exceeds 128 MiB")
	}
	a.end = int(length)
	a.pixels = a.end - w*h
	return a, nil
}

// Bytes returns the host staging and mapped Vulkan storage bytes together,
// excluding driver alignment, code and caller-owned inputs. Zero means invalid.
func Bytes(faceCount, n, width, height int) int {
	a, _ := plan(faceCount, n, width, height)
	return a.end * 8
}

// Run owns one synchronous Vulkan compute session. Use draw only on the
// calling goroutine during run. Its top-down 0xFFRRGGBB pixels are reused
// on the next draw. Supply gi.Stride(n) samples per triangle in face order.
// Modes 0, 1 and 2 select combined, direct and indirect outgoing radiance.
// Geometry must remain unchanged for the session.
func Run(tris []gi.Triangle, n, width, height int, run func(draw func(Camera, []gi.Sample, int) ([]uint32, error)) error) error {
	if run == nil {
		return errors.New("GI raster: missing callback")
	}
	return runFrames(tris, n, width, height, false, func(draw func(Camera, []gi.Triangle, []gi.Sample, int) ([]uint32, error)) error {
		return run(func(cam Camera, samples []gi.Sample, mode int) ([]uint32, error) {
			return draw(cam, tris, samples, mode)
		})
	})
}

// DynamicBytes includes a snapshot of positions for identifying camera-
// independent changes, in addition to the static staging and mapped buffers.
func DynamicBytes(faceCount, n, width, height int) int {
	total := Bytes(faceCount, n, width, height)
	if total == 0 {
		return 0
	}
	return total + faceCount*int(unsafe.Sizeof([3]matrix.Vec3{}))
}

// RunDynamic binds a fixed number of mutable slots. Supply the current
// triangle snapshot and lighting together at each draw. A zeroed position
// triple disables that face, preserving the lattice address of every other
// face. The same slice may be edited in place between synchronous draws.
// Camera, output ownership and lifetime rules are the same as for Run.
func RunDynamic(tris []gi.Triangle, n, width, height int, run func(draw func(Camera, []gi.Triangle, []gi.Sample, int) ([]uint32, error)) error) error {
	return runFrames(tris, n, width, height, true, run)
}

func validPositions(tris []gi.Triangle) bool {
	for i := range tris {
		for _, p := range tris[i].P {
			if !inRange(p) {
				return false
			}
		}
	}
	return true
}

func runFrames(tris []gi.Triangle, n, width, height int, dynamic bool, run func(draw func(Camera, []gi.Triangle, []gi.Sample, int) ([]uint32, error)) error) error {
	a, err := plan(len(tris), n, width, height)
	if err != nil {
		return err
	}
	if run == nil {
		return errors.New("GI raster: missing callback")
	}
	if !validPositions(tris) {
		return errors.New("GI raster: invalid geometry")
	}
	var positions [][3]matrix.Vec3
	if dynamic {
		positions = make([][3]matrix.Vec3, len(tris))
	}
	count := len(tris)
	data := make([]uint32, a.end)
	copy(data, []uint32{uint32(width), uint32(height), uint32(n), uint32(gi.Stride(n)), uint32(a.maskWords), uint32(a.tilesX), uint32(a.planes), uint32(a.light), uint32(a.pixels)})
	pass := offscreen.Pass{SPIRV: shader, GroupsX: uint32((width + 7) / 8), GroupsY: uint32((height + 7) / 8)}
	return offscreen.RunMappedSequence([]offscreen.Pass{pass}, data, func(mapped []uint32, submit func() error) error {
		var previous Camera
		defer func() { mapped = nil }()
		return run(func(cam Camera, tris []gi.Triangle, samples []gi.Sample, mode int) ([]uint32, error) {
			if mapped == nil || len(tris) != count || mode < 0 || mode > 2 || len(samples) != len(tris)*gi.Stride(n) {
				return nil, errors.New("GI raster: invalid draw")
			}
			refresh := cam != previous || previous.FovY == 0
			for i, p := range positions {
				if p != tris[i].P {
					refresh = true
					break
				}
			}
			if refresh {
				if dynamic && !validPositions(tris) {
					return nil, errors.New("GI raster: invalid geometry")
				}
				if err := a.project(data, tris, cam); err != nil {
					return nil, err
				}
				copy(mapped[:a.light], data[:a.light])
				previous = cam
				for i := range positions {
					positions[i] = tris[i].P
				}
			}
			// Select the linear signal before upload. All three modes use
			// the same interpolation and exposure on the GPU.
			for i, s := range samples {
				c := s.Direct
				if mode == 0 {
					c = c.Add(s.Indirect)
				} else if mode == 2 {
					c = s.Indirect
				}
				for j, v := range c {
					if !(v >= 0 && v <= 1e30) {
						return nil, errors.New("GI raster: invalid radiance")
					}
					data[a.light+3*i+j] = bits(v)
				}
			}
			copy(mapped[a.light:a.pixels], data[a.light:a.pixels])
			if err := submit(); err != nil {
				return nil, err
			}
			copy(data[a.pixels:], mapped[a.pixels:])
			return data[a.pixels:], nil
		})
	})
}

func bits(v matrix.Float) uint32 { return math.Float32bits(float32(v)) }
func inRange(v matrix.Vec3) bool {
	for _, x := range v {
		if !(x >= -1e7 && x <= 1e7) {
			return false
		}
	}
	return true
}

func (a layout) project(data []uint32, tris []gi.Triangle, cam Camera) error {
	if !inRange(cam.Eye) || !inRange(cam.Target) || !(cam.FovY > 0.1 && cam.FovY < 179.9) {
		return errors.New("GI raster: invalid camera")
	}
	forward := cam.Target.Subtract(cam.Eye)
	if forward.LengthSquared() < 1e-12 {
		return errors.New("GI raster: zero view direction")
	}
	forward = forward.Normal()
	right := forward.Cross(matrix.Vec3{0, 1, 0})
	if right.LengthSquared() < 1e-12 {
		return errors.New("GI raster: view parallel to up")
	}
	right = right.Normal()
	down := forward.Cross(right)
	focal := matrix.Float(a.h) / 2 / matrix.Tan(matrix.Deg2Rad(cam.FovY/2))
	data[9] = bits(focal)
	clear(data[header:a.planes])
	for id, t := range tris {
		if t.P == ([3]matrix.Vec3{}) {
			continue
		}
		var p [3]matrix.Vec3
		for i, v := range t.P {
			v = v.Subtract(cam.Eye)
			p[i] = matrix.Vec3{v.Dot(right), v.Dot(down), v.Dot(forward)}
		}
		if max(p[0][2], p[1][2], p[2][2]) <= 0 {
			continue
		}
		// Inverse of the matrix of camera-relative vertices. Multiplying
		// by the pixel ray yields barycentrics divided by forward depth.
		c := p[1].Cross(p[2])
		det := p[0].Dot(c)
		if det >= -1e-12 {
			continue
		} // degenerate or back-facing
		for i, v := range [3]matrix.Vec3{c, p[2].Cross(p[0]), p[0].Cross(p[1])} {
			for j, x := range v {
				data[a.planes+9*id+i*3+j] = bits(x / det)
			}
		}

		// Faces crossing the eye plane have potentially unbounded
		// projections. Bin them conservatively and test per pixel.
		x0, y0, x1, y1 := 0, 0, a.w-1, a.h-1
		if min(p[0][2], p[1][2], p[2][2]) > 1e-5 {
			x0, y0, x1, y1 = a.w, a.h, -1, -1
			for _, v := range p {
				x := matrix.Float(a.w)/2 + focal*v[0]/v[2]
				y := matrix.Float(a.h)/2 + focal*v[1]/v[2]
				ix := int(min(matrix.Float(a.w), max(-1, x)))
				iy := int(min(matrix.Float(a.h), max(-1, y)))
				x0, y0, x1, y1 = min(x0, ix), min(y0, iy), max(x1, ix), max(y1, iy)
			}
			if x1 < 0 || y1 < 0 || x0 >= a.w || y0 >= a.h {
				continue
			}
			x0, y0, x1, y1 = max(x0, 0), max(y0, 0), min(x1, a.w-1), min(y1, a.h-1)
		}
		for y := y0 / tile; y <= y1/tile; y++ {
			for x := x0 / tile; x <= x1/tile; x++ {
				data[header+(y*a.tilesX+x)*a.maskWords+id/32] |= 1 << uint(id%32)
			}
		}
	}
	return nil
}
