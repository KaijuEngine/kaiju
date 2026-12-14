package document

import (
	"cmp"
	"math"
	"slices"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
)

// Running effects alone are visited by the manager. Held effects still own
// their presentation so that an unrelated layout or restyle can repaint them.
type documentMotion struct {
	elements       map[*Element]*elementMotion
	running        []*motionEffect
	free           []*motionEffect
	dirty          []*elementMotion
	registered     bool
	ticking        bool
	displayChanges []*Element
}
type elementMotion struct {
	doc                     *Document
	elm                     *Element
	base                    []style.Rule
	animations, transitions []*motionEffect
	props                   []*motionProperty
	queued                  bool
	inherited               []inheritedTarget
	eventPath               []*Element
	depth                   int
}
type inheritedTarget struct {
	name      string
	value     style.Values
	important bool
}

type motionProperty struct {
	name        string
	under       motionValue
	important   bool
	output      motionOutput
	stack       *motionStack
	shown       style.Values
	overridden  bool
	left, right *motionValue
	fraction    float64
	prepared    func()
}
type motionEffect struct {
	owner           *elementMotion
	spec            style.MotionSpec
	timeline        *style.Keyframes
	tracks          []playbackTrack
	start, pauseAt  float64
	activeIndex     int
	progress        float64
	applies, before bool
	transition      bool
	reverseStart    motionValue
	shortening      float64
	started, ended  bool
	iteration       float64
}

// Effects have stable addresses in small contiguous pages. The dense running
// list visits only clocks that can advance, and cancellations recycle records.
func (d *Document) newEffect(m *elementMotion) *motionEffect {
	free := d.motion.free
	if len(free) == 0 {
		page := make([]motionEffect, 16)
		for i := len(page) - 1; i >= 0; i-- {
			free = append(free, &page[i])
		}
	}
	i := len(free) - 1
	f := free[i]
	free[i] = nil
	d.motion.free = free[:i]
	*f = motionEffect{owner: m, start: d.animationTime, pauseAt: d.animationTime, activeIndex: -1}
	return f
}

func (d *Document) markMotion(m *elementMotion) {
	if !m.queued {
		m.queued = true
		d.motion.dirty = append(d.motion.dirty, m)
	}
}

func (d *Document) setRunning(f *motionEffect, run bool) {
	list := d.motion.running
	if run && f.activeIndex < 0 {
		f.activeIndex = len(list)
		d.motion.running = append(list, f)
	} else if !run && f.activeIndex >= 0 {
		i := f.activeIndex
		last := len(list) - 1
		list[i] = list[last]
		list[i].activeIndex = i
		list[last] = nil
		d.motion.running = list[:last]
		f.activeIndex = -1
	}
}

func (d *Document) syncMotionClock() {
	want := len(d.motion.running) > 0 && !d.animationFrozen
	if want == d.motion.registered || d.uiMan == nil {
		return
	}
	d.motion.registered = want
	d.uiMan.SetStyleTimeline(d, want)
}

// TickStyleTimeline advances live effects before the manager cleans its roots.
func (d *Document) TickStyleTimeline(dt float64) {
	if d.animationFrozen || d.motionDestroyed {
		return
	}
	d.animationTime += max(0, dt)
	for i := 0; i < len(d.motion.running); {
		f := d.motion.running[i]
		f.sample(d.animationTime, false)
		if f.activeIndex == i {
			i++
		}
	}
	d.motion.ticking = true
	d.flushMotion()
	d.motion.ticking = false
	for _, e := range d.motion.displayChanges {
		if e.Stylizer.motionHiddenLast {
			rules := e.Stylizer.computedRules()
			d.reconcileMotion(e, rules, rules, false)
		}
		d.refreshDescendantMotion(e)
	}
	clear(d.motion.displayChanges)
	d.motion.displayChanges = d.motion.displayChanges[:0]
	d.syncMotionClock()
}

func (d *Document) flushMotion() {
	// Percentage lengths, currentColor and local transforms can depend on an
	// ancestor sampled in the same frame, including when seeking backwards.
	slices.SortStableFunc(d.motion.dirty, func(a, b *elementMotion) int { return cmp.Compare(a.depth, b.depth) })
	for _, m := range d.motion.dirty {
		m.queued = false
		if m.elm.Stylizer.motion == m {
			m.elm.UI.Layout().ApplyStyleSample(m.present)
		}
	}
	clear(d.motion.dirty)
	d.motion.dirty = d.motion.dirty[:0]
}

