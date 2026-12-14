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
	vfxTickWords     = int(unsafe.Sizeof(vfx.GPUTick{})) / 4
)

type vfxLayerHeader struct {
	candidates, capacity, historyLength, motionCount uint32
	firstSerial                                      [2]uint32
	firstSlot, now                                   uint32
	analytical, spawn, seed, planeCount              uint32
	generation                                       [2]uint32
	lifetime, shape                                  matrix.Float
	velocity                                         matrix.Vec3
	radius                                           matrix.Float
	spread                                           matrix.Vec3
	sampling                                         uint32
	planes                                           [6]matrix.Vec4
	curve                                            [256]vfx.GPUStyle
	motion                                           [16]vfx.GPUMotion
}

func vfxInputWords(s *vfx.GPUStream) int {
	return vfxLayerWords + s.HistoryCapacity()*vfxTickWords + vfxPointWords(len(s.Plan.Points))
}

// Two padded XYZ points fit in a Tick. Reserve a complete final record
// even when the last spline or morph has an odd number of points.
func vfxPointWords(n int) int { return (n + 1) / 2 * vfxTickWords }

func packVFXPoints(dst []uint32, points []matrix.Vec4) {
	if len(points) == 0 {
		return
	}
	start := len(dst) - vfxPointWords(len(points))
	copy(unsafe.Slice((*matrix.Vec4)(unsafe.Pointer(&dst[start])), len(points)), points)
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
	h.lifetime, h.shape = p.Lifetime, p.Shape
	h.velocity, h.radius = p.Velocity, p.Radius
	h.spread, h.sampling = p.Spread, 0
	for j, plane := range planes {
		h.planes[j] = matrix.Vec4{plane.Normal[0], plane.Normal[1], plane.Normal[2], plane.Dot}
	}
	h.curve = p.Curve
	copy(h.motion[:], p.Motion)
	if e := s.Parent; e != nil {
		// Analytical event receivers have no motion operators. Reuse
		// their fixed lanes for the source constants in vfx_event.glsl.
		h.motion[0] = vfx.GPUMotion{Kind: e.Spawn, Gain: e.Radius, Frequency: e.Inherit,
			Speed: e.Age, Axis: e.Velocity, Seed: e.Seed, PointOffset: e.Count}
		h.motion[1].Axis = e.Spread
		h.motion[2].Axis = e.Acceleration
		h.motion[3].Axis = e.ChildAcceleration
	}
	if n != 0 {
		ticks := unsafe.Slice((*vfx.GPUTick)(unsafe.Pointer(&dst[vfxLayerWords])), n)
		packVFXTicks(ticks, older, newer, p.Variable)
		if p.Variable {
			h.curve[0].Reserved[0] = p.MinLifetime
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

func packVFXTicks(ticks, older, newer []vfx.GPUTick, variable bool) {
	copy(ticks, older)
	copy(ticks[len(older):], newer)
	if variable {
		// Map each compact invocation to a birth tick by upper bound.
		// Keep the serials intact for resumed motion and random seeds.
		for i := 1; i < len(ticks); i++ {
			ticks[i].Count += ticks[i-1].Count
		}
	}
}
