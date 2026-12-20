/******************************************************************************/
/* html_element_layout_stylizer.go                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"errors"
	"slices"
	"strconv"
	"weak"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/rendering"
)

var (
	LinkedPropertyMap    map[string]CSSProperty
	selfDestructingRules = map[string]struct{}{
		"visibility": {},
		"display":    {},
	}
	panelOnlyProperties = map[string]struct{}{
		"width":        {},
		"height":       {},
		"min-width":    {},
		"max-width":    {},
		"min-height":   {},
		"max-height":   {},
		"aspect-ratio": {},
		"box-sizing":   {},
	}
)

func isPanelOnlyProperty(property string) bool {
	_, ok := panelOnlyProperties[property]
	return ok
}

type CSSProperty interface {
	Key() string
	Process(panel *ui.Panel, elm *Element, values style.Values, host *engine.Host) error
	Sort() int

	StyleImpact() StyleImpact
}

type CSSPropertyResetter interface {
	Reset(panel *ui.Panel, elm *Element, host *engine.Host) error
}

type StyleImpact uint8

const (
	StyleImpactLayout StyleImpact = iota
	StyleImpactPaint
)

type ElementLayoutStylizer struct {
	fontMetrics      ruleFontMetrics
	activeStylesheet string
	element          weak.Pointer[Element]
	styleRules       []style.Rule
	activateEvtId    events.Id
	deactivateEvtId  events.Id
	hoverEvtId       events.Id
	hoverExitEvtId   events.Id
	focusEvt         struct {
		clickId events.Id
		missId  events.Id
		focusId events.Id
		blurId  events.Id
	}
	activeEvt struct {
		enterId events.Id
		downId  events.Id
		upId    events.Id
		exitId  events.Id
	}
	currentState     style.RuleInvoke
	interestedStates style.RuleInvoke
	appliedRules     []style.Rule
	// shared is the rule set behind styleRules, which the element may share
	// with others, and computed its computed style for currentState as last
	// resolved (see computedStyle).
	shared           *ruleSet
	computed         *computedStyle
	settled          settledStyle // the last full style pass
	motion           *elementMotion
	styled           bool
	motionHiddenLast bool
	pendingLayout    bool
	pendingPaint     bool
	// font remembers the font metrics layout last resolved (see fontMemo).
	font fontMemo
}

func (s *ElementLayoutStylizer) HasRule(rule string) bool {
	for i := range s.styleRules {
		if s.styleRules[i].Property == rule {
			return true
		}
	}
	return false
}

// AppliesDefiniteSize reports whether layout sets property, "width" or
// "height", to a length after the min/max constraints are known, clamping it
// itself. The constraint processors then leave the clamp to it: resizing in
// both sets two different sizes each pass when content-box padding separates
// them, and the layout never settles. It is false for an animated element,
// whose motion applies its values after the declarations.
func (s *ElementLayoutStylizer) AppliesDefiniteSize(property string) bool {
	if s.motion != nil {
		return false
	}
	values := ruleValues(s.computedRules(), property)
	return len(values) == 1 && values[0].IsLength() && values[0].Num >= 0
}

// syncRuleBindings subscribes to the events of the pseudo-class states the
// rules now use, and unsubscribes from the states they no longer use. The
// subscriptions a restyle keeps stay in place, so a class change that uses
// the same states subscribes, and allocates, nothing.
func (s *ElementLayoutStylizer) syncRuleBindings(elm *Element) {
	want := style.RuleInvokeImmediate
	for i := range s.styleRules {
		want = want.With(s.styleRules[i].Invocation)
	}
	s.unbindStates(elm, want)
	s.interestedStates = style.RuleInvokeImmediate
	s.bindStates(elm, want)
}

// unbindStates unsubscribes from the events of the hover, focus and active
// states bound earlier that keep, the states still in use, leaves out.
func (s *ElementLayoutStylizer) unbindStates(elm *Element, keep style.RuleInvoke) {
	bindings := elm
	if owner := elm.GeneratedOwner.Value(); owner != nil {
		elm = owner
	}
	if keep&style.RuleInvokeHover == 0 && s.hoverEvtId != 0 {
		elm.UI.RemoveEvent(ui.EventTypeEnter, s.hoverEvtId)
		elm.UI.RemoveEvent(ui.EventTypeExit, s.hoverExitEvtId)
		s.hoverEvtId, s.hoverExitEvtId = 0, 0
	}
	if keep&style.RuleInvokeFocus == 0 && s.focusEvt.focusId != 0 {
		elm.UI.RemoveEvent(ui.EventTypeClick, s.focusEvt.clickId)
		elm.UI.RemoveEvent(ui.EventTypeMiss, s.focusEvt.missId)
		elm.UI.RemoveEvent(ui.EventTypeFocus, s.focusEvt.focusId)
		elm.UI.RemoveEvent(ui.EventTypeBlur, s.focusEvt.blurId)
		s.focusEvt.clickId, s.focusEvt.missId, s.focusEvt.focusId, s.focusEvt.blurId = 0, 0, 0, 0
	}
	if keep&style.RuleInvokeActive == 0 && s.activeEvt.enterId != 0 {
		// The active subscriptions are also listed in the element's
		// UIEventIds, and nothing else is.
		for evtType := range bindings.UIEventIds {
			for _, evtId := range bindings.UIEventIds[evtType] {
				elm.UI.RemoveEvent(evtType, evtId)
			}
			bindings.UIEventIds[evtType] = bindings.UIEventIds[evtType][:0]
		}
		s.activeEvt.enterId, s.activeEvt.exitId, s.activeEvt.downId, s.activeEvt.upId = 0, 0, 0, 0
	}
}

func (s *ElementLayoutStylizer) clearRuleBindings() {
	e := s.element.Value()
	if e == nil {
		return
	}
	bindings := e
	if owner := e.GeneratedOwner.Value(); owner != nil {
		e = owner
	}
	e.UI.RemoveEvent(ui.EventTypeEnter, s.hoverEvtId)
	e.UI.RemoveEvent(ui.EventTypeExit, s.hoverExitEvtId)
	e.UI.RemoveEvent(ui.EventTypeClick, s.focusEvt.clickId)
	e.UI.RemoveEvent(ui.EventTypeMiss, s.focusEvt.missId)
	e.UI.RemoveEvent(ui.EventTypeFocus, s.focusEvt.focusId)
	e.UI.RemoveEvent(ui.EventTypeBlur, s.focusEvt.blurId)
	e.UI.RemoveEvent(ui.EventTypeEnter, s.activeEvt.enterId)
	e.UI.RemoveEvent(ui.EventTypeExit, s.activeEvt.exitId)
	e.UI.RemoveEvent(ui.EventTypeDown, s.activeEvt.downId)
	e.UI.RemoveEvent(ui.EventTypeUp, s.activeEvt.upId)
	for evtType := range bindings.UIEventIds {
		for _, evtId := range bindings.UIEventIds[evtType] {
			e.UI.RemoveEvent(evtType, evtId)
		}
		bindings.UIEventIds[evtType] = bindings.UIEventIds[evtType][:0]
	}
	entity := e.UI.Entity()
	entity.OnActivate.Remove(s.activateEvtId)
	entity.OnDeactivate.Remove(s.deactivateEvtId)
	s.hoverEvtId = 0
	s.hoverExitEvtId = 0
	s.focusEvt.clickId = 0
	s.focusEvt.missId = 0
	s.focusEvt.focusId = 0
	s.focusEvt.blurId = 0
	s.activeEvt.enterId = 0
	s.activeEvt.exitId = 0
	s.activeEvt.downId = 0
	s.activeEvt.upId = 0
	s.activateEvtId = 0
	s.deactivateEvtId = 0
	s.interestedStates = style.RuleInvokeImmediate
}

// ClearRules queues removal of all CSS rules. It intentionally does not clear
// live layout state; that happens only if the computed layout rules differ.
func (s *ElementLayoutStylizer) ClearRules() {
	s.ReplaceRules(nil)
}

// ReplaceRules installs the next cascaded rule set and compares it with the
// last successfully applied computed rules. No UI dirty flag is set here.
func (s *ElementLayoutStylizer) ReplaceRules(next []style.Rule) {
	// Deferred first so it runs last. Restyles also follow element tree changes.
	defer invalidateFontMetrics()
	before := s.lastComputedRules()
	defer s.reconcileStyle(before)
	if sourceRuleListsEqual(s.styleRules, next) {
		s.queueComputedDiff(s.computedRules())
		return
	}
	if elm := s.element.Value(); elm == nil {
		s.clearRuleBindings()
		s.useRuleSet(nil)
	} else {
		rules := make([]style.Rule, 0, len(next))
		for _, r := range next {
			if r, ok := stylizerRule(r); ok {
				rules = append(rules, r)
			}
		}
		s.useRuleSet(internRuleSet(elm.doc.Value(), rules))
		s.syncRuleBindings(elm)
		s.syncValidationState()
	}
	s.queueComputedDiff(s.computedRules())
}

func sourceRuleListsEqual(a, b []style.Rule) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Origin != b[i].Origin || a[i].Important != b[i].Important || a[i].Inline != b[i].Inline || a[i].Specificity != b[i].Specificity || a[i].SourceOrder != b[i].SourceOrder || a[i].Property != b[i].Property || a[i].Invocation != b[i].Invocation || a[i].RawValue != b[i].RawValue ||
			!propertyValuesEqual(a[i].Values, b[i].Values) {
			return false
		}
	}
	return true
}

func (s *ElementLayoutStylizer) AddRule(rule style.Rule) {
	elm := s.element.Value()
	if elm == nil {
		return
	}
	rule, ok := stylizerRule(rule)
	if !ok {
		return
	}
	// Clipped, so appending never writes into a rule set others share.
	s.useRuleSet(internRuleSet(elm.doc.Value(), append(slices.Clip(s.styleRules), rule)))
	s.bindStates(elm, rule.Invocation)
	s.syncValidationState()
	invalidateFontMetrics()
}

// stylizerRule prepares rule for styleRules. It reports false for a property
// without a processor, which the stylizer ignores.
func stylizerRule(rule style.Rule) (style.Rule, bool) {
	p, ok := LinkedPropertyMap[rule.Property]
	if !ok {
		return rule, false
	}
	_, rule.SelfDestruct = selfDestructingRules[rule.Property]
	rule.Sort = p.Sort()
	return rule, true
}

// bindStates subscribes to the events that switch the pseudo-class states in
// invocation on and off, once per state.
func (s *ElementLayoutStylizer) bindStates(elm *Element, invocation style.RuleInvoke) {
	bindings := elm
	if owner := elm.GeneratedOwner.Value(); owner != nil {
		elm = owner
	}
	s.interestedStates = s.interestedStates.With(invocation)
	if invocation&style.RuleInvokeHover != 0 {
		if s.hoverEvtId == 0 {
			s.hoverEvtId = elm.UI.AddEvent(ui.EventTypeEnter, func() {
				s.setState(style.RuleInvokeHover, true)
			})
			s.hoverExitEvtId = elm.UI.AddEvent(ui.EventTypeExit, func() {
				s.setState(style.RuleInvokeHover, false)
			})
		}
	}
	if invocation&style.RuleInvokeFocus != 0 {
		if s.focusEvt.focusId == 0 {
			// Standards-mode controls route keyboard and pointer activation
			// through Group.Focus. A click may itself move focus elsewhere.
			if d := elm.doc.Value(); d == nil || !d.StandardsMode {
				s.focusEvt.clickId = elm.UI.AddEvent(ui.EventTypeClick, func() {
					s.setFocusState(elm.UI, true)
				})
				s.focusEvt.missId = elm.UI.AddStateMissEvent(func() {
					s.setFocusState(elm.UI, false)
				})
			}
			s.focusEvt.focusId = elm.UI.AddEvent(ui.EventTypeFocus, func() {
				s.setFocusState(elm.UI, true)
			})
			s.focusEvt.blurId = elm.UI.AddEvent(ui.EventTypeBlur, func() {
				s.setFocusState(elm.UI, false)
			})
		}
	}
	if invocation&style.RuleInvokeActive != 0 {
		if s.activeEvt.enterId == 0 {
			s.activeEvt.enterId = elm.UI.AddEvent(ui.EventTypeEnter, func() {
				if elm.UI.IsDown() {
					s.setState(style.RuleInvokeActive, true)
				}
			})
			s.activeEvt.downId = elm.UI.AddEvent(ui.EventTypeDown, func() {
				s.setState(style.RuleInvokeActive, true)
			})
			s.activeEvt.upId = elm.UI.AddEvent(ui.EventTypeUp, func() {
				s.setState(style.RuleInvokeActive, false)
			})
			s.activeEvt.exitId = elm.UI.AddEvent(ui.EventTypeExit, func() {
				s.setState(style.RuleInvokeActive, false)
			})
			bindings.UIEventIds[ui.EventTypeEnter] = append(bindings.UIEventIds[ui.EventTypeEnter], s.activeEvt.enterId)
			bindings.UIEventIds[ui.EventTypeDown] = append(bindings.UIEventIds[ui.EventTypeDown], s.activeEvt.downId)
			bindings.UIEventIds[ui.EventTypeUp] = append(bindings.UIEventIds[ui.EventTypeUp], s.activeEvt.upId)
			bindings.UIEventIds[ui.EventTypeExit] = append(bindings.UIEventIds[ui.EventTypeExit], s.activeEvt.exitId)
		}
	}
}

// setFocusState switches the :focus state on or off. Outside standards mode
// a press elsewhere switches it off through a state miss handler on target,
// the element the focus events are bound to (see bindStates), so target
// watches the misses of presses while the state is on. Every stylizer bound
// to target switches its state with the same events, so they agree on
// whether target must watch.
func (s *ElementLayoutStylizer) setFocusState(target *ui.UI, on bool) {
	s.setState(style.RuleInvokeFocus, on)
	if s.focusEvt.missId != 0 {
		target.WatchMisses(s.currentState&style.RuleInvokeFocus != 0)
	}
}

func (s *ElementLayoutStylizer) setState(state style.RuleInvoke, enabled bool) {
	if s.interestedStates&state == 0 {
		return
	}
	elm := s.element.Value()
	if elm == nil {
		return
	}
	next := s.currentState
	if enabled {
		next = next.With(state)
	} else {
		next &^= state
	}
	if next != s.currentState {
		before := s.lastComputedRules()
		s.currentState = next
		s.queueComputedDiff(s.computedRules())
		s.reconcileStyle(before)
		if after := s.computedRules(); displayNone(before) != displayNone(after) || !propertyValuesEqual(ruleValues(before, "color"), ruleValues(after, "color")) || !propertyValuesEqual(ruleValues(before, "font-size"), ruleValues(after, "font-size")) {
			if d := elm.doc.Value(); d != nil {
				d.refreshDescendantMotion(elm)
			}
		}
		invalidateFontMetrics()
	}
}

func (s *ElementLayoutStylizer) reconcileStyle(before []style.Rule) {
	if e := s.element.Value(); e != nil {
		if d := e.doc.Value(); d != nil {
			d.reconcileMotion(e, before, s.computedRules(), !s.styled)
			s.styled = true
		}
	}
}

func (s *ElementLayoutStylizer) syncValidationState() {
	if s.interestedStates&(style.RuleInvokeInvalid|style.RuleInvokeValid) == 0 {
		return
	}
	elm := s.element.Value()
	if elm == nil {
		return
	}
	valid := false
	switch elm.UI.Type() {
	case ui.ElementTypeInput:
		valid = elm.UI.ToInput().IsValid()
	case ui.ElementTypeTextArea:
		valid = elm.UI.ToTextArea().IsValid()
	case ui.ElementTypeSelect:
		valid = !elm.HasAttribute("required") || elm.UI.ToSelect().Value() != ""
	default:
		return
	}
	before := s.currentState
	if valid {
		s.currentState &^= style.RuleInvokeInvalid
		s.currentState = s.currentState.With(style.RuleInvokeValid)
	} else {
		s.currentState &^= style.RuleInvokeValid
		s.currentState = s.currentState.With(style.RuleInvokeInvalid)
	}
	if s.currentState != before {
		invalidateFontMetrics()
	}
}

func (s *ElementLayoutStylizer) ProcessStyle(layout *ui.Layout) []error {
	c := s.computedStyle()
	if c == nil {
		return []error{errors.New("missing element when processing rules")}
	}
	computed, processors := c.rules, c.processors
	// A full layout can consume a class change before ProcessPendingStyle.
	// Reset dropped declarations before replacing the applied rule snapshot.
	var problems []error
	if s.HasPendingStyle() && len(s.appliedRules) > 0 {
		problems = s.resetRemovedRules(layout, computed)
	}
	var apply func(int) bool
	settled := s.settledStyleFor(s.element.Value(), c, layout)
	if settled.computed != nil && settled == s.settled {
		apply = func(i int) bool { return !c.layoutIndependent[i] }
	}
	problems = append(problems, s.processRuleList(layout, computed, processors, apply)...)
	s.settled = settled
	s.appliedRules = computed
	s.pendingLayout = false
	s.pendingPaint = false
	return problems
}

func (s *ElementLayoutStylizer) HasPendingStyle() bool {
	return s.pendingLayout || s.pendingPaint
}

func (s *ElementLayoutStylizer) ProcessPendingStyle(layout *ui.Layout) []error {
	c := s.computedStyle()
	if c == nil {
		return []error{errors.New("missing element when processing rules")}
	}
	computed, processors := c.rules, c.processors
	s.queueComputedDiff(computed)
	if !s.HasPendingStyle() {
		return nil
	}
	problems := make([]error, 0)
	if s.pendingLayout {
		problems = append(problems, s.resetRemovedRules(layout, computed)...)
		if !layout.Ui().IsType(ui.ElementTypeLabel) {
			layout.Ui().ToPanel().ClearLayoutStyles()
		}
		problems = append(problems, s.processRuleList(layout, computed, processors, nil)...)
		s.settled = s.settledStyleFor(s.element.Value(), c, layout)
	} else {
		s.settled = settledStyle{}
		previous := s.appliedRules
		removed, errs := s.resetRemovedPaintRules(layout, previous, computed)
		problems = append(problems, errs...)
		problems = append(problems, s.processRuleList(layout, computed, processors, func(i int) bool {
			return paintRuleChanged(previous, computed, i, removed)
		})...)
	}
	s.appliedRules = computed
	s.pendingLayout = false
	s.pendingPaint = false
	return problems
}

func (s *ElementLayoutStylizer) resetRemovedRules(layout *ui.Layout, computed []style.Rule) []error {
	elm := s.element.Value()
	if elm == nil {
		return []error{errors.New("missing element when resetting rules")}
	}
	problems := make([]error, 0)
	for i := range s.appliedRules {
		property := s.appliedRules[i].Property
		if lastRuleFor(computed, property) >= 0 {
			continue
		}
		if p, ok := LinkedPropertyMap[property]; ok {
			if resetter, ok := p.(CSSPropertyResetter); ok {
				if err := resetter.Reset(layout.Ui().ToPanel(), elm, elm.UI.Host()); err != nil {
					problems = append(problems, err)
				}
			}
		}
	}
	return problems
}

func (s *ElementLayoutStylizer) computedRules() []style.Rule {
	if c := s.computedStyle(); c != nil {
		return c.rules
	}
	return nil
}

// computedStyle returns the element's computed style in its current state,
// or nil without an element. It is shared with every element of the document
// that has identical rules in the same state.
func (s *ElementLayoutStylizer) computedStyle() *computedStyle {
	elm := s.element.Value()
	if elm == nil {
		return nil
	}
	s.syncValidationState()
	if s.shared == nil {
		// The element's rules were never interned: it has none yet, or
		// styleRules was set directly.
		s.useRuleSet(internRuleSet(elm.doc.Value(), s.styleRules))
	}
	if c := s.computed; c == nil || c.state != s.currentState&s.shared.states {
		s.computed = s.shared.computedStyle(s.currentState)
	}
	return s.computed
}

// lastComputedRules returns the computed rules the element last resolved,
// without resolving them for its current state.
func (s *ElementLayoutStylizer) lastComputedRules() []style.Rule {
	if s.computed == nil {
		return nil
	}
	return s.computed.rules
}

// useRuleSet makes rs the element's rules. A nil rs clears them.
func (s *ElementLayoutStylizer) useRuleSet(rs *ruleSet) {
	s.shared, s.computed, s.styleRules = rs, nil, nil
	if rs != nil {
		s.styleRules = rs.rules
	}
}

// ruleProcessors returns the processor of each rule for processRuleList, nil
// for a rule it skips: one without a processor, or a motion control, which
// the motion system applies.
func ruleProcessors(rules []style.Rule) []CSSProperty {
	processors := make([]CSSProperty, len(rules))
	for i := range rules {
		if !style.IsMotionControl(rules[i].Property) {
			processors[i] = LinkedPropertyMap[rules[i].Property]
		}
	}
	return processors
}

// Resolve authored dimensions only after their padding/border/box-sizing.
// Cascade metadata still decides winners; this is processor dependency order.
func styleApplicationOrder(r style.Rule) int {
	switch r.Property {
	case "font-family":
		// The family selects the base face for font-weight and font-style.
		return -1
	case "width", "height":
		return 100
	}
	return r.Sort
}

// processRuleList applies the rules in all to the element, or only those
// apply reports true for when apply isn't nil. processors holds the processor
// of each rule (see ruleProcessors).
func (s *ElementLayoutStylizer) processRuleList(layout *ui.Layout, all []style.Rule, processors []CSSProperty, apply func(i int) bool) []error {
	problems := make([]error, 0)
	elm := s.element.Value()
	if elm == nil {
		return []error{errors.New("missing element when processing rules")}
	}
	host := elm.UI.Host()
	isLabel := layout.Ui().IsType(ui.ElementTypeLabel)
	// Length properties share the same cascade for this pass. Discard the
	// snapshot before any later hover, animation, scale or ancestor change.
	if !isLabel && !s.fontMetrics.valid {
		s.fontMetrics = elm.ruleFontMetrics()
		defer func() { s.fontMetrics = ruleFontMetrics{} }()
	}
	var hasAbsoluteInsets bool
	if !isLabel && host.HasRenderer() && elm.UIPanel != nil {
		face := rendering.FontFace(elm.CSSFontFamily())
		if face == "" {
			face = rendering.FontRegular
		}
		height := elm.CSSLineHeight()
		descent, leading := host.FontCache().CSSLineMetrics(face, elm.CSSFontSize(), height)
		elm.UIPanel.SetInlineMetrics(height, descent, leading, elm.cssUsedDeclaration("vertical-align", "baseline", false), elm.cssUsedDeclaration("text-align", "start", true))
	}
	doc := elm.doc.Value()
	for i, p := range processors {
		if p == nil || apply != nil && !apply(i) {
			continue
		}
		if isLabel && isPanelOnlyProperty(all[i].Property) {
			continue
		}
		if s.motion != nil {
			if s.motion.override(all[i].Property) != nil {
				continue
			}
		}
		var err error
		if layout.Positioning() == ui.PositioningAbsolute && elm.defersAbsoluteInset(all[i]) {
			// Position once after width, height and margins are known. Setting
			// each edge immediately would dirty the box twice on every layout.
			hasAbsoluteInsets = true
		} else {
			s.activeStylesheet = all[i].SourceAsset
			err = p.Process(layout.Ui().ToPanel(), elm, all[i].Values, host)
			s.activeStylesheet = ""
		}
		if doc != nil && doc.StyleTrace != nil && all[i].SourceAsset != "" {
			doc.StyleTrace(all[i], err)
		}
		if err != nil {
			problems = append(problems, err)
		}
	}
	if doc != nil && doc.StandardsMode && (elm.UI.IsType(ui.ElementTypeInput) || elm.UI.IsType(ui.ElementTypeTextArea)) && !s.HasRule("width") && host.HasRenderer() {
		// Replaced controls have an intrinsic inline size even when their
		// initial value is empty. HTML size/cols count character advances.
		attribute := "size"
		if elm.IsTextArea() {
			attribute = "cols"
		}
		cols, _ := strconv.Atoi(elm.Attribute(attribute))
		if cols <= 0 {
			cols = 20
		}
		if face := elm.CSSFontFamily(); face != "" {
			fonts := host.FontCache()
			family, size := rendering.FontFace(face), elm.CSSFontSize()
			width := float32(cols) * fonts.MeasureString(family, "0", size)
			if elm.UI.IsType(ui.ElementTypeInput) {
				width = fonts.CSSInputWidth(family, size, cols)
			}
			elm.UIPanel.DontFitContentWidth()
			layout.ScaleWidth(width + float32(layout.Padding().Horizontal()) + float32(layout.Border().Horizontal()))
		}
	}
	if (elm.UI.IsType(ui.ElementTypeInput) || elm.UI.IsType(ui.ElementTypeSelect)) && !s.HasRule("height") {
		layout.ScaleHeight(max(1, elm.CSSLineHeight()+float32(layout.Padding().Vertical())+float32(layout.Border().Vertical())))
	}
	if elm.UI.IsType(ui.ElementTypeTextArea) && !s.HasRule("height") {
		rows, _ := strconv.Atoi(elm.Attribute("rows"))
		if rows <= 0 {
			rows = 2
		}
		if height := elm.UI.ToTextArea().UserResizeHeight(); height > 0 {
			layout.ScaleHeight(height)
		} else {
			layout.ScaleHeight(float32(rows)*elm.CSSLineHeight() + float32(layout.Padding().Vertical()) + float32(layout.Border().Vertical()))
		}
	}
	if m := s.motion; m != nil {
		for _, p := range m.props {
			if p.overridden {
				if m.defersInset(p.name, p.shown) {
					hasAbsoluteInsets = true
					continue
				}
				if p.output.lastKind == transformMotion {
					p.left, p.right, p.fraction = m.presentation(p)
					p.shown, _ = p.output.write(p.name, elm, p.left, p.right, p.fraction)
				}
				m.applySample(p, p.shown)
			}
		}
	}
	if hasAbsoluteInsets {
		// A paint-only restyle may carry only changed paint rules here.
		elm.applyAbsoluteInsets(s.computedRules())
	}
	elm.layoutDialog()
	return problems
}

func (s *ElementLayoutStylizer) queueComputedDiff(next []style.Rule) {
	layoutChanged, paintChanged := computedRuleDiff(s.appliedRules, next)
	s.pendingLayout = layoutChanged
	s.pendingPaint = paintChanged
	if s.HasPendingStyle() {
		if elm := s.element.Value(); elm != nil && elm.UI != nil {
			elm.UI.StyleChanged()
		}
	}
}

// computedRuleDiff reports whether going from the previous to the next
// computed rules changes layout, paint, or both. Every element runs it on each
// restyle, so it scans the short rule lists instead of indexing them in maps.
func computedRuleDiff(previous, next []style.Rule) (layoutChanged, paintChanged bool) {
	if len(previous) == len(next) && (len(next) == 0 || &previous[0] == &next[0]) {
		return false, false
	}
	changed := func(property string) {
		if propertyChangeImpact(property) == StyleImpactLayout {
			layoutChanged = true
		} else {
			paintChanged = true
		}
	}
	for i := range next {
		property := next[i].Property
		if style.IsMotionControl(property) || lastRuleFor(next, property) != i {
			continue
		}
		if j := lastRuleFor(previous, property); j < 0 || !ruleComputedEqual(previous[j], next[i]) {
			changed(property)
		}
	}
	for i := range previous {
		property := previous[i].Property
		if !style.IsMotionControl(property) && lastRuleFor(next, property) < 0 {
			changed(property)
		}
	}
	return
}

// lastRuleFor returns the index of the rule for property in rules, or -1.
// When rules holds more than one, the last wins.
func lastRuleFor(rules []style.Rule, property string) int {
	for i := len(rules) - 1; i >= 0; i-- {
		if rules[i].Property == property {
			return i
		}
	}
	return -1
}

// resetRemovedPaintRules resets the paint properties that previous set and
// next no longer does. It reports whether there were any.
func (s *ElementLayoutStylizer) resetRemovedPaintRules(layout *ui.Layout, previous, next []style.Rule) (removed bool, problems []error) {
	elm := s.element.Value()
	for i := range previous {
		property := previous[i].Property
		if lastRuleFor(previous, property) != i || lastRuleFor(next, property) >= 0 {
			continue
		}
		p, ok := LinkedPropertyMap[property]
		if !ok || p.StyleImpact() != StyleImpactPaint {
			continue
		}
		removed = true
		if resetter, ok := p.(CSSPropertyResetter); ok && elm != nil {
			if err := resetter.Reset(layout.Ui().ToPanel(), elm, elm.UI.Host()); err != nil {
				problems = append(problems, err)
			}
		}
	}
	return removed, problems
}

// paintRuleChanged reports whether next[i] is the rule that sets a paint
// property in next and previous set that property differently, or at all
// when all is true. next is in processor order, which a paint-only restyle
// applies its changed rules in.
func paintRuleChanged(previous, next []style.Rule, i int, all bool) bool {
	property := next[i].Property
	if lastRuleFor(next, property) != i || propertyChangeImpact(property) != StyleImpactPaint {
		return false
	}
	if all {
		return true
	}
	j := lastRuleFor(previous, property)
	return j < 0 || !ruleComputedEqual(previous[j], next[i])
}

func propertyChangeImpact(property string) StyleImpact {
	p, ok := LinkedPropertyMap[property]
	if !ok {
		return StyleImpactLayout
	}
	return p.StyleImpact()
}

func propertyValuesEqual(a, b style.Values) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !propertyValueEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

func ruleComputedEqual(a, b style.Rule) bool {
	if a.Property != b.Property || len(a.Values) != len(b.Values) {
		return false
	}
	for i := range a.Values {
		if !propertyValueEqual(a.Values[i], b.Values[i]) {
			return false
		}
	}
	return true
}

func propertyValueEqual(a, b style.Value) bool {
	return a.Kind == b.Kind && a.Str == b.Str && a.Num == b.Num && a.Unit == b.Unit && propertyValuesEqual(a.Children, b.Children)
}

func (s *ElementLayoutStylizer) cloneInto(newElm *Element) {
	newElm.Stylizer = ElementLayoutStylizer{
		element: weak.Make(newElm),
	}
	// Bind pseudo-state callbacks only after the stylizer is in its final
	// address. Returning a populated stylizer by value leaves those callbacks
	// pointing at the temporary copy, so cloned elements never update their
	// live hover/focus/active state.
	newElm.Stylizer.ReplaceRules(s.styleRules)
}
