package engine

import (
	"math"
	"slices"

	"kaijuengine.com/engine/systems/tweening"
	"kaijuengine.com/matrix"
)

// Motion is a reusable step in an animation. Durations are simulation seconds.
// A nonpositive duration applies the endpoint on the next animation update.
type Motion struct {
	seconds  float64
	ease     tweening.Easing
	channels uint8
	sample   func(*matrix.Transform, tweening.TransformPose, matrix.Float)
}

const (
	motionPosition uint8 = 1 << iota
	motionRotation
	motionScale
)

// Ease returns a copy with the supplied time curve.
func (m Motion) Ease(curve tweening.Easing) Motion { m.ease = curve; return m }

func step(seconds float64, channels uint8, sample func(*matrix.Transform, tweening.TransformPose, matrix.Float)) Motion {
	if !(seconds > 0) || matrix.IsInf(seconds, 0) {
		seconds = 0
	}
	return Motion{seconds: seconds, channels: channels, sample: sample}
}

// Delay leaves the transform untouched for the requested time.
func Delay(seconds float64) Motion { return step(seconds, 0, nil) }

// MoveTo interpolates to a local position.
func MoveTo(target matrix.Vec3, seconds float64) Motion {
	return step(seconds, motionPosition, func(t *matrix.Transform, start tweening.TransformPose, u matrix.Float) {
		t.SetPosition(matrix.Vec3Lerp(start.Position, target, u))
	})
}

// RotateTo interpolates local Euler degrees, allowing explicit full turns.
func RotateTo(target matrix.Vec3, seconds float64) Motion {
	return step(seconds, motionRotation, func(t *matrix.Transform, start tweening.TransformPose, u matrix.Float) {
		t.SetRotation(matrix.Vec3Lerp(start.Rotation, target, u))
	})
}

// ScaleTo interpolates the local scale.
func ScaleTo(target matrix.Vec3, seconds float64) Motion {
	return step(seconds, motionScale, func(t *matrix.Transform, start tweening.TransformPose, u matrix.Float) {
		t.SetScale(matrix.Vec3Lerp(start.Scale, target, u))
	})
}

// LookAt turns the local +Z axis toward a point in parent space.
func LookAt(point matrix.Vec3, seconds float64) Motion {
	return step(seconds, motionRotation, func(t *matrix.Transform, start tweening.TransformPose, u matrix.Float) {
		if point == start.Position {
			return
		}
		from := matrix.QuaternionFromEuler(start.Rotation)
		to := matrix.QuaternionLookAt(start.Position, point)
		t.SetRotation(matrix.QuaternionSlerp(from, to, u).ToEuler())
	})
}

// Bob moves up and down once around the starting local height.
func Bob(height matrix.Float, seconds float64) Motion {
	return step(seconds, motionPosition, func(t *matrix.Transform, start tweening.TransformPose, u matrix.Float) {
		p := start.Position
		if u != 1 {
			p[1] += height * matrix.Sin(2*math.Pi*u)
		}
		t.SetPosition(p)
	})
}

// Pulse scales to a multiple of the original size and back in one cycle.
func Pulse(factor matrix.Float, seconds float64) Motion {
	return step(seconds, motionScale, func(t *matrix.Transform, start tweening.TransformPose, u matrix.Float) {
		s := start.Scale
		if u != 1 {
			s = s.Scale(1 + (factor-1)*matrix.Sin(math.Pi*u))
		}
		t.SetScale(s)
	})
}

// Shake adds a deterministic, decaying local XY displacement.
func Shake(amplitude matrix.Float, seconds float64) Motion {
	return step(seconds, motionPosition, func(t *matrix.Transform, start tweening.TransformPose, u matrix.Float) {
		a := amplitude * (1 - u)
		p := start.Position
		p[0] += a * matrix.Sin(14*math.Pi*u)
		p[1] += a * matrix.Sin(22*math.Pi*u)
		t.SetPosition(p)
	})
}

