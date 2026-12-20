package rendering

import (
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// Match the three std430 blocks in vfx.comp. The output starts with a
// VkDrawIndexedIndirectCommand followed by a 16-byte aligned sprite stream.
const (
	vfxWorkgroupSize = 128
	vfxSpriteOffset  = 32
	vfxStateStride   = 48
	vfxLayerWords    = int(unsafe.Sizeof(vfxLayerHeader{})) / 4
	vfxTickWords     = int(unsafe.Sizeof(gpuTick{})) / 4
)

type vfxLayerHeader struct {
	candidates, capacity, historyLength, motionCount uint32
	firstSerial                                      [2]uint32
	firstSlot, now                                   uint32
	analytical, spawn, seed, planeCount              uint32
	generation                                       [2]uint32
	lifetime, shape                                  float32
	velocity                                         [3]float32
	radius                                           float32
	spread                                           [3]float32
	sampling                                         uint32
	planes                                           [6][4]float32
	curve                                            [256]gpuStyle
	motion                                           [16]gpuMotion
}

func vfxVec3(v matrix.Vec3) [3]float32 {
	return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])}
}

func vfxInputWords(s *vfx.GPUStream) int {
	return vfxLayerWords + (s.HistoryCapacity()+s.EventTicks())*vfxTickWords + vfxPointWords(len(s.Plan.Points))
}

// Two padded XYZ points fit in a Tick. Reserve a complete final record
// even when the last spline or morph has an odd number of points.
func vfxPointWords(n int) int { return (n + 1) / 2 * vfxTickWords }

func packVFXPoints(dst []uint32, points []matrix.Vec4) {
	if len(points) == 0 {
		return
	}
	start := len(dst) - vfxPointWords(len(points))
	if !narrowGPUFloats {
		copy(unsafe.Slice((*matrix.Vec4)(unsafe.Pointer(&dst[start])), len(points)), points)
		return
	}
	for i, v := range points {
		for j, x := range v {
			dst[start+i*4+j] = floatWord(x)
		}
	}
}

// Snapshot only the layer constants and chronological tick directory. No
// references into simulation memory survive capture. The directory uses low
// 32-bit serials (at most MaxParticles births per tick), but the slot
// modulo and persistent tags must use the full serial to survive rollover.
func packVFX(dst []uint32, s *vfx.GPUStream, planes []geometry.Plane) []uint32 {
	p := s.Plan
	older, newer := s.History()
	n := len(older) + len(newer)
	dst = dst[:vfxLayerWords+n*vfxTickWords]
	h := (*vfxLayerHeader)(unsafe.Pointer(unsafe.SliceData(dst)))
	first := vfxSerialAnchor(s)
	h.candidates, h.capacity = uint32(s.Live), uint32(p.Capacity)
	h.historyLength, h.motionCount = uint32(n), uint32(len(p.Motion))
	h.firstSerial = [2]uint32{uint32(first), uint32(first >> 32)}
	h.firstSlot, h.now = uint32(first%uint64(p.Capacity)), uint32(s.Tick)
	h.analytical = 0
	if p.Analytical {
		h.analytical = 1
	}
	h.spawn, h.seed, h.planeCount = p.Spawn, s.Seed, uint32(len(planes))
	h.generation = [2]uint32{uint32(s.Generation), uint32(s.Generation >> 32)}
	h.lifetime, h.shape = float32(p.Lifetime), float32(p.Shape)
	h.velocity, h.radius = vfxVec3(p.Velocity), float32(p.Radius)
	h.spread, h.sampling = vfxVec3(p.Spread), 0
	for j, plane := range planes {
		h.planes[j] = [4]float32{float32(plane.Normal[0]), float32(plane.Normal[1]), float32(plane.Normal[2]), float32(plane.Dot)}
	}
	h.packStyleAndMotion(p)
	if len(p.Schedule) != 0 {
		// Scratch inputs to vfx_schedule.comp. That pass writes the real
		// first serial, state slot and candidate count before simulation.
		h.firstSerial = [2]uint32{s.DrainTicks, uint32(s.Tick >> 32)}
		h.firstSlot = uint32((vfxInputWords(s) - vfxLayerWords) / 4)
		h.candidates = h.capacity
	}
	if p.Collision.Shape != "" {
		h.packCollision(p.Collision)
	}

	if n != 0 {
		ticks := unsafe.Slice((*gpuTick)(unsafe.Pointer(&dst[vfxLayerWords])), n)
		packVFXTicks(ticks, older, newer, p.Variable)
		if p.Variable {
			h.curve[0].Reserved[0] = float32(p.MinLifetime)
		}
		if extra := s.EventTicks(); extra > 0 {
			// Immutable procedural points follow the full reserved table.
			h.curve[0].Reserved[0] = float32(extra)
			at := len(dst)
			dst = dst[:at+extra*vfxTickWords]
			graph := unsafe.Slice((*gpuTick)(unsafe.Pointer(&dst[at])), extra)
			dst = dst[:at+packEventTicks(s, graph)*vfxTickWords]
		}
	}
	return dst
}

func vfxSerialAnchor(s *vfx.GPUStream) uint64 {
	if s.Plan.Variable {
		// Sparse serials. Anchor tags and cache slots to the exclusive end.
		return s.NextSerial
	}
	return s.NextSerial - uint64(s.Live)
}

func packVFXTicks(ticks []gpuTick, older, newer []vfx.GPUTick, variable bool) {
	copyTicks(ticks, older)
	copyTicks(ticks[len(older):], newer)
	if variable {
		// Map each compact invocation to a birth tick by upper bound.
		// Keep the serials intact for resumed motion and random seeds.
		for i := 1; i < len(ticks); i++ {
			ticks[i].Count += ticks[i-1].Count
		}
	}
}
