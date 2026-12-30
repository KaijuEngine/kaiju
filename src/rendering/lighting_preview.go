package rendering

import (
	"errors"

	"kaijuengine.com/rendering/lighting"
)

// LightingPreview belongs to a development session. Keep the checkpoint out
// of the render view and the frame capture path. A legacy game may start with
// a zero profile and independent shadow flags that SetLighting cannot restore.
type LightingPreview struct {
	view                                                *RenderView
	bake                                                *lighting.Bake
	probes                                              *lighting.ProbeField
	original, applied                                   lighting.Profile
	incremental, ring, receivers, disableScroll, static bool
}

func (p *LightingPreview) matches(v *RenderView) bool {
	return p.view == v && p.applied == v.options.Lighting && p.bake == v.options.skyBake && p.probes == v.options.probeField
}

// Active drops stale previews when the game supplies another stage or profile.
// The game thread owns p. The view can concurrently be captured by the renderer.
func (p *LightingPreview) Active(v *RenderView) bool {
	v.mutex.RLock()
	defer v.mutex.RUnlock()
	if p.view != nil && !p.matches(v) {
		*p = LightingPreview{}
	}
	return p.view != nil
}

func (p *LightingPreview) Apply(v *RenderView, next lighting.Profile) error {
	if err := next.Validate(); err != nil {
		return err
	}
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if err := checkShadowLimit(next, v.shadowLimit); err != nil {
		return err
	}
	if next.Skylight.Mode == "baked" && !v.options.skyBake.Matches(next.Skylight) {
		return errors.New("the current stage has no matching skylight bake")
	}
	if !p.matches(v) {
		*p = LightingPreview{
			view: v, bake: v.options.skyBake, probes: v.options.probeField, original: v.options.Lighting,
			incremental: v.options.incrementalShadows, ring: v.options.shadowRing,
			receivers: v.options.shadowReceivers, disableScroll: v.options.disableShadowScroll,
			static: v.geometry.staticShadows,
		}
	}
	v.applyLightingLocked(next)
	p.applied = next
	return nil
}

// Reset never overwrites a profile installed by the game after this preview.
func (p *LightingPreview) Reset(v *RenderView) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if p.matches(v) {
		v.applyLightingLocked(p.original)
		v.options.incrementalShadows, v.options.shadowRing = p.incremental, p.ring
		v.options.shadowReceivers, v.options.disableShadowScroll = p.receivers, p.disableScroll
		v.geometry.staticShadows = p.static
	}
	*p = LightingPreview{}
}
