package document

import (
	"cmp"
	"slices"

	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/lua"
)

type CSSEventType string

const (
	AnimationStart     CSSEventType = "animationstart"
	AnimationIteration CSSEventType = "animationiteration"
	AnimationEnd       CSSEventType = "animationend"
	AnimationCancel    CSSEventType = "animationcancel"
	TransitionRun      CSSEventType = "transitionrun"
	TransitionStart    CSSEventType = "transitionstart"
	TransitionEnd      CSSEventType = "transitionend"
	TransitionCancel   CSSEventType = "transitioncancel"
)

func (t CSSEventType) valid() bool {
	switch t {
	case AnimationStart, AnimationIteration, AnimationEnd, AnimationCancel, TransitionRun, TransitionStart, TransitionEnd, TransitionCancel:
		return true
	}
	return false
}

// CSSEventTarget is an element or document on the bubbling event path.
type CSSEventTarget interface {
	AddEventListener(CSSEventType, func(CSSEvent)) events.Id
	RemoveEventListener(CSSEventType, events.Id)
}

// CSSEvent is delivered after UI workers finish. ElapsedTime is in seconds
// of active playback. For a generated box Target is its owner and PseudoElement
// is the corresponding CSS selector, such as "::before".
type CSSEvent struct {
	Type                                       CSSEventType
	Target                                     *Element
	CurrentTarget                              CSSEventTarget
	AnimationName, PropertyName, PseudoElement string
	ElapsedTime                                float64
}
type cssListener struct {
	id     events.Id
	kind   CSSEventType
	call   func(CSSEvent)
	luaRef int
}
type pendingCSSEvent struct {
	event CSSEvent
	path  []*Element
	at    float64
}
type cssEventRegistry struct {
	next              events.Id
	listeners         map[*Element][]cssListener // nil key is the document
	pending, dispatch []pendingCSSEvent
	retired           []*Element
	scheduled         bool
	deliver           func()
}

func (d *Document) addListener(e *Element, t CSSEventType, fn func(CSSEvent), ref int) events.Id {
	if d.motionDestroyed || !t.valid() || fn == nil {
		return 0
	}
	reg := &d.motionEvents
	if reg.listeners == nil {
		reg.listeners = make(map[*Element][]cssListener)
	}
	reg.next++
	reg.listeners[e] = append(reg.listeners[e], cssListener{reg.next, t, fn, ref})
	return reg.next
}

func (d *Document) AddEventListener(t CSSEventType, fn func(CSSEvent)) events.Id {
	return d.addListener(nil, t, fn, 0)
}

func (e *Element) AddEventListener(t CSSEventType, fn func(CSSEvent)) events.Id {
	if d := e.doc.Value(); d != nil {
		return d.addListener(e, t, fn, 0)
	}
	return 0
}

func (d *Document) removeListener(e *Element, t CSSEventType, id events.Id) {
	l := d.motionEvents.listeners[e]
	for i, v := range l {
		if v.id == id && v.kind == t {
			d.unref(v)
			l = slices.Delete(l, i, i+1)
			if len(l) == 0 {
				delete(d.motionEvents.listeners, e)
			} else {
				d.motionEvents.listeners[e] = l
			}
			return
		}
	}
}

func (d *Document) unref(l cssListener) {
	if l.luaRef > 0 && d.scriptVM != nil {
		lua.LuaL_Unref(d.scriptVM, lua.LUA_REGISTRYINDEX, l.luaRef)
	}
}

func (d *Document) RemoveEventListener(t CSSEventType, id events.Id) { d.removeListener(nil, t, id) }

func (e *Element) RemoveEventListener(t CSSEventType, id events.Id) {
	if d := e.doc.Value(); d != nil {
		d.removeListener(e, t, id)
	}
}

