package effects

import (
	"fmt"
	"time"

	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

// Budget controls rendering and GPU simulation. Zero values preserve full authored density.
// MaxDrawPerLayer bounds the output allocation per layer, lease and view.
// TargetGPUFrame is a whole-device frame goal, including other scene work.
// MinPercent is the lowest requested percentage of the capped population
// under load (default 25). CPU layers always retain their authored density.
type Budget struct {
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
}

// ReserveBudgeted uses the same eligibility rules as Reserve. A positive
// target enables automatic adjustment using completed GPU timestamp samples.
func ReserveBudgeted(host *engine.Host, plan *vfx.Plan, count int, budget Budget) (*Pool, error) {
	if budget.Resolution > VFXAdaptive || budget.MaxDrawPerLayer < 0 || budget.MaxDrawPerLayer > vfx.MaxParticles ||
		budget.TargetGPUFrame < 0 || budget.MinPercent < 0 || budget.MinPercent > 100 {
		return nil, fmt.Errorf("invalid VFX budget %+v", budget)
	}
	return reserve(host, plan, count, 16384, budget)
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
	for i := range p.slots {
		for j := range p.slots[i].batches {
			b := &p.slots[i].batches[j]
			if b.GPU != nil {
				b.MaxDraw, b.Additive = budget.MaxDrawPerLayer, plan.Additive(j)
			}
		}
	}
	if budget.TargetGPUFrame > 0 {
		floor := budget.MinPercent
		if floor == 0 {
			floor = 25
		}
		p.quality = qualityController{device: device, stop: device.ObserveGPUTiming(),
			target: budget.TargetGPUFrame, last: device.GPUTiming().Sequence, percent: 100, floor: floor}
	}
}

// QualityPercent reports the requested density relative to the hard limit.
// The final visible population also depends on quantization and culling.
func (p *Pool) QualityPercent() int {
	if p.quality.device == nil {
		return 100
	}
	return p.quality.percent
}

func (p *Pool) applyQuality() {
	for i := range p.slots {
		for j := range p.slots[i].batches {
			p.slots[i].batches[j].DrawPercent = p.quality.percent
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
