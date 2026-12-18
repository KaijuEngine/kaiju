package gameplay

import (
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
)

//kaiju:component test-runner
type Runner struct {
	Speed matrix.Float `field:"speed" default:"4"`
	Jump  matrix.Float `field:"jump" default:"6"`
}

func (r *Runner) Update(ctx engine.Context, dt matrix.Float) {
	b := ctx.Host.Physics2D().Body(string(ctx.Entity.Id()))
	if b == nil {
		return
	}
	b.Velocity[0] = 0
	if ctx.Host.Input.Held("right") {
		b.Velocity[0] = r.Speed
	}
	if b.Grounded() && ctx.Host.Input.Pressed("jump") {
		b.Velocity[1] = r.Jump
	}
}
