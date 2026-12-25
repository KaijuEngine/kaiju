//go:build surfacegi

// Copyright (c) 2015-present Brent Farris. MIT License.
package firsthit

import (
	_ "embed"
	"errors"
	"math"
	"math/bits"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi/incident"
)

//go:generate glslc --target-env=vulkan1.1 -O -I ../../../editor/editor_embedded_content/editor_content/renderer/src -o runtime_hit.spv runtime_hit.comp
//go:generate spirv-val --target-env vulkan1.1 runtime_hit.spv

//go:generate glslc --target-env=vulkan1.1 -O -DBALANCE -I ../../../editor/editor_embedded_content/editor_content/renderer/src -o balance.spv runtime_hit.comp
//go:generate spirv-val --target-env vulkan1.1 balance.spv

//go:generate glslc --target-env=vulkan1.1 -O -DBALANCE -DCUBATURE -I ../../../editor/editor_embedded_content/editor_content/renderer/src -o cubature.spv runtime_hit.comp
//go:generate spirv-val --target-env vulkan1.1 cubature.spv

//go:embed cubature.spv
var CubatureShader []byte

const CubatureDonors = 256 * 24

//go:generate glslc --target-env=vulkan1.1 -O -DBALANCE -DCUBATURE -DPOOL -I ../../../editor/editor_embedded_content/editor_content/renderer/src -o pool.spv runtime_hit.comp
//go:generate spirv-val --target-env vulkan1.1 pool.spv

//go:embed pool.spv
var PoolShader []byte

//go:generate glslc --target-env=vulkan1.1 -O -DBALANCE -DCUBATURE -DPOOL -DFLEXIBLE -I ../../../editor/editor_embedded_content/editor_content/renderer/src -o flexible.spv runtime_hit.comp
//go:generate spirv-val --target-env vulkan1.1 flexible.spv

//go:embed flexible.spv
var FlexibleShader []byte

const FlexibleRows = 48000

//go:embed balance.spv
var BalanceShader []byte

const BalanceDonors = 64 * 31

//go:embed runtime_hit.spv
var RuntimeHitShader []byte

// RuntimeHitLanes is the number of persistent visibility slots per tap.
// Misses own a slot, keep their weight and produce zero radiance.
const RuntimeHitLanes = 32

// PackRuntimeHits reserves the hit cache alongside its original geometry.
// Field 7 starts with four words per receiver, then six per actual ray
// (face+1 or miss, barycentrics, current RGB), then level-zero materials.
// Header 11 supplies the material offset relative to field 7. State zero
// forces a trace even after discard/replacement of a prior allocation.
func PackRuntimeHits(faces []incident.Triangle, materials []MaterialFace, receivers []Query, taps []uint32, width, height int, allocate func(int) []uint32) error {
	return packRuntimeHits(faces, materials, receivers, taps, width, height, allocate, 0, 40000)
}

// PackBalance reserves a 31-bit visibility mask per lane and a compact
// angular cache. Both distributions refer to the same area density table.
func PackBalance(faces []incident.Triangle, materials []MaterialFace, receivers []Query, taps []uint32, width, height int, allocate func(int) []uint32) error {
	return packRuntimeHits(faces, materials, receivers, taps, width, height, allocate, BalanceDonors, 40000)
}

// PackCubature retains the same 64 visibility words per tap. Each
// nonempty entry identifies one of 256 blocks of 24 interior nodes.
func PackCubature(faces []incident.Triangle, materials []MaterialFace, receivers []Query, taps []uint32, width, height int, allocate func(int) []uint32) error {
	return packRuntimeHits(faces, materials, receivers, taps, width, height, allocate, CubatureDonors, 40000)
}

// PackFlexible trades shared mask space for additional private queries.
// Keep the original byte ceiling even when there are more than 40k rows.
func PackFlexible(faces []incident.Triangle, materials []MaterialFace, receivers []Query, taps []uint32, width, height int, allocate func(int) []uint32) error {
	return packRuntimeHits(faces, materials, receivers, taps, width, height, allocate, CubatureDonors, FlexibleRows)
}