func (f *motionEffect) local(now float64) float64 {
	if f.spec.Paused {
		now = f.pauseAt
	}
	return now - f.start
}

func (f *motionEffect) emit(anim, transition string, elapsed float64) {
	name := anim
	if f.transition {
		name = transition
	}
	if name != "" {
		f.owner.doc.queueMotionEvent(f, name, elapsed)
	}
}

func (f *motionEffect) sample(now float64, silent bool) {
	d := f.owner.doc
	local := f.local(now)
	active := local - f.spec.Delay
	p, apply, done, before := f.spec.Progress(local)
	alreadyStarted := f.started
	if active >= 0 && !f.started {
		if !silent {
			f.emit("animationstart", "transitionstart", min(max(0, -f.spec.Delay), f.activeDuration()))
		}
		f.started = true
	}
	if active >= 0 && f.spec.Duration > 0 {
		iteration := math.Floor(max(0, active) / f.spec.Duration)
		if done {
			iteration = max(0, math.Ceil(f.spec.Iterations)-1)
		}
		if !silent && !f.transition && alreadyStarted && !f.ended && iteration > f.iteration {
			f.emit("animationiteration", "", iteration*f.spec.Duration)
		}
		f.iteration = iteration
	}
	if done && !f.ended {
		if !silent {
			f.emit("animationend", "transitionend", f.activeDuration())
		}
		f.ended = true
	}
	if silent {
		f.started = active >= 0
		f.ended = done
	}
	if f.transition && done {
		apply = false
	}
	if f.progress != p || f.applies != apply || f.before != before {
		f.progress, f.applies, f.before = p, apply, before
		d.markMotion(f.owner)
	}
	d.setRunning(f, !done && !f.spec.Paused && !d.animationFrozen)
}

func (f *motionEffect) activeDuration() float64 {
	if f.spec.Duration == 0 {
		return 0
	}
	return f.spec.Duration * f.spec.Iterations
}

func (f *motionEffect) cancel() {
	d := f.owner.doc
	d.setRunning(f, false)
	if !f.ended && !d.animationFrozen {
		f.emit("animationcancel", "transitioncancel", min(f.activeDuration(), max(0, f.local(d.animationTime)-f.spec.Delay)))
	}
	d.markMotion(f.owner)
	*f = motionEffect{}
	d.motion.free = append(d.motion.free, f)
}

func (m *elementMotion) property(name string) *motionProperty {
	for _, p := range m.props {
		if p.name == name {
			return p
		}
	}
	p := &motionProperty{name: name}
	p.output.init()
	m.props = append(m.props, p)
	return p
}

func (m *elementMotion) refresh(p *motionProperty) {
	values, important, inherited := m.baseDeclaration(p.name, m.base)
	p.under = m.prepareKey(p.name, values, inherited)
	p.important = important
}

func (m *elementMotion) baseValue(name string, rules []style.Rule) (motionValue, bool) {
	values, important, _ := m.baseDeclaration(name, rules)
	return compileMotionValue(name, values), important
}

func (m *elementMotion) baseDeclaration(name string, rules []style.Rule) (style.Values, bool, bool) {
	var v style.Values
	var important bool
	for _, r := range rules {
		if name == "font-size" && r.Property == "font" {
			if font, err := r.Values.Font(); err == nil && font.HasSize {
				v, important = style.Values{font.Size}, r.Important
			}
		}
		if r.Property == name {
			v, important = r.Values, r.Important
		}
	}
	k := v.Keyword()
	inherited := k == "inherit" || ((name == "color" || name == "font-size" || name == "visibility") && (len(v) == 0 || k == "unset" || name == "color" && k == "currentcolor"))
	if inherited {
		if parent := m.elm.motionParent(); parent != nil {
			if name == "font-size" {
				v = style.Values{{}}
				v[0].SetComputedLength(style.PixelLength(float64(parent.CSSFontSize())))
			} else {
				v = parent.cssValues(name, true)
			}
		}
	}
	if len(v) == 0 || v.Keyword() == "unset" || v.Keyword() == "initial" {
		v = initialValues(name)
	}
	return v, important, inherited
}

func (m *elementMotion) override(name string) *motionProperty {
	for _, p := range m.props {
		if p.name == name && p.overridden {
			return p
		}
	}
	return nil
}

