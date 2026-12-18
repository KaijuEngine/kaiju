package engine

import (
	"log/slog"

	"kaijuengine.com/build"
	"kaijuengine.com/matrix"
)

// FixedClock controls the shared fixed timestep for gameplay and physics.
// Its zero value uses a 60 Hz tick with up to five ticks per simulation frame.
// Configure it on the host thread, before the simulation runs.
type FixedClock struct {
	accumulatedTime    float64
	fixedTimeStep      float64
	maxAccumulatedTime float64
	customMaxAccumTime bool
	maxSubSteps        int
}

const (
	defaultFixedTimeStep = 1.0 / 60.0
	defaultMaxSubSteps   = 5
)

// FixedClock is available even without a physics world. StagePhysics embeds
// this same clock for compatibility with existing physics configuration.
func (host *Host) FixedClock() *FixedClock { return &host.physics.FixedClock }

func (host *Host) updateFixed(dt float64, singleStep bool) {
	p := &host.physics
	clock := host.FixedClock()
	hasGameplay := host.hasFixedComponents()
	hasPhysics := !build.Editor && p.IsActive()
	has2D := !build.Editor && host.physics2D.Active()
	if !hasGameplay && !hasPhysics && !has2D {
		// New subscribers must not inherit a backlog from an inactive scene.
		clock.accumulatedTime = 0
		return
	}
	p.hostDriven = true
	// Stepping a paused simulation must run exactly one tick, even when
	// a custom catch-up limit left several ticks pending before the pause.
	step, ticks := dt, 1
	if !singleStep {
		step, ticks = clock.advance(dt)
	}
	if !hasGameplay && !has2D || ticks == 0 {
		if hasPhysics {
			// Without callbacks between ticks, one transform sync suffices.
			p.step(step, ticks)
		}
		return
	}
	for range ticks {
		if hasGameplay {
			host.fixedComponents(matrix.Float(step))
		}
		// A callback may have started or torn down the world. Publish each
		// step's new poses before dispatching the next gameplay tick.
		if !build.Editor && p.IsActive() {
			p.step(step, 1)
		}
		if !build.Editor && host.physics2D.Active() {
			host.physics2D.Step(matrix.Float(step))
		}
	}
}

// FixedTimeStep returns the simulation time in seconds for one fixed tick.
func (c *FixedClock) FixedTimeStep() float64 {
	c.ensureStepConfig()
	return c.fixedTimeStep
}

// SetFixedTimeStep sets the duration in seconds shared by FixedUpdate and Box3D.
func (c *FixedClock) SetFixedTimeStep(step float64) {
	if step <= 0 {
		slog.Error("simulation fixed time step must be greater than zero")
		return
	}
	c.fixedTimeStep = step
	c.ensureMaxAccumulatedTime()
}

// MaxSubSteps limits the number of catch-up ticks in a simulation frame.
func (c *FixedClock) MaxSubSteps() int {
	c.ensureStepConfig()
	return c.maxSubSteps
}

// SetMaxSubSteps also adjusts the default accumulated time limit.
func (c *FixedClock) SetMaxSubSteps(maxSubSteps int) {
	if maxSubSteps < 1 {
		slog.Error("simulation max substeps must be at least one")
		return
	}
	c.maxSubSteps = maxSubSteps
	c.ensureMaxAccumulatedTime()
}

// MaxAccumulatedTime returns the upper limit on simulation backlog in seconds.
func (c *FixedClock) MaxAccumulatedTime() float64 {
	c.ensureStepConfig()
	return c.maxAccumulatedTime
}

// SetMaxAccumulatedTime overrides the default of MaxSubSteps * FixedTimeStep.
func (c *FixedClock) SetMaxAccumulatedTime(maxAccumulatedTime float64) {
	if maxAccumulatedTime <= 0 {
		slog.Error("simulation max accumulated time must be greater than zero")
		return
	}
	c.maxAccumulatedTime = maxAccumulatedTime
	c.customMaxAccumTime = true
	if c.accumulatedTime > c.maxAccumulatedTime {
		c.accumulatedTime = c.maxAccumulatedTime
	}
}

func (c *FixedClock) ensureStepConfig() {
	if c.fixedTimeStep <= 0 {
		c.fixedTimeStep = defaultFixedTimeStep
	}
	if c.maxSubSteps < 1 {
		c.maxSubSteps = defaultMaxSubSteps
	}
	c.ensureMaxAccumulatedTime()
}

func (c *FixedClock) ensureMaxAccumulatedTime() {
	if c.fixedTimeStep <= 0 || c.maxSubSteps < 1 {
		return
	}
	if !c.customMaxAccumTime {
		c.maxAccumulatedTime = c.fixedTimeStep * float64(c.maxSubSteps)
	}
	if c.accumulatedTime > c.maxAccumulatedTime {
		c.accumulatedTime = c.maxAccumulatedTime
	}
}

// advance determines the full tick budget before gameplay runs. A callback
// changing the timestep cannot advance physics by a different delta than the
// one it received. Subtract once to avoid dropping the last catch-up tick
// through repeated rounding.
func (c *FixedClock) advance(dt float64) (step float64, ticks int) {
	c.ensureStepConfig()
	step = c.fixedTimeStep
	c.accumulatedTime = min(c.maxAccumulatedTime, c.accumulatedTime+max(0, dt))
	for ticks < c.maxSubSteps && c.accumulatedTime >= float64(ticks+1)*step {
		ticks++
	}
	c.accumulatedTime -= float64(ticks) * step
	return step, ticks
}
