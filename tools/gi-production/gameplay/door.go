// Copyright (c) 2015-present Brent Farris. MIT License.
package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

// GalleryPartition alternates between two authored heights on the door
// route. Each change is a single rigid move to expose stale illumination.
//
//kaiju:component gallery-partition
type GalleryPartition struct {
	Lift        matrix.Float `field:"lift" default:"10"`
	SwitchEvery int          `field:"switchEvery" default:"40"`
	closed      matrix.Vec3
	tick        int
}

func (d *GalleryPartition) Start(ctx engine.Context) {
	d.closed = ctx.Entity.Transform.Position()
	d.tick = 0
}

func (d *GalleryPartition) Update(ctx engine.Context, _ matrix.Float) {
	if Route != "door" {
		return
	}
	period := max(1, d.SwitchEvery)
	if pressureTest && d.tick >= period {
		// Exercise two new transforms before the previous allocations
		// have drained. The authored lift and interval set the scale.
		step := d.tick - period
		lifts := [...]matrix.Float{1, 0, .25, .5, 0}
		if step < len(lifts) {
			p := d.closed
			p[1] += d.Lift * lifts[step]
			ctx.Entity.Transform.SetPosition(p)
		}
		d.tick++
		return
	}
	if d.tick%period == 0 {
		p := d.closed
		if (d.tick/period)%2 != 0 {
			p[1] += d.Lift
		}
		ctx.Entity.Transform.SetPosition(p)
	}
	d.tick++
}