func (m *elementMotion) apply(name string, v style.Values) {
	e := m.elm
	if e.UI == nil {
		return
	}
	p := LinkedPropertyMap[name]
	if p == nil || e.IsText() && isPanelOnlyProperty(name) {
		return
	}
	panel := e.UI.ToPanel()
	if len(v) > 0 {
		p.Process(panel, e, v, e.UI.Host())
	} else if r, ok := p.(CSSPropertyResetter); ok {
		r.Reset(panel, e, e.UI.Host())
	}
}

func (m *elementMotion) applySample(p *motionProperty, values style.Values) {
	if p.prepared != nil {
		p.prepared()
	} else {
		m.apply(p.name, values)
	}
}

func (m *elementMotion) presentation(p *motionProperty) (a, b *motionValue, t float64) {
	for _, f := range m.transitions {
		if f.applies && f.spec.Name == p.name {
			left, right, fraction := f.tracks[0].interval(f.progress, f.spec.Ease, f.before)
			return &left.value, &right.value, fraction
		}
	}
	if p.important {
		return nil, nil, 0
	}
	return m.animationInterval(p.name, &p.under, &p.stack)
}

func (m *elementMotion) present() {
	insets := false
	for _, p := range m.props {
		a, b, t := m.presentation(p)
		if a == nil && !p.overridden {
			continue
		}
		p.left, p.right, p.fraction = a, b, t
		p.prepared = nil
		values := p.under.raw
		if a == nil {
			p.overridden = false
			p.shown = nil
			p.output.valid = false
		} else {
			if a.kind == discreteMotion && b.kind == discreteMotion {
				p.prepared = a.prepared
				if t >= .5 {
					p.prepared = b.prepared
				}
			}
			var changed bool
			values, changed = p.output.write(p.name, m.elm, a, b, t)
			if p.overridden && !changed {
				continue
			}
			p.overridden, p.shown = true, values
		}
		if m.defersInset(p.name, values) {
			insets = true
		} else {
			m.applySample(p, values)
		}
		switch p.name {
		case "font-size":
			m.elm.UI.SetDirty(ui.DirtyTypeLayout)
			invalidateFontMetrics()
		case "display":
			m.displaySampled()
		}
	}
	if insets {
		m.elm.applyAbsoluteInsets(m.base)
	}
}

func (m *elementMotion) displaySampled() {
	e := m.elm
	hidden := e.presentedDisplayNone()
	if e.Stylizer.motionHiddenLast != hidden && m.doc.motion.ticking {
		m.doc.motion.displayChanges = append(m.doc.motion.displayChanges, e)
	}
	e.Stylizer.motionHiddenLast = hidden
}
func (m *elementMotion) defersInset(name string, v style.Values) bool {
	switch name {
	case "left", "right", "top", "bottom":
		return m.elm.UI.Layout().Positioning() == ui.PositioningAbsolute && m.elm.defersAbsoluteInset(style.Rule{Property: name, Values: v})
	}
	return false
}
func (m *elementMotion) prepareKey(name string, values style.Values, inherited bool) motionValue {
	// These keyframes follow changes to the parent's font size or color during playback.
	if inherited {
		switch name {
		case "font-size":
			values = inheritedFontSize
		case "color":
			values = initialValues("color")
		}
	}
	v := compileMotionValue(name, values)
	if processor, ok := LinkedPropertyMap[name].(interface {
		PrepareMotion(*ui.Panel, *Element, style.Values, *engine.Host) func()
	}); ok && m.elm.UIPanel != nil {
		v.prepared = processor.PrepareMotion(m.elm.UIPanel, m.elm, v.raw, m.elm.UI.Host())
	}
	return v
}

func (m *elementMotion) keyframeValue(name string, values style.Values) motionValue {
	var inherited bool
	switch values.Keyword() {
	case "initial", "unset", "inherit":
		values, _, inherited = m.baseDeclaration(name, []style.Rule{{Property: name, Values: values}})
	}
	return m.prepareKey(name, values, inherited)
}

