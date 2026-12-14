package rendering

import (
	"time"

	"kaijuengine.com/matrix"
)

// TemporalResolution controls the default perspective HDR view. Scale is the
// linear raster fraction (0.5..1). Zero preserves native TAA. DetailScale
// independently controls projected geometry error and distance bands. It
// defaults to 1 to preserve silhouettes and preselected page membership.
// Callers staging their own detail bands must cover the chosen detail scale.
// With a positive GPUFrameBudget, Scale is the minimum raster fraction.
// Enable GPU timing on the device for adaptive operation. Missing GPU
// feedback keeps the initial raster at native size. Detail stays fixed so
// adaptive steps cannot silently remove preselected geometry or shadows.
type TemporalResolution struct {
	Scale, DetailScale matrix.Float
	GPUFrameBudget     time.Duration
}

func temporalFraction(s matrix.Float) matrix.Float {
	if !(s > 0 && s < 1) {
		return 1
	}
	return max(.5, s)
}

func (r TemporalResolution) normalized() TemporalResolution {
	r.Scale = temporalFraction(r.Scale)
	r.DetailScale = temporalFraction(r.DetailScale)
	if r.Scale == 1 {
		r.GPUFrameBudget = 0
	}
	r.GPUFrameBudget = max(0, r.GPUFrameBudget)
	return r
}

// SetTemporalResolution enables temporal AA for scaled rendering. A zero
// value restores native resolution without changing the AA setting.
func (v *RenderView) SetTemporalResolution(r TemporalResolution) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	r = r.normalized()
	o := &v.options
	enable := r.Scale < 1
	if o.resolution.normalized() == r && (!enable || o.TemporalAA) {
		return
	}
	if o.resolution.normalized().DetailScale != r.DetailScale {
		v.geometry.shadowRevision++
	}
	o.resolution = r
	o.TemporalAA = o.TemporalAA || enable
	o.temporalRevision++
}

type temporalController struct {
	config      TemporalResolution
	sequence    uint64
	scale       matrix.Float
	over, under int
}

// Only consume each completed GPU interval once. Slowly return detail after
// sustained headroom, avoiding oscillation from delayed measurements.
func (c *temporalController) update(r TemporalResolution, sequence uint64, duration time.Duration) matrix.Float {
	if c.config != r {
		*c = temporalController{config: r, scale: r.Scale}
		if r.GPUFrameBudget > 0 {
			c.scale = 1
		}
	}
	if r.GPUFrameBudget <= 0 || sequence == 0 || sequence == c.sequence || duration <= 0 {
		return c.scale
	}
	c.sequence = sequence
	ratio := float64(duration) / float64(r.GPUFrameBudget)
	if ratio > 1.05 {
		c.over++
	} else {
		c.over = 0
	}
	if ratio < .85 {
		c.under++
	} else {
		c.under = 0
	}
	if c.over >= 4 {
		c.scale = max(r.Scale, c.scale-1.0/16)
		c.over = 0
	}
	if c.under >= 16 {
		c.scale = min(1, c.scale+1.0/16)
		c.under = 0
	}
	return c.scale
}

func temporalExtent(w, h int, scale matrix.Float) (int, int) {
	return min(w, max(1, int(matrix.Float(w)*scale+.5))), min(h, max(1, int(matrix.Float(h)*scale+.5)))
}