func (d *Document) queueMotionEvent(f *motionEffect, name string, elapsed float64) {
	if d.motionDestroyed || d.animationFrozen {
		return
	}
	target := f.owner.elm
	ev := CSSEvent{Type: CSSEventType(name), Target: target, ElapsedTime: elapsed}
	if owner := target.GeneratedOwner.Value(); owner != nil {
		ev.PseudoElement = target.Data
		ev.Target = owner
	}
	if f.transition {
		ev.PropertyName = f.spec.Name
	} else {
		ev.AnimationName = f.spec.Name
	}
	path := f.owner.eventPath
	e := ev.Target
	for i := 0; i < len(path) && e != nil; i++ {
		if path[i] != e {
			break
		}
		e = e.Parent.Value()
		if e == nil && i+1 != len(path) {
			path = nil
		}
	}
	if e != nil || len(path) == 0 {
		path = nil
		for e := ev.Target; e != nil; e = e.Parent.Value() {
			path = append(path, e)
		}
		f.owner.eventPath = path
	}
	at := d.animationTime
	switch ev.Type {
	case AnimationStart, TransitionStart, AnimationEnd, AnimationIteration, TransitionEnd:
		at = min(at, f.start+f.spec.Delay+elapsed)
	}
	r := &d.motionEvents
	r.pending = append(r.pending, pendingCSSEvent{ev, path, at})
	if !r.scheduled && d.uiMan != nil && d.uiMan.Host != nil {
		r.scheduled = true
		if r.deliver == nil {
			r.deliver = d.dispatchMotionEvents
		}
		d.uiMan.Host.RunAfterUI(r.deliver)
	}
}

func (d *Document) dispatchMotionEvents() {
	r := &d.motionEvents
	r.scheduled = false
	r.pending, r.dispatch = r.dispatch[:0], r.pending
	slices.SortStableFunc(r.dispatch, func(a, b pendingCSSEvent) int { return cmp.Compare(a.at, b.at) })
	for _, entry := range r.dispatch {
		if d.motionDestroyed || d.animationFrozen {
			break
		}
		ev := entry.event
		for _, e := range entry.path {
			ev.CurrentTarget = e
			d.notifyListeners(e, ev)
		}
		ev.CurrentTarget = d
		d.notifyListeners(nil, ev)
	}
	clear(r.dispatch)
	r.dispatch = r.dispatch[:0]
	// A removal during dispatch can queue cancellation for the next host phase.
	if len(r.pending) > 0 {
		return
	}
	for _, e := range r.retired {
		for _, l := range r.listeners[e] {
			d.unref(l)
		}
		delete(r.listeners, e)
	}
	clear(r.retired)
	r.retired = r.retired[:0]
}

func (d *Document) notifyListeners(e *Element, ev CSSEvent) {
	for _, l := range slices.Clone(d.motionEvents.listeners[e]) {
		if l.kind == ev.Type && slices.ContainsFunc(d.motionEvents.listeners[e], func(v cssListener) bool { return v.id == l.id }) {
			l.call(ev)
		}
	}
}

func (d *Document) releaseMotionListeners(e *Element) {
	r := &d.motionEvents
	if len(r.listeners[e]) == 0 {
		return
	}
	if len(r.pending) > 0 || len(r.dispatch) > 0 {
		r.retired = append(r.retired, e)
		return
	}
	for _, l := range r.listeners[e] {
		d.unref(l)
	}
	delete(r.listeners, e)
}

func (d *Document) destroyMotion() {
	d.motionDestroyed = true
	if d.motion.registered && d.uiMan != nil {
		d.uiMan.SetStyleTimeline(d, false)
	}
	for e := range d.motion.elements {
		e.Stylizer.motion = nil
	}
	for _, e := range d.Elements {
		e.Stylizer.motion = nil
		for _, g := range e.Generated {
			if g != nil {
				g.Stylizer.motion = nil
			}
		}
		for _, g := range e.progressParts {
			if g != nil {
				g.Stylizer.motion = nil
			}
		}
	}
	for _, ls := range d.motionEvents.listeners {
		for _, l := range ls {
			d.unref(l)
		}
	}
	d.motion = documentMotion{}
	d.motionEvents = cssEventRegistry{}
}