func (m *elementMotion) bindTracks(k *style.Keyframes) []playbackTrack {
	out := make([]playbackTrack, 0, len(k.Tracks))
	for _, t := range k.Tracks {
		if LinkedPropertyMap[t.Property] == nil {
			continue
		}
		p := m.property(t.Property)
		m.refresh(p)
		track := playbackTrack{property: t.Property, keys: make([]motionKey, len(t.Points))}
		for i, key := range t.Points {
			v := p.under
			v.underlying = true
			if len(key.Values) > 0 {
				v = m.keyframeValue(t.Property, key.Values)
			}
			track.keys[i] = motionKey{offset: key.Offset, value: v, ease: key.Ease, ownEase: key.HasEase, composite: key.Composite, ownComposite: key.HasComposite}
		}
		out = append(out, track)
	}
	return out
}

func (m *elementMotion) bindAnimations(specs []style.MotionSpec) {
	d := m.doc
	old := m.animations
	next := make([]*motionEffect, len(specs))
	for i := len(specs) - 1; i >= 0; i-- {
		s := specs[i]
		if s.Name == "none" {
			continue
		}
		k := d.findTimeline(m.elm, s.Name)
		if k == nil {
			continue
		}
		var f *motionEffect
		for j := len(old) - 1; j >= 0; j-- {
			if old[j] != nil && old[j].spec.Name == s.Name {
				f = old[j]
				old[j] = nil
				break
			}
		}
		if f == nil {
			f = d.newEffect(m)
		} else if f.spec.Paused != s.Paused {
			if s.Paused {
				f.pauseAt = d.animationTime
			} else {
				f.start += d.animationTime - f.pauseAt
			}
		}
		f.spec = s
		if f.timeline != k {
			f.timeline = k
			f.tracks = m.bindTracks(k)
		} else {
			// Only implicit endpoints depend on a restyle of the element. Authored
			// points and their compiled paint data can keep their original storage.
			for j := range f.tracks {
				track := &f.tracks[j]
				p := m.property(track.property)
				for n := range track.keys {
					v := &track.keys[n].value
					if v.underlying && !sameMotionValue(*v, p.under) {
						*v = p.under
						v.underlying = true
					}
				}
			}
		}
		next[i] = f
	}
	for _, f := range old {
		if f != nil {
			f.cancel()
		}
	}
	m.animations = slices.DeleteFunc(next, func(f *motionEffect) bool { return f == nil })
	for _, f := range m.animations {
		f.sample(d.animationTime, d.animationFrozen)
	}
}

func (m *elementMotion) animates(name string) bool {
	for _, f := range m.animations {
		if f.applies {
			for i := range f.tracks {
				if f.tracks[i].property == name {
					return true
				}
			}
		}
	}
	return false
}

// Calculate the style-change endpoints with the previous animation list at
// the current time. Changing an animation alone cannot start a transition.
func (m *elementMotion) animatedTarget(name string, base motionValue, important bool) motionValue {
	if important {
		return base
	}
	var scratch *motionStack
	a, b, t := m.animationInterval(name, &base, &scratch)
	if a != nil {
		return m.elm.snapshotMotion(name, a, b, t, nil)
	}
	return base
}

