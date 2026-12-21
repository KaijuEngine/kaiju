package motion

import "kaijuengine.com/matrix"

// Player is a copyable playhead. Advance it on the host thread or drive it
// with a fixed step for offline playback. Durations and times are seconds.
// Speed may be negative. PingPong plays the return leg even without Loop.
type Player struct {
	Duration, Speed         float64
	Loop, PingPong, Playing bool
	phase, correction       float64
}

// Timing sets playback defaults. Zero duration uses the last track end.
// An explicit duration can crop a clip or hold its last pose.
func (c *Canvas) Timing(duration float64, loop, pingPong bool) *Canvas {
	c.timing = Player{Duration: duration, Loop: loop, PingPong: pingPong}
	return c
}

// Duration includes delays and stagger but excludes repeats and the return leg.
func (c *Canvas) Duration() float64 {
	if c.timing.Duration != 0 {
		return c.timing.Duration
	}
	var end float64
	for s := range c.root.descendants {
		end = max(end, s.trackDuration())
	}
	return end
}

// Player starts paused at zero. Recreate it after editing the timeline.
func (c *Canvas) Player() Player {
	p := c.timing
	p.Duration, p.Speed = c.Duration(), 1
	return p
}

func (p *Player) Play()  { p.Playing = p.Duration > 0 }
func (p *Player) Pause() { p.Playing = false }

// Seek selects a frame on the forward leg, including the last frame of a loop.
func (p *Player) Seek(t float64) {
	if !matrix.IsNaN(t) {
		p.phase = max(0, min(t, p.Duration))
		p.correction = 0
	}
}

func (p Player) Time() float64 {
	if p.PingPong && p.phase > p.Duration {
		return max(0, 2*p.Duration-p.phase)
	}
	return max(0, min(p.phase, p.Duration))
}

func (p *Player) Advance(dt float64) {
	delta := dt * p.Speed
	if !p.Playing || !(p.Duration > 0) || !(dt > 0) || delta == 0 || matrix.IsInf(delta, 0) || matrix.IsNaN(delta) {
		return
	}
	end := p.Duration
	if p.PingPong {
		end *= 2
	} else {
		p.phase = min(p.phase, end)
	}
	// Keep fixed-rate playback on frame boundaries. For example, 120
	// additions of 1/60 otherwise land just before the end of a 2s loop.
	step := delta - p.correction
	next := p.phase + step
	p.correction = (next - p.phase) - step
	p.phase = next
	if p.Loop {
		p.phase = matrix.Mod(p.phase, end)
		if p.phase < 0 {
			p.phase += end
		}
	} else if p.phase >= end || p.phase <= 0 {
		p.phase = max(0, min(p.phase, end))
		p.correction = 0
		p.Pause()
	}
}
