package vfx_workspace

import (
	"time"

	"kaijuengine.com/editor/authoring/vfxdoc"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/effects"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// Keep playback on the host thread. A transport can also drive an unrendered
// player, using exactly the same timeline and replay logic.
type previewPlayback interface {
	vfx.ParameterSetter
	Restart()
	Trigger(string) bool
	Step(float64, matrix.Vec3)
	SetWind(matrix.Vec3) bool
	SetLayerVisible(int, bool)
	LayerStats(int) (int, uint64)
	LayerExecution(int) string
	GPUEventSchedule(int) bool
	LayerQualityPercent(int) int
	LayerLightingPercent(int) int
	Close()
}

type layerFilter struct{ mute, solo bool }

type transport struct {
	cache                seekCache
	cacheEnabled         bool
	sourcePose           *matrix.Mat4
	preview              previewPlayback
	budget               effects.Budget
	plan                 *vfx.Plan
	trigger              string
	parameters           vfx.ParameterValues
	liveEdit             bool
	filters              []layerFilter
	hidden, reversed     bool
	paused, loop, moving bool
	speed, duration      float64

	// Tick zero includes births at time zero. -1 is the pre-roll position.
	// Keep the desired frame separate so a drag can supersede a long seek.
	frame, target int
	fraction      float64
}

func (t *transport) qualityPercent() int {
	if t.budget.FixedPercent == 0 {
		return 100
	}
	return t.budget.FixedPercent
}

func (t *transport) replace(host *engine.Host, plan *vfx.Plan, reset bool) error {
	// Keep the last good preview until all textures and draws have bound.
	next, err := effects.NewBudgeted(host, plan, t.budget)
	if err != nil {
		return err
	}
	t.install(next, plan, reset)
	return nil
}

func (t *transport) install(next previewPlayback, plan *vfx.Plan, reset bool) {
	filters := make([]layerFilter, plan.Layers())
	if reset || t.plan == nil {
		t.close()
		*t = transport{speed: 1, duration: 5, loop: true, hidden: t.hidden, budget: t.budget, cacheEnabled: t.cacheEnabled, sourcePose: t.sourcePose}
	} else {
		// Match by authored identity, not row index. A single in-place rename
		// is unambiguous even though the new name has no match.
		changes, changed := 0, 0
		old := make(map[string]layerFilter, len(t.filters))
		for i, f := range t.filters {
			old[t.plan.LayerName(i)] = f
		}
		for i := range filters {
			name := plan.LayerName(i)
			filters[i] = old[name]
			if len(filters) == len(t.filters) && t.plan.LayerName(i) != name {
				changes++
				changed = i
			}
		}
		if changes == 1 {
			filters[changed] = t.filters[changed]
		}
		if plan.Wind() != t.plan.Wind() {
			t.reversed = false
		}
		t.preview.Close()
	}
	t.preview, t.plan, t.filters = next, plan, filters
	t.cache = seekCache{}
	t.liveEdit = false
	if len(t.parameters) > 0 {
		t.parameters = t.parameters.Compatible(plan)
		if err := t.parameters.Apply(plan, next); err != nil {
			next.ResetParameters()
			t.parameters = nil
		}
	}
	if t.trigger != "" && !plan.HasTrigger(t.trigger) {
		t.trigger = ""
	}
	t.frame = -1
	if t.reversed {
		t.preview.SetWind(plan.Wind().Negative())
	}
	t.applyVisibility()
}

func (t *transport) close() {
	t.cache = seekCache{}
	if t.preview != nil {
		t.preview.Close()
	}
	t.preview, t.plan, t.filters = nil, nil, nil
}

func (t *transport) reverseWind() {
	if t.preview == nil {
		return
	}
	t.reversed = !t.reversed
	wind := t.plan.Wind()
	if t.reversed {
		wind = wind.Negative()
	}
	t.preview.SetWind(wind)
	// Apply the new direction to the whole preview, including a paused frame.
	t.rewind()
}

func (t *transport) setMoving(moving bool) {
	if t.moving != moving {
		t.moving = moving
		t.rewind()
	}
}

func (t *transport) setTrigger(name string) {
	if t.trigger != name {
		t.trigger = name
		t.rewind()
	}
}

// Automation, paused edits and captures replay with overrides from tick zero.
// During live playback an artist can change controls without restarting an
// ongoing burst or rewinding to the start on every slider movement.
func (t *transport) setParameters(values vfx.ParameterValues) error {
	return t.applyParameters(values, true)
}

func (t *transport) applyParameters(values vfx.ParameterValues, replay bool) error {
	if err := values.Apply(t.plan, t.preview); err != nil {
		return err
	}
	t.parameters = values.Clone()
	if replay || t.paused || t.seeking() {
		t.rewind()
	} else {
		t.cache = seekCache{}
		t.liveEdit = true
	}
	return nil
}

func (t *transport) rewind() {
	t.cache = seekCache{}
	t.resetFrame()
}

func (t *transport) resetFrame() {
	if t.liveEdit {
		t.cache = seekCache{}
	}
	if t.preview != nil {
		t.preview.Restart()
	}
	t.frame = -1
	t.liveEdit = false
}

func (t *transport) restart() {
	t.resetFrame()
	t.target, t.fraction, t.paused = 0, 0, false
}

func (t *transport) setDuration(seconds float64) {
	if seconds > 0 && !matrix.IsInf(seconds, 0) {
		t.duration = max(1, matrix.Round(seconds/vfx.Tick)) * vfx.Tick
		t.target = min(t.target, t.lastFrame())
	}
}

func (t *transport) lastFrame() int   { return max(1, int(matrix.Round(t.duration/vfx.Tick))) }
func (t *transport) seconds() float64 { return float64(t.target) * vfx.Tick }
func (t *transport) seeking() bool    { return t.preview != nil && t.frame != t.target }

func (t *transport) seek(seconds float64) {
	if !matrix.IsNaN(seconds) {
		if t.liveEdit {
			t.rewind()
		}
		t.target = int(matrix.Round(min(max(seconds, 0), t.duration) / vfx.Tick))
		t.fraction, t.paused = 0, true
	}
}

func (t *transport) step(deltaFrames int) {
	if t.liveEdit && deltaFrames < 0 {
		t.rewind()
	}
	t.target = min(max(0, t.target+deltaFrames), t.lastFrame())
	t.fraction, t.paused = 0, true
}

// Do not turn a scrub or hot reload into a synchronous multi-second catch-up.
// Check the wall budget after every tick, including for very large effects.
const maxReplayTicks = 600

func (t *transport) update(dt float64, origin matrix.Vec3) {
	if t.preview == nil || t.hidden {
		return
	}
	if !t.paused && !t.seeking() && dt > 0 {
		end := t.lastFrame()
		if t.target >= end {
			t.restart()
		}
		t.fraction += min(dt, .25) * t.speed / vfx.Tick
		n := int(t.fraction)
		t.fraction -= float64(n)
		t.target += n
		if t.target >= end {
			if t.loop {
				t.target %= end
				t.resetFrame()
			} else {
				t.target, t.fraction, t.paused = end, 0, true
			}
		}
	}
	t.resume(origin)
	if t.frame == t.target {
		return
	}
	start := time.Now()
	// Replay exactly one external trigger before tick zero, including on
	// backward seeks and after editing a paused effect.
	if t.frame < 0 && t.trigger != "" {
		t.preview.Trigger(t.trigger)
	}
	for range min(t.target-t.frame, maxReplayTicks) {
		if p, ok := t.preview.(interface{ StepTransform(float64, matrix.Mat4) }); ok && t.sourcePose != nil {
			p.StepTransform(vfx.Tick, *t.sourcePose)
		} else {
			t.preview.Step(vfx.Tick, vfxdoc.PreviewOrigin(origin, t.frame+1, t.moving))
		}
		t.frame++
		t.remember(origin)
		if time.Since(start) >= 4*time.Millisecond {
			break
		}
	}
}

func (t *transport) setVisible(visible bool) {
	t.hidden = !visible
	t.applyVisibility()
}

func (t *transport) applyVisibility() {
	solo := false
	for _, f := range t.filters {
		solo = solo || f.solo
	}
	for i, f := range t.filters {
		t.preview.SetLayerVisible(i, !t.hidden && !f.mute && (!solo || f.solo))
	}
}

func (t *transport) muted(i int) bool  { return i >= 0 && i < len(t.filters) && t.filters[i].mute }
func (t *transport) soloed(i int) bool { return i >= 0 && i < len(t.filters) && t.filters[i].solo }

func (t *transport) toggleMute(i int) {
	if i >= 0 && i < len(t.filters) {
		t.filters[i].mute = !t.filters[i].mute
		t.applyVisibility()
	}
}

func (t *transport) toggleSolo(i int) {
	if i >= 0 && i < len(t.filters) {
		t.filters[i].solo = !t.filters[i].solo
		t.applyVisibility()
	}
}

func (t *transport) stats(i int) (live int, dropped uint64) {
	if i >= 0 && i < len(t.filters) {
		return t.preview.LayerStats(i)
	}
	if i == -1 {
		for j := range t.filters {
			n, missed := t.preview.LayerStats(j)
			live += n
			dropped += missed
		}
	}
	return live, dropped
}

// Show at least one complete cycle for loops and the full tail for one-shots.
// An unbounded continuous emitter gets a five-second window after its delay.
func previewDuration(e *vfx.Effect) float64 {
	var end matrix.Float
	for _, marker := range e.Markers {
		end = max(end, marker)
	}
	// The compiler rejects cycles. Include the last possible descendants
	// of one-shots regardless of the order in which layers were authored.
	ends := make(map[string]matrix.Float, len(e.Layers))
	var tail func(*vfx.Layer) matrix.Float
	tail = func(l *vfx.Layer) matrix.Float {
		if v, ok := ends[l.Name]; ok {
			return v
		}
		var end matrix.Float
		m := &l.Emission
		start := e.Markers[m.At] + m.Delay
		if m.Loop {
			end = max(end, start+m.Duration)
		} else {
			if (l.Rate > 0 || l.RatePerUnit > 0) && m.Duration == 0 {
				end = max(end, start+5)
			} else if l.Rate > 0 || l.RatePerUnit > 0 {
				end = max(end, start+m.Duration+l.Lifetime[1])
			}
			for _, b := range m.Bursts {
				end = max(end, start+e.Markers[b.At]+b.Time+l.Lifetime[1])
			}
		}
		for _, rule := range l.Events {
			if source, ok := e.Layer(rule.Source); ok {
				end = max(end, tail(source)+l.Lifetime[1])
			} else if rule.On == "trigger" {
				end = max(end, l.Lifetime[1])
			}
		}
		ends[l.Name] = end
		return end
	}
	for i := range e.Layers {
		end = max(end, tail(&e.Layers[i]))
	}
	return float64(max(1, matrix.Ceil(end)))
}