func (m *elementMotion) bindTransitions(before []style.Rule, specs []style.MotionSpec, first bool) {
	d := m.doc
	var inherited []inheritedTarget
	for i := range motionProperties {
		descriptor := &motionProperties[i]
		name := descriptor.name
		if descriptor.kind == discreteMotion {
			continue
		}
		spec := descriptor.transition(specs)
		idx := slices.IndexFunc(m.transitions, func(f *motionEffect) bool { return f.spec.Name == name })
		var old *motionEffect
		if idx >= 0 {
			old = m.transitions[idx]
		}
		if old == nil && spec == nil {
			continue
		}
		target, nextImportant, dependent := m.baseDeclaration(name, m.base)
		if dependent && spec != nil {
			inherited = append(inherited, inheritedTarget{name, target, nextImportant})
		}
		if first && old == nil {
			continue
		}
		from, prevImportant := m.baseValue(name, before)
		for _, prev := range m.inherited {
			if prev.name == name {
				from, prevImportant = compileMotionValue(name, prev.value), prev.important
				break
			}
		}
		to := compileMotionValue(name, target)
		if old == nil && prevImportant == nextImportant && sameMotionValue(from, to) {
			continue
		}
		// An uninterrupted animation owns both style-change values. A base
		// restyle changes its composite immediately without creating a transition.
		if old == nil && !prevImportant && !nextImportant && m.animates(name) {
			continue
		}
		from = m.animatedTarget(name, from, prevImportant)
		to = m.animatedTarget(name, to, nextImportant)
		reverseStart := from
		shortening := 1.
		if old != nil {
			if spec != nil && sameMotionValue(old.tracks[0].keys[1].value, to) {
				continue
			}
			if !old.ended && spec != nil {
				if p := m.override(name); p != nil {
					from = m.elm.snapshotMotion(name, p.left, p.right, p.fraction, p.shown)
					reverseStart = from
				}
				if sameMotionValue(to, old.reverseStart) {
					shortening = min(1, math.Abs(old.spec.Ease.At(old.progress, false)*old.shortening+1-old.shortening))
					reverseStart = old.tracks[0].keys[1].value
				}
			}
			old.cancel()
			m.transitions = slices.Delete(m.transitions, idx, idx+1)
		}
		if spec == nil || first || sameMotionValue(from, to) || from.kind != to.kind || from.kind == discreteMotion || from.kind == displayMotion && !spec.AllowDiscrete {
			continue
		}
		s := *spec
		s.Name = name
		s.Iterations = 1
		s.Fill = "backwards"
		s.Duration *= shortening
		if s.Delay < 0 {
			s.Delay *= shortening
		}
		if s.Duration+s.Delay <= 0 {
			continue
		}
		p := m.property(name)
		m.refresh(p)
		f := d.newEffect(m)
		f.spec, f.transition, f.reverseStart, f.shortening = s, true, reverseStart, shortening
		f.tracks = []playbackTrack{{property: name, keys: []motionKey{{offset: 0, value: from}, {offset: 1, value: to}}}}
		m.transitions = append(m.transitions, f)
		if !d.animationFrozen {
			f.emit("", "transitionrun", min(max(0, -s.Delay), s.Duration))
		}
		f.sample(d.animationTime, d.animationFrozen)
	}
	m.inherited = inherited
}

func ruleValues(rules []style.Rule, name string) style.Values {
	for _, r := range rules {
		if r.Property == name {
			return r.Values
		}
	}
	return nil
}

func displayNone(rules []style.Rule) bool { return ruleValues(rules, "display").Keyword() == "none" }

func (d *Document) refreshDescendantMotion(parent *Element) {
	visit := func(e *Element) {
		if e == nil {
			return
		}
		if e.UI != nil && e.Stylizer.styled {
			rules := e.Stylizer.computedRules()
			d.reconcileMotion(e, rules, rules, false)
		}
		d.refreshDescendantMotion(e)
	}
	for _, e := range parent.Children {
		visit(e)
	}
	for _, e := range parent.Generated {
		visit(e)
	}
	for _, e := range parent.progressParts {
		visit(e)
	}
}
func (e *Element) motionParent() *Element {
	if owner := e.GeneratedOwner.Value(); owner != nil {
		return owner
	}
	return e.Parent.Value()
}

func (e *Element) presentedDisplayNone() bool {
	if m := e.Stylizer.motion; m != nil {
		if p := m.override("display"); p != nil {
			return p.shown.Keyword() == "none"
		}
	}
	return e.cssValues("display", false).Keyword() == "none"
}
func (e *Element) motionAncestorHidden() bool {
	var root *Element
	for p := e; p != nil; p = p.motionParent() {
		root = p
		if p != e && p.presentedDisplayNone() {
			return true
		}
	}
	d := e.doc.Value()
	return d != nil && d.domRoot != nil && root != d.domRoot
}

// Explicit inheritance of an animation longhand uses the parent's cascade,
// including declarations expanded from its animation or transition shorthand.
func (e *Element) inheritedMotionControls(rules []style.Rule) []style.Rule {
	var out []style.Rule
	for i, r := range rules {
		if !style.IsMotionControl(r.Property) || r.Values.Keyword() != "inherit" {
			continue
		}
		if out == nil {
			out = slices.Clone(rules)
		}
		out[i].Values = nil
		for p := e.Parent.Value(); p != nil; p = p.Parent.Value() {
			source := p.Stylizer.computedRules()
			if p.UI == nil {
				source = style.ComputeLonghands(p.Stylizer.styleRules)
			}
			var v style.Values
			for _, parentRule := range source {
				if parentRule.Property == r.Property {
					v = parentRule.Values
					break
				}
			}
			if v.Keyword() != "inherit" {
				out[i].Values = v
				break
			}
		}
	}
	if out != nil {
		return out
	}
	return rules
}