// ClipMotion plays one forward pass of an authored clip at its configured speed.
// Use MotionPlayer.Loop to repeat the entire sequence.
func ClipMotion(clip tweening.TransformClip) (Motion, error) {
	sampler, err := clip.Compile()
	if err != nil {
		return Motion{}, err
	}
	duration := clip.Duration()
	return step(duration/clip.Speed, motionPosition|motionRotation|motionScale, func(t *matrix.Transform, _ tweening.TransformPose, u matrix.Float) {
		applyPose(t, sampler.Sample(duration*float64(u)), motionPosition|motionRotation|motionScale)
	}), nil
}

func localPose(t *matrix.Transform) tweening.TransformPose {
	return tweening.TransformPose{Position: t.Position(), Rotation: t.Rotation(), Scale: t.Scale()}
}

func applyPose(t *matrix.Transform, p tweening.TransformPose, channels uint8) {
	if channels&motionPosition != 0 {
		t.SetPosition(p.Position)
	}
	if channels&motionRotation != 0 {
		t.SetRotation(p.Rotation)
	}
	if channels&motionScale != 0 {
		t.SetScale(p.Scale)
	}
}

// MotionPlayer belongs to one host. Use on the simulation thread. Independent
// sequences may animate different channels on the same entity concurrently.
type MotionPlayer struct {
	entity            *Entity
	steps             []Motion
	initial, start    tweening.TransformPose
	channels          uint8
	index             int
	elapsed, duration float64
	loop, paused      bool
	remove, done      func()
}

// Animate plays steps in order during the host animation phase. An inactive
// entity pauses the clock. Destroying it cancels without calling OnComplete.
func (h *Host) Animate(e *Entity, steps ...Motion) *MotionPlayer {
	p := &MotionPlayer{}
	if e == nil || e.IsDestroyed() || len(steps) == 0 {
		return p
	}
	p.entity = e
	p.steps = slices.Clone(steps)
	p.initial = localPose(&e.Transform)
	p.start = p.initial
	for _, s := range steps {
		p.duration += s.seconds
		p.channels |= s.channels
	}
	p.remove = h.AddAnimationUpdate(p.update)
	return p
}

// Loop restarts the sequence from the initial values of its animated channels.
// A sequence consisting only of instantaneous steps always finishes once.
func (p *MotionPlayer) Loop() *MotionPlayer { p.loop = p.duration > 0; return p }
func (p *MotionPlayer) OnComplete(fn func()) *MotionPlayer {
	if p.entity != nil {
		p.done = fn
	}
	return p
}
func (p *MotionPlayer) Pause()        { p.paused = true }
func (p *MotionPlayer) Resume()       { p.paused = false }
func (p *MotionPlayer) Playing() bool { return p.entity != nil && !p.entity.IsDestroyed() && !p.paused }

// Cancel freezes the current pose and releases the sequence without firing callbacks.
func (p *MotionPlayer) Cancel() {
	if p.remove != nil {
		p.remove()
	}
	p.entity = nil
	p.steps = nil
	p.remove = nil
	p.done = nil
}

func (p *MotionPlayer) update(dt float64) {
	if p.entity.IsDestroyed() {
		p.Cancel()
		return
	}
	if p.paused || !p.entity.IsActive() || !(dt > 0) || matrix.IsInf(dt, 0) {
		return
	}
	t := &p.entity.Transform
	for {
		m := p.steps[p.index]
		remaining := m.seconds - p.elapsed
		if dt < remaining {
			p.elapsed += dt
			if m.sample != nil {
				m.sample(t, p.start, matrix.Float(m.ease.Apply(float32(p.elapsed/m.seconds))))
			}
			return
		}
		if m.sample != nil {
			m.sample(t, p.start, 1)
		}
		dt -= remaining
		p.elapsed = 0
		p.index++
		if p.index == len(p.steps) {
			if !p.loop {
				done := p.done
				p.Cancel()
				if done != nil {
					done()
				}
				return
			}
			p.index = 0
			applyPose(t, p.initial, p.channels)
			// Full cycles have identical starting values. Skip them on long frames.
			if dt >= p.duration {
				dt = matrix.Mod(dt, p.duration)
			}
		}
		p.start = localPose(t)
	}
}