func packRuntimeHits(faces []incident.Triangle, materials []MaterialFace, receivers []Query, taps []uint32, width, height int, allocate func(int) []uint32, count, limit int) error {
	if allocate == nil || !transferLimits(true).extent(width, height) || len(receivers) == 0 || len(receivers) > limit || len(taps) != len(receivers) || len(faces) != len(materials) {
		return errors.New("firsthit: invalid runtime cache dimensions")
	}
	layout, err := planMaterials(materials)
	if err != nil {
		return err
	}
	for _, m := range materials {
		if m.Material.Strength > deviceRadianceLimit {
			return errors.New("firsthit: runtime emission out of range")
		}
	}
	for _, q := range receivers {
		if int(q.Face) >= len(faces) || !(q.U >= 0 && q.V >= 0 && q.U+q.V <= 1) {
			return errors.New("firsthit: invalid runtime sample")
		}
	}
	at := (4 + 6*RuntimeHitLanes) * len(taps)
	if count != 0 {
		if len(faces) < 1 || len(faces) > count || count == CubatureDonors && len(faces) > CubatureDonors/3 {
			return errors.New("firsthit: unsupported balance geometry")
		}
		at = (4+3*RuntimeHitLanes+64)*min(len(taps), 40000) + len(faces)
	}
	points, data, err := allocateDeviceTransfer(faces, taps, width, height, count, RuntimeHitLanes, at+layout.size, at, allocate)
	if err != nil {
		return err
	}
	for i, q := range receivers {
		putQuery(data[i*4:], faces, q)
	}
	clear(data[4*len(taps) : at])
	if count != 0 {
		if err := balanceSamples(faces, points, data[at-len(faces):at]); err != nil {
			return err
		}
	}
	layout.fill(data[at:], materials)
	return nil
}

// Reserve a representative on every original face. Stratify the rest by
// area, using cumulative rounding so the final count is independent of
// rounding on other faces. The shader uses count/area on *both* proposals.
func balanceSamples(faces []incident.Triangle, points, density []uint32) error {
	cubature := len(points) == 15*CubatureDonors
	budget := BalanceDonors
	if cubature {
		budget = CubatureDonors / 3
	}
	var areas [CubatureDonors / 3]float64
	var total float64
	for i, f := range faces {
		a, b, c := f.P[0], f.P[1], f.P[2]
		areas[i] = float64(b.Subtract(a).Cross(c.Subtract(a)).Length()) * .5
		if !(areas[i] > 0 && areas[i] <= 1e14) {
			return errors.New("firsthit: invalid proposal area")
		}
		total += areas[i]
	}
	written, prior := 0, 0
	var sum float64
	for i, area := range areas[:len(faces)] {
		sum += area
		end := i + 1 + int(math.Round(sum/total*float64(budget-len(faces))))
		cells := end - prior
		prior = end
		count := cells
		if cubature {
			count *= 3
		}
		pdf := float32(float64(count) / area)
		if !(pdf > 0 && pdf < math.MaxFloat32) {
			return errors.New("firsthit: invalid proposal density")
		}
		density[i] = math.Float32bits(pdf)
		emit := func(q Query) {
			dst := points[15*written:][:15]
			clear(dst)
			putQuery(dst, faces, q)
			dst[4] = math.Float32bits(float32(q.U))
			dst[5] = math.Float32bits(float32(q.V))
			dst[6] = density[i]
			written++
		}
		if cubature {
			integrateCells(faces[i], uint32(i), cells, emit)
			continue
		}
		for j := range count {
			// Hammersley square to uniform triangle. Centre singletons.
			r := math.Sqrt((float64(j) + .5) / float64(count))
			v := (float64((bits.Reverse32(uint32(j))^(uint32(i)*0x9e3779b9))>>8) + .5) / (1 << 24)
			q := Query{Face: uint32(i), U: matrix.Float(r * v), V: matrix.Float(r * (1 - v))}
			if count == 1 {
				q.U, q.V = 1.0/3, 1.0/3
			}
			emit(q)
		}
	}
	return nil
}

// Split the longest physical edge in proportion to descendant count.
// Each leaf has the same area and its three symmetric nodes integrate
// quadratic variation. Shadowed nodes are still evaluated individually.
func integrateCells(face incident.Triangle, id uint32, count int, emit func(Query)) {
	integrateTriangle(face, id, count, [3]matrix.Vec2T[float64]{{0, 0}, {1, 0}, {0, 1}}, emit)
}

func integrateTriangle(face incident.Triangle, id uint32, count int, corners [3]matrix.Vec2T[float64], emit func(Query)) {
	type uv = matrix.Vec2T[float64]
	pos := func(p uv) matrix.Vec3 {
		a := face.P[0]
		return a.Add(face.P[1].Subtract(a).Scale(matrix.Float(p[0]))).Add(face.P[2].Subtract(a).Scale(matrix.Float(p[1])))
	}
	var split func([3]uv, int)
	split = func(t [3]uv, n int) {
		if n == 1 {
			for j, a := range t {
				q := a.Scale(4).Add(t[(j+1)%3]).Add(t[(j+2)%3]).Scale(1.0 / 6)
				emit(Query{Face: id, U: matrix.Float(q[0]), V: matrix.Float(q[1])})
			}
			return
		}
		axis := 0
		var longest matrix.Float
		for j, a := range t {
			if d := pos(a).Subtract(pos(t[(j+1)%3])).LengthSquared(); d > longest {
				axis, longest = j, d
			}
		}
		a, b, c := t[axis], t[(axis+1)%3], t[(axis+2)%3]
		m := a.Add(b.Subtract(a).Scale(float64(n/2) / float64(n)))
		split([3]uv{a, m, c}, n/2)
		split([3]uv{m, b, c}, n-n/2)
	}
	split(corners, count)
}