func (d *Document) reconcileMotion(e *Element, before, next []style.Rule, first bool) {
	if e.UI == nil || d.motionDestroyed {
		return
	}
	m := e.Stylizer.motion
	if m == nil && !slices.ContainsFunc(next, func(r style.Rule) bool { return style.IsMotionControl(r.Property) }) {
		parent := e.motionParent()
		e.Stylizer.motionHiddenLast = displayNone(next) || parent != nil && parent.Stylizer.motionHiddenLast
		return
	}
	if m == nil {
		m = &elementMotion{doc: d, elm: e}
		e.Stylizer.motion = m
	}
	// Motion writes declared properties between layout passes.
	e.Stylizer.settled = settledStyle{}
	m.depth = 0
	for parent := e.motionParent(); parent != nil; parent = parent.motionParent() {
		m.depth++
	}
	m.base = next
	for _, p := range m.props {
		m.refresh(p)
	}
	var transitions, animations []style.MotionSpec
	ancestorHidden := e.motionAncestorHidden()
	targetHidden := displayNone(next)
	first = first || e.Stylizer.motionHiddenLast
	// An already running entry survives an unrelated restyle during its delay.
	if p := m.override("display"); p != nil && !targetHidden && !displayNone(before) {
		first = false
	}
	if !ancestorHidden && (!targetHidden || !first) {
		controls := e.inheritedMotionControls(next)
		transitions = style.MotionList(controls, true)
		animations = style.MotionList(controls, false)
	}
	displaySpec := motionProperties[propertyIndex["display"]].transition(transitions)
	if targetHidden && (displaySpec == nil || !displaySpec.AllowDiscrete || displaySpec.Duration+displaySpec.Delay <= 0) {
		transitions = nil
		animations = nil
	}
	if first && !targetHidden && !ancestorHidden && len(transitions) > 0 && len(d.style.StartingGroups) > 0 {
		if z, ok := d.stylizer.(interface {
			StartingRules(style.StyleSheet, *Element) []style.Rule
		}); ok {
			var start []style.Rule
			for _, r := range z.StartingRules(d.style, e) {
				if r.Invocation.Matches(e.Stylizer.currentState) {
					r.Invocation = style.RuleInvokeImmediate
					start = append(start, r)
				}
			}
			before = style.ComputeLonghands(start)
			first = false
		}
	}
	m.bindTransitions(before, transitions, first)
	if targetHidden && !slices.ContainsFunc(m.transitions, func(f *motionEffect) bool { return f.applies && f.spec.Name == "display" }) {
		m.bindTransitions(before, nil, true)
		animations = nil
	}
	m.bindAnimations(animations)
	slices.SortStableFunc(m.props, func(a, b *motionProperty) int {
		order := func(name string) int {
			switch name {
			case "font-size":
				return -2
			case "color":
				return -1
			case "width", "height":
				return 1
			case "transform", "rotate", "scale", "translate":
				return 2
			}
			return 0
		}
		return cmp.Compare(order(a.name), order(b.name))
	})
	d.markMotion(m)
	d.flushMotion()
	e.Stylizer.motionHiddenLast = ancestorHidden || e.presentedDisplayNone()
	d.syncMotionClock()
	if len(m.animations)+len(m.transitions) == 0 {
		delete(d.motion.elements, e)
		if len(m.inherited) == 0 {
			e.Stylizer.motion = nil
		}
	} else {
		if d.motion.elements == nil {
			d.motion.elements = make(map[*Element]*elementMotion)
		}
		d.motion.elements[e] = m
	}
}

// ReleaseUI runs at pool reclamation. A queued cancellation can still
// identify its DOM target after the underlying slot has been reused.
func (s *ElementLayoutStylizer) ReleaseUI(u *ui.UI) {
	s.settled = settledStyle{}
	s.ReleaseStyle()
	if e := s.element.Value(); e != nil && e.UI == u {
		e.UI = nil
		e.UIPanel = nil
	}
}

func (s *ElementLayoutStylizer) ReleaseStyle() {
	e := s.element.Value()
	if e == nil {
		return
	}
	d := e.doc.Value()
	if d == nil {
		return
	}
	if m := s.motion; m != nil {
		for _, f := range m.animations {
			f.cancel()
		}
		for _, f := range m.transitions {
			f.cancel()
		}
		delete(d.motion.elements, e)
		s.motion = nil
		d.flushMotion()
		d.syncMotionClock()
	}
	d.releaseMotionListeners(e)
}
