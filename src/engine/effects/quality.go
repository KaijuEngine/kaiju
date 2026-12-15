package effects

import (
	"fmt"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

// Budget controls rendering and GPU simulation. Zero values preserve full authored density and lighting.
// MaxDrawPerLayer bounds the output allocation per layer, lease and view.
// TargetGPUFrame is a whole-device frame goal, including other scene work.
// MinPercent is the lowest requested percentage of the capped population
// under load (default 25). CPU layers always retain their authored density.
type Budget struct {
	// RenderLayer selects the views that draw this effect. Zero uses the world layer.
	RenderLayer rendering.RenderLayerMask
	// Resolution is independent of simulation backend and particle count.
	Resolution rendering.VFXResolution
	// MotionVectors enables velocity reprojection of full-resolution cinematic
	// surfaces in the primary temporal view. Volumes and distortion are excluded.
	MotionVectors bool
	// Overdraw replaces sprite shading with additive coverage for diagnostics.
	Overdraw        bool
	MaxDrawPerLayer int
	TargetGPUFrame  time.Duration
	MinPercent      int
	// FixedPercent sets density and cinematic lighting without GPU feedback.
	// Use zero for full quality or when TargetGPUFrame is enabled.
	FixedPercent int
	// TargetCoverage limits the estimated projected area in multiples of
	// the viewport per GPU layer, lease and view. Lit materials also adapt
	// per draw group, including CPU-simulated layers. Zero disables the estimate.
	TargetCoverage matrix.Float
}

// ReserveBudgeted uses the same eligibility rules as Reserve. A positive
// target enables automatic adjustment using completed GPU timestamp samples.
func ReserveBudgeted(host *engine.Host, plan *vfx.Plan, count int, budget Budget) (*Pool, error) {
	if budget.Resolution > VFXAdaptive || budget.MaxDrawPerLayer < 0 || budget.MaxDrawPerLayer > vfx.MaxParticles ||
		budget.TargetGPUFrame < 0 || budget.MinPercent < 0 || budget.MinPercent > 100 ||
		!(budget.TargetCoverage >= 0) || matrix.IsInf(budget.TargetCoverage, 1) ||
		budget.FixedPercent != 0 && (budget.TargetGPUFrame != 0 || budget.FixedPercent < budget.floor() || budget.FixedPercent > 100) {
		return nil, fmt.Errorf("invalid VFX budget %+v", budget)
	}
	return reserve(host, plan, count, 16384, budget)
}

func (b Budget) floor() int {
	if b.MinPercent == 0 {
		return 25
	}
	return b.MinPercent
}

type qualityController struct {
	device                *rendering.GPUDevice
	stop                  func()
	target                time.Duration
	last                  uint64
	floor, percent        int
	over, under, cooldown int
}

func (p *Pool) configureBudget(device *rendering.GPUDevice, plan *vfx.Plan, budget Budget) {
	active := false
	var density []rendering.VFXDensity
	if budget.TargetCoverage > 0 || budget.FixedPercent != 0 || budget.TargetGPUFrame > 0 {
		density = make([]rendering.VFXDensity, plan.Layers())
	}
	for j := range plan.Layers() {
		first := &p.slots[0].batches[j]
		if first.GPU == nil && (density == nil || first.Surface == nil) {
			continue
		}
		var settings *rendering.VFXDensity
		var lighting *rendering.VFXLighting
		if density != nil {
			settings = &density[j]
			*settings = rendering.VFXDensity{Priority: plan.LayerQualityPriority(j),
				MinPercent: budget.floor(), TargetCoverage: budget.TargetCoverage}
			lighting = rendering.NewVFXLighting(first.Surface, *settings)
		}
		if first.GPU == nil && lighting == nil {
			continue
		}
		active = true
		for i := range p.slots {
			b := &p.slots[i].batches[j]
			b.Lighting = lighting
			if b.GPU != nil {
				b.MaxDraw, b.Additive, b.Density = budget.MaxDrawPerLayer, plan.Additive(j), settings
			}
		}
	}
	if budget.FixedPercent != 0 {
		p.quality = qualityController{percent: budget.FixedPercent, floor: budget.floor()}
		p.applyQuality()
	} else if active && budget.TargetGPUFrame > 0 {
		p.quality = qualityController{device: device, stop: device.ObserveGPUTiming(),
			target: budget.TargetGPUFrame, last: device.GPUTiming().Sequence, percent: 100, floor: budget.floor()}
	}
}

// QualityPercent reports the requested density before layer priorities.
// The final visible population also depends on quantization and culling.
func (p *Pool) QualityPercent() int {
	if p.quality.percent == 0 {
		return 100
	}
	return p.quality.percent
}

// LayerQualityPercent reports the requested percentage of this layer's
// capped live count before per-view coverage, quantization and culling.
// CPU layers return 100, invalid layers and leases zero.
func (b *Playback) LayerQualityPercent(layer int) int {
	if !b.player.Valid() || layer < 0 || layer >= len(b.pool.slots[b.player.Index()].batches) {
		return 0
	}
	if n := b.pool.slots[b.player.Index()].batches[layer].DrawPercent; n > 0 {
		return n
	}
	return 100
}

// LayerLightingPercent returns the cinematic lighting tier after layer
// priority and before view coverage. Zero indicates no lighting pass.
func (b *Playback) LayerLightingPercent(layer int) int {
	if !b.player.Valid() || layer < 0 || layer >= len(b.pool.slots[b.player.Index()].batches) {
		return 0
	}
	return b.pool.slots[b.player.Index()].batches[layer].LightingPercent()
}

func (p *Pool) applyQuality() {
	for j := range p.slots[0].batches {
		if lighting := p.slots[0].batches[j].Lighting; lighting != nil {
			lighting.SetPercent(p.quality.percent)
		}
		density := p.slots[0].batches[j].Density
		if density == nil {
			continue
		}
		percent := density.Percent(p.quality.percent)
		for i := range p.slots {
			p.slots[i].batches[j].DrawPercent = percent
		}
	}
}

// Reduce quickly on sustained overload, then wait for in-flight samples
// to retire. Recover slowly with headroom to avoid oscillating near budget.
func (q *qualityController) observe(s rendering.GPUFrameTiming) bool {
	if !s.Supported || s.Sequence <= q.last || s.Duration <= 0 || s.Dropped != 0 {
		return false
	}
	q.last = s.Sequence
	if q.cooldown > 0 {
		q.cooldown--
		return false
	}
	before := q.percent
	switch {
	case s.Duration > q.target:
		q.under = 0
		q.over++
		if q.over >= 3 {
			q.percent = max(q.floor, q.percent-max(5, q.percent/4))
			q.over = 0
		}
	case s.Duration < q.target-q.target/5:
		q.over = 0
		q.under++
		if q.under >= 24 {
			q.percent = min(100, q.percent+5)
			q.under = 0
		}
	default:
		q.over, q.under = 0, 0
	}
	if before == q.percent {
		return false
	}
	q.cooldown = 10
	return true
}
