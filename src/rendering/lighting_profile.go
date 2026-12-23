package rendering

import (
	"fmt"

	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

// SetShadowCapacity is called during host initialization, before any drawing is
// registered. A runtime profile cannot use maps absent from the draw list.
func (m *RenderViewManager) SetShadowCapacity(n int) {
	m.mutex.Lock()
	defer m.mutex.Unlock()
	m.shadowLimit = &n
	for _, v := range m.views {
		v.mutex.Lock()
		v.shadowLimit = m.shadowLimit
		v.mutex.Unlock()
	}
}

func checkShadowLimit(p lighting.Profile, limit *int) error {
	if limit != nil && p.Cascades() > *limit {
		return fmt.Errorf("requested %d shadow maps, game reserved %d at startup", p.Cascades(), *limit)
	}
	return nil
}

// SetLighting applies a complete profile atomically. All cameras, including
// snapshots already captured by the update thread, remain unmodified.
func (v *RenderView) SetLighting(p lighting.Profile) error {
	if err := p.Validate(); err != nil {
		return err
	}
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if err := checkShadowLimit(p, v.shadowLimit); err != nil {
		return err
	}
	v.applyLightingLocked(p)
	return nil
}
func (v *RenderView) applyLightingLocked(p lighting.Profile) {
	// Display-only edits never feed temporal reconstruction, exposure
	// metering or shadows. Preserve those histories while tuning a pass.
	v.options.Lighting.Post.Passes = p.Post.Passes
	v.options.Lighting.Post.BypassPasses = p.Post.BypassPasses
	if v.options.Lighting == p {
		return
	}
	// Unrelated edits preserve an explicit per-view diagnostic override.
	// A changed profile must clear the old solver even when disabling.
	if v.options.Lighting.SurfaceGI != p.SurfaceGI {
		v.options.surfaceGI = profileSurfaceGI(p.SurfaceGI)
		v.invalidateSurfaceGIStatsLocked()
	}
	v.options.Lighting = p
	v.options.incrementalShadows = p.Cache
	v.options.shadowRing = p.Cache
	v.options.shadowReceivers = p.Cache
	v.options.disableShadowScroll = false
	v.geometry.staticShadows = p.Cache
	v.geometry.shadowRevision++
	v.options.temporalRevision++
}
func (v *RenderView) Lighting() lighting.Profile {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	return v.options.Lighting
}

// Only the lens axes of the per-split projections are used for directional
// fitting. Retain the unjittered camera projection and override the intervals.
type shadowCamera struct {
	cameras.Camera
	splits      [4]float32
	projections [MaxCascades]matrix.Mat4
	count       int
	anchored    bool
}

func (c *shadowCamera) CSMCascadeDistances() [4]float32           { return c.splits }
func (c *shadowCamera) LightFrustumCSMProjections() []matrix.Mat4 { return c.projections[:c.count] }
func (c *shadowCamera) NumCSMCascades() uint8                     { return uint8(c.count) }
func (c *shadowCamera) configure(cam cameras.Camera, p lighting.Profile, capacity int) cameras.Camera {
	if cam == nil || p.MemoryMiB == 0 && (capacity == MaxCascades || capacity == 0) {
		return cam
	}
	c.Camera = cam
	n := min(capacity, p.Cascades())
	if p.MemoryMiB == 0 {
		n = min(capacity, int(cam.NumCSMCascades()))
		c.splits = cam.CSMCascadeDistances()
	} else {
		near, far := cam.NearPlane(), min(cam.FarPlane(), float32(p.Distance))
		if far <= near {
			n = 0
		}
		mid := min(float32(p.Near), near+.8*(far-near))
		if mid <= near {
			mid = (near + far) * .5
		}
		c.splits = [4]float32{far, far, far, -float32(p.Blend)}
		if n == 2 {
			c.splits[0] = mid
		}
		if n == 3 {
			// A perspective slice grows wider with distance. Limit the
			// closest map to 10 m of visible depth for fine local detail,
			// keeping the other maps' coverage and short ranges intact.
			first := (mid - near) / 3
			if !cam.IsOrthographic() {
				first = min(first, 10)
			}
			c.splits[0], c.splits[1] = near+first, mid
		}
	}
	c.count = n
	c.anchored = p.Cache && p.Stable && n >= 2 && !cam.IsOrthographic()
	for i := range n {
		c.projections[i] = cam.Projection()
	}
	return c
}

// A negative fourth split encodes the overlap fraction. Stock cameras repeat
// their last (positive) split in this unused component.
func receiverNear(s [4]float32, first float32, i int) float32 {
	if i == 0 {
		return first
	}
	start := float32(0)
	if i > 1 {
		start = s[i-2]
	}
	return max(first, s[i-1]+min(0, s[3])*(s[i-1]-start))
}

// Keep experimental solver details private to the versioned profile.
func profileSurfaceGI(p lighting.SurfaceGI) SurfaceGISettings {
	if !p.Enabled() {
		return SurfaceGISettings{}
	}
	mode := SurfaceGILive
	if p.IndirectOnly {
		mode = SurfaceGIIndirect
	}
	return SurfaceGISettings{
		Mode: mode, Subdivisions: 6, Directions: 168, DonorCell: .35,
		Adaptive: true, VertexLattice: true, AreaSampling: true, RefinedSampling: true, CompactDonors: true,
		Orders: p.Orders, GuideOpenings: p.GuideOpenings, TemporalPropagation: p.Temporal,
	}
}
