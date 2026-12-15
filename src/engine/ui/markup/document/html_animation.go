package document

import "kaijuengine.com/engine/ui/markup/css/style"

func (d *Document) findTimeline(e *Element, name string) *style.Keyframes {
	if z, ok := d.stylizer.(interface {
		Animation(style.StyleSheet, *Element, string) *style.Keyframes
	}); ok {
		return z.Animation(d.style, e, name)
	}
	return d.style.Timeline(name, style.ConditionContext{MediaType: "screen", DPR: 1})
}

// BindAnimation refreshes timeline definitions without restarting matching names.
func (d *Document) BindAnimation(e *Element) {
	s := &e.Stylizer
	next := s.computedRules()
	d.reconcileMotion(e, next, next, !s.styled)
}

// SeekAnimations freezes the document at an absolute time. Seeking samples both
// animation and transition timelines without delivering lifecycle events.
func (d *Document) SeekAnimations(seconds float64) {
	d.animationFrozen = true
	d.animationTime = seconds
	clear(d.motionEvents.pending)
	d.motionEvents.pending = d.motionEvents.pending[:0]
	for _, m := range d.motion.elements {
		for _, f := range m.animations {
			f.sample(seconds, true)
		}
		for _, f := range m.transitions {
			f.sample(seconds, true)
		}
		d.markMotion(m)
	}
	d.flushMotion()
	d.syncMotionClock()
}

// ResumeAnimations continues a seeked timeline from its sampled time.
func (d *Document) ResumeAnimations() {
	if !d.animationFrozen || d.motionDestroyed {
		return
	}
	d.animationFrozen = false
	for _, m := range d.motion.elements {
		for _, f := range m.animations {
			f.sample(d.animationTime, true)
		}
		for _, f := range m.transitions {
			f.sample(d.animationTime, true)
		}
	}
	d.syncMotionClock()
}

func (e *Element) ValidateAnimation() error {
	v := e.cssValues("animation", false)
	if len(v) == 0 {
		return nil
	}
	return style.ValidateMotion("animation", v)
}
