package rendering

import (
	"unsafe"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

func isVFXVertex(vertex string) bool {
	return vertex == "vfx.vert.spv" || vertex == "vfx_cinematic.vert.spv" || vertex == "vfx_motion.vert.spv"
}

// VFXSurface is immutable once registered. Each draw shares three vec4 push
// constants across all its sprites, including device-generated instances.
type VFXSurface struct {
	Optics, Surface, Controls matrix.Vec4
}

func (s *VFXSurface) matches(other *VFXSurface) bool {
	return s == other || (s != nil && other != nil && *s == *other)
}

// SpriteBatch is one lifetime and one stream per layer. Only the live prefix
// is copied into each view's capture. Keep the backing array for its lifetime.
type SpriteBatch struct {
	ShaderDataBase
	Sprites []vfx.Sprite
	Surface *VFXSurface
	// Lighting is shared by all leases of a budgeted lit layer. The host
	// selects an immutable push record per view during capture.
	Lighting   *VFXLighting
	Motion     *Material
	Resolution VFXResolution
	// GPU replaces Sprites for the lifetime of a compute-driven layer.
	GPU *vfx.GPUStream
	// Pooled is set only on the registered batch of a homogeneous GPU pool.
	// Includes the registered batch itself. Membership and order are immutable.
	Pooled []*SpriteBatch
	// MaxDraw is immutable after registration. Zero reserves full output.
	// DrawPercent is a live density target (zero means full quality).
	MaxDraw, DrawPercent int
	// Density is immutable and shared by the leases of a GPU layer.
	Density  *VFXDensity
	Additive bool
}

// packedSprite matches the four vec4 input attributes in vfx.vert.
type packedSprite [16]float32

func packSprite(s *vfx.Sprite) packedSprite {
	return packedSprite{
		float32(s.Position[0]), float32(s.Position[1]), float32(s.Position[2]), float32(s.Phase),
		s.Color[0], s.Color[1], s.Color[2], s.Color[3],
		float32(s.Width), float32(s.Height), float32(s.Age), float32(s.Shape),
		float32(s.Velocity[0]), float32(s.Velocity[1]), float32(s.Velocity[2]), float32(s.Spin),
	}
}

const spriteStride = int(unsafe.Sizeof(packedSprite{}))
const blockSpriteCount = 256

func (*SpriteBatch) Size() int { return spriteStride }

func spriteFrustum(camera any) (geometry.Frustum, bool) {
	// The usual snapshot path must avoid allocating interface assertion caches.
	var c geometryCamera
	var frustum geometry.Frustum
	if snapshot, ok := camera.(*cameras.SnapshotCamera); ok {
		c = snapshot
	} else if cam, ok := camera.(geometryCamera); ok {
		c = cam
	} else if cam, ok := camera.(interface{ Frustum() geometry.Frustum }); ok {
		frustum = cam.Frustum()
	} else {
		return geometry.Frustum{}, false
	}
	if c != nil {
		frustum = c.Frustum()
		// The render thread may still jitter the projection. Expand each side
		// by two pixels in clip space. Opposite planes sum to twice clip W.
		v := c.Viewport()
		for axis := range 2 {
			if pixels := v[2+axis]; pixels > 0 {
				a, b := &frustum.Planes[2*axis], &frustum.Planes[2*axis+1]
				guard := matrix.Float(2) / pixels
				n, d := a.Normal.Add(b.Normal).Scale(guard), (a.Dot+b.Dot)*guard
				a.Normal.AddAssign(n)
				b.Normal.AddAssign(n)
				a.Dot += d
				b.Dot += d
			}
		}
		// ExtractPlanes uses -w <= z. Vulkan clips at z=0, whose plane is
		// proportional to (w+z)-(w-z). This especially matters for orthographic
		// cameras, where the looser plane admits an entire view behind the eye.
		near, far := &frustum.Planes[4], &frustum.Planes[5]
		near.Normal = near.Normal.Subtract(far.Normal)
		near.Dot -= far.Dot
	}
	// ExtractPlanes returns unnormalized planes. Normalize just once per
	// view, so the sphere test can compare world-space distances.
	for j := range frustum.Planes {
		p := &frustum.Planes[j]
		if length := p.Normal.Length(); length > 0 {
			p.Normal.ScaleAssign(1 / length)
			p.Dot /= length
		}
	}
	return frustum, true
}

// Bypass general per-instance transforms, visibility journals and comparisons.
// The render thread only consumes the snapshot, never the simulation buffer.
func (d *DrawInstanceGroup) captureSprites(state *DrawInstanceViewState, camera any) {
	if d.gpuSprites {
		d.captureGPUStream(state, camera)
		d.captureLighting(state, camera)
		return
	}
	f := &state.frameData
	const size = spriteStride
	if cap(f.raw) < d.spriteCapacity*size {
		f.raw = make([]byte, 0, d.spriteCapacity*size)
	}
	dst := unsafe.Slice((*packedSprite)(unsafe.Pointer(unsafe.SliceData(f.raw))), d.spriteCapacity)
	var planes []geometry.Plane
	if frustum, cull := spriteFrustum(camera); cull {
		planes = frustum.Planes[:]
	}
	visible := 0
	count := 0
	capacity := 0
	for _, instance := range d.Instances {
		b := instance.(*SpriteBatch)
		if b.IsDestroyed() {
			d.untrackInstance(b.Base())
			continue
		}
		d.Instances[count] = b
		count++
		capacity += cap(b.Sprites)
		if !b.IsInView() || len(b.Sprites) == 0 {
			continue
		}
		const blockSize = blockSpriteCount
		for start := 0; start < len(b.Sprites); start += blockSize {
			block := b.Sprites[start:min(start+blockSize, len(b.Sprites))]
			visible += packSpriteBlock(dst[visible:], block, planes)
		}
	}
	clear(d.Instances[count:])
	d.Instances = d.Instances[:count]
	d.spriteCapacity = capacity
	f.raw = f.raw[:visible*size]
	f.visibleCount = visible
	state.visibleCount = f.visibleCount
	d.visibleCount = f.visibleCount
	f.revision++
	f.ready = true
	state.upload.invalidate()
	d.captureLighting(state, camera)
}

// The first three lanes of each bound hold position XYZ or alpha, width
// and height. The fourth lanes are unused and let SSE load both in place.
type spriteBounds struct {
	lo, hi           matrix.Vec4
	minAttr, maxAttr matrix.Vec4
}

func spriteBoundsScalar(src []vfx.Sprite) spriteBounds {
	s := &src[0]
	p := matrix.Vec4{s.Position[0], s.Position[1], s.Position[2]}
	attr := matrix.Vec4{matrix.Float(s.Color[3]), s.Width, s.Height}
	b := spriteBounds{lo: p, hi: p, minAttr: attr, maxAttr: attr}
	for i := 1; i < len(src); i++ {
		s := &src[i]
		a := matrix.Vec3{matrix.Float(s.Color[3]), s.Width, s.Height}
		for j := range 3 {
			if s.Position[j] < b.lo[j] {
				b.lo[j] = s.Position[j]
			}
			if s.Position[j] > b.hi[j] {
				b.hi[j] = s.Position[j]
			}
			if a[j] < b.minAttr[j] {
				b.minAttr[j] = a[j]
			}
			if a[j] > b.maxAttr[j] {
				b.maxAttr[j] = a[j]
			}
		}
	}
	return b
}

// The quad spans [-0.5,0.5] on each axis and can rotate in camera space.
// Its half-diagonal bounds every facing, including velocity-aligned streaks.
func outsideSpriteFrustum(s *vfx.Sprite, planes []geometry.Plane) bool {
	radius2 := (s.Width*s.Width + s.Height*s.Height) * matrix.Float(.25)
	for i := range planes {
		p := &planes[i]
		d := p.Normal[0]*s.Position[0] + p.Normal[1]*s.Position[1] + p.Normal[2]*s.Position[2] + p.Dot
		if d < 0 && d*d > radius2 {
			return true
		}
	}
	return false
}

// Neighboring particles usually share the same emitter and age. Classify a
// small block at a time, then only test planes that actually cut its bounds.
func packSpriteBlock(dst []packedSprite, src []vfx.Sprite, planes []geometry.Plane) int {
	if unsafe.Sizeof(vfx.Sprite{}) == unsafe.Sizeof(packedSprite{}) {
		// In the default build the simulation and shader layouts already agree.
		return captureSpriteBlock(unsafe.Slice((*vfx.Sprite)(unsafe.Pointer(unsafe.SliceData(dst))), len(dst)), src, planes)
	}
	var culled [blockSpriteCount]vfx.Sprite
	n := captureSpriteBlock(culled[:], src, planes)
	for i := range n {
		dst[i] = packSprite(&culled[i])
	}
	return n
}

func captureSpriteBlock(dst, src []vfx.Sprite, planes []geometry.Plane) int {
	var crossing [6]geometry.Plane
	if len(src) >= 32 {
		b := reduceSpriteBounds(src)
		if b.maxAttr[0] <= 0 || b.maxAttr[1] <= 0 || b.maxAttr[2] <= 0 {
			return 0
		}
		all := b.minAttr[0] > 0 && b.minAttr[1] > 0 && b.minAttr[2] > 0
		lo, hi := b.lo.AsVec3(), b.hi.AsVec3()
		w, h := b.maxAttr[1], b.maxAttr[2]
		radius := matrix.Sqrt(w*w+h*h) * .5
		center, extent := hi.Add(lo).Scale(.5), hi.Subtract(lo).Scale(.5)
		n := 0
		for i := range planes {
			p := &planes[i]
			d := p.Normal.Dot(center) + p.Dot
			bound := matrix.Abs(p.Normal[0])*extent[0] + matrix.Abs(p.Normal[1])*extent[1] + matrix.Abs(p.Normal[2])*extent[2] + radius
			if d < -bound {
				return 0
			}
			if d < bound {
				crossing[n] = *p
				n++
			}
		}
		if n == 0 && all {
			return copy(dst, src)
		}
		planes = crossing[:n]
	}
	visible := 0
	for i := range src {
		s := &src[i]
		if s.Color[3] <= 0 || s.Width <= 0 || s.Height <= 0 || (len(planes) > 0 && outsideSpriteFrustum(s, planes)) {
			continue
		}
		dst[visible] = *s
		visible++
	}
	return visible
}
