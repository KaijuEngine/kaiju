/******************************************************************************/
/* label_selection.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"time"
	"unicode"

	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// labelMultiClickTime is the window in which consecutive clicks on a
// selectable label count as a double/triple click.
const labelMultiClickTime = 300 * time.Millisecond

// defaultLabelSelectionColor is the selection highlight painted behind
// selected text: a translucent yellow (like the input box's highlight) that
// reads clearly on both dark and light backdrops. It is drawn as uniform
// per-line rects through the UI panel material, so translucency blends
// naturally with whatever is behind the text.
var defaultLabelSelectionColor = matrix.NewColor(1, 0.9, 0.25, 0.5)

// labelSelectionEventIds holds the event handler ids installed by
// SetSelectable so they can be removed again by SetSelectable(false).
type labelSelectionEventIds struct {
	enter, exit, down, miss, click events.Id
}

// SetSelectable enables text selection on this label: an ibeam cursor on
// hover, click/drag selection with a per-glyph highlight box, double-click
// word selection, triple-click select-all, and Ctrl/Cmd+C to copy the
// selected text (Ctrl/Cmd+A selects all while the label is hovered or has a
// selection). Opt-in per label, or document-wide through the CSS
// user-select property. Plain labels are unchanged and pay no per-frame
// cost.
//
// While a selectable label is under the cursor it consumes Down/Click, so a
// parent button (or other interactive panel) does not also activate — that is
// what makes selecting text inside interactive parents possible.
func (label *Label) SetSelectable(selectable bool) {
	ld := label.LabelData()
	if ld.selectable == selectable {
		return
	}
	ld.selectable = selectable
	if selectable {
		label.installSelectionHooks()
	} else {
		label.ClearSelection()
		label.removeSelectionHooks()
	}
	label.syncSelectionWatch()
}

func (label *Label) IsSelectable() bool { return label.LabelData().selectable }

// SetSelectionColor sets the highlight color painted behind selected text.
// The highlight is drawn as translucent uniform rects (one per line), so any
// alpha blends naturally with the backdrop.
func (label *Label) SetSelectionColor(color matrix.Color) {
	ld := label.LabelData()
	if ld.selectionColor.Equals(color) {
		return
	}
	ld.selectionColor = color
	label.applySelectionColors()
}

// SelectedText returns the full label text when the selection covers every
// rendered character, including any ellipsis. Partial selections copy only
// the highlighted characters. An empty selection returns "".
func (label *Label) SelectedText() string {
	ld := label.LabelData()
	if ld.selStart == ld.selEnd {
		return ""
	}
	visible := label.selectionText()
	if ld.selStart == 0 && ld.selEnd >= editableTextRuneCount(visible) {
		return ld.text
	}
	return editableTextSlice(visible, ld.selStart, ld.selEnd)
}

// SelectAll selects the label's entire (rendered) text.
func (label *Label) SelectAll() {
	label.setSelection(0, editableTextRuneCount(label.selectionText()))
}

// SelectWordAt selects the word containing the given rune index. An index on
// whitespace (or at the end of the text) selects the word that ends there.
func (label *Label) SelectWordAt(index int) {
	start, end := labelWordRange(label.selectionText(), index)
	label.setSelection(start, end)
}

// ClearSelection drops the current selection highlight.
func (label *Label) ClearSelection() { label.setSelection(0, 0) }

// selectionText returns the string selection indices refer to: the rendered
// string once glyphs have been built, else the label text (pre-render).
func (label *Label) selectionText() string {
	ld := label.LabelData()
	if ld.renderedText != "" {
		return ld.renderedText
	}
	return ld.text
}

func (label *Label) setSelection(start, end int) {
	ld := label.LabelData()
	start, end = editableTextNormalizeSelection(label.selectionText(), start, end)
	if ld.selStart == start && ld.selEnd == end {
		return
	}
	ld.selStart, ld.selEnd = start, end
	label.syncSelectionWatch()
	label.applySelectionColors()
	// Color-only dirty: re-upload the instance colors without a glyph
	// rebuild (the same mechanism SetColor uses).
	label.Base().SetDirty(DirtyTypeColorChange)
}

// syncSelectionWatch has a selectable label watch the misses of presses
// while its selection is not the cleared one, 0 to 0, which is when its miss
// handler changes it.
func (label *Label) syncSelectionWatch() {
	ld := label.LabelData()
	label.Base().setMissWatch(missWatchSelection, ld.selectable && (ld.selStart != 0 || ld.selEnd != 0))
}

// installSelectionHooks registers the pointer event handlers and the copy
// keyboard callback. Handlers are only registered once; SetSelectable(false)
// removes them again.
func (label *Label) installSelectionHooks() {
	ld := label.LabelData()
	if ld.selHooksSet {
		return
	}
	ld.selHooksSet = true
	base := label.Base()
	ld.selEvtIds.enter = base.AddEvent(EventTypeEnter, base.enterTextCursor)
	ld.selEvtIds.exit = base.AddEvent(EventTypeExit, base.releaseTextCursor)
	ld.selEvtIds.down = base.AddEvent(EventTypeDown, label.onSelectDown)
	ld.selEvtIds.miss = base.AddStateMissEvent(label.ClearSelection)
	// An empty click handler consumes Click so a selectable label inside a
	// button (or any interactive parent) does not activate it on release
	// while the user is selecting text.
	ld.selEvtIds.click = base.AddEvent(EventTypeClick, func() {})
	man := label.man.Value()
	if man == nil {
		return
	}
	host := man.Host
	ld.keyCallbackId = host.Window.Keyboard.AddKeyCallback(label.keyPressed)
	base.AddEvent(EventTypeDestroy, func() {
		host.Window.Keyboard.RemoveKeyCallback(ld.keyCallbackId)
	})
}

func (label *Label) removeSelectionHooks() {
	ld := label.LabelData()
	if !ld.selHooksSet {
		return
	}
	ld.selHooksSet = false
	base := label.Base()
	base.releaseTextCursor()
	base.RemoveEvent(EventTypeEnter, ld.selEvtIds.enter)
	base.RemoveEvent(EventTypeExit, ld.selEvtIds.exit)
	base.RemoveEvent(EventTypeDown, ld.selEvtIds.down)
	base.RemoveEvent(EventTypeMiss, ld.selEvtIds.miss)
	base.RemoveEvent(EventTypeClick, ld.selEvtIds.click)
	if man := label.man.Value(); man != nil {
		man.Host.Window.Keyboard.RemoveKeyCallback(ld.keyCallbackId)
	}
}

// update is the per-frame label entry point (ui.updateFromManager). It runs
// the pointer state machine only for selectable labels; plain labels keep
// the old zero-cost path.
func (label *Label) update(deltaTime float64) {
	label.Base().Update(deltaTime)
	ld := label.LabelData()
	if !ld.selectable || label.man.Value() == nil {
		return
	}
	label.Base().eventUpdates()
	if label.Base().flags.drag() && !label.Base().IsDisabled() {
		idx := label.pointerIndexWithin()
		start, end := labelDragSelection(label.selectionText(),
			ld.dragAnchorStart, ld.dragAnchorEnd, idx)
		label.setSelection(start, end)
	}
}

func (label *Label) onSelectDown() {
	if label.Base().IsDisabled() {
		return
	}
	ld := label.LabelData()
	idx := label.pointerIndexWithin()
	now := time.Now()
	ld.clickCount = labelNextClickCount(ld.clickCount, ld.lastClickTime, now)
	ld.lastClickTime = now
	switch ld.clickCount {
	case 2:
		// The double-clicked word becomes the drag anchor: dragging after a
		// double click extends the selection word-wise (see labelDragSelection).
		start, end := labelWordRange(label.selectionText(), idx)
		ld.dragAnchorStart, ld.dragAnchorEnd = start, end
		label.setSelection(start, end)
	case 3:
		// Triple click anchors on the whole text, so a following drag keeps
		// everything selected.
		ld.dragAnchorStart, ld.dragAnchorEnd = 0, editableTextRuneCount(label.selectionText())
		label.SelectAll()
	default:
		ld.dragAnchorStart, ld.dragAnchorEnd = idx, idx
		label.setSelection(idx, idx)
	}
}

// keyPressed copies the selection (Ctrl/Cmd+C) and selects all (Ctrl/Cmd+A).
// It stays idle while an input or text area has focus so editable elements
// keep exclusive keyboard control.
func (label *Label) keyPressed(keyId int, keyState hid.KeyState) {
	ld := label.LabelData()
	if !ld.selectable || label.Base().IsDisabled() {
		return
	}
	man := label.man.Value()
	if man == nil || man.IsUpdateDisabled() || !label.Base().IsActive() || label.entity.IsDestroyed() {
		return
	}
	if man.Group.IsFocusedOnInput() {
		return
	}
	if keyState != hid.KeyStateDown && keyState != hid.KeyStatePressedAndReleased {
		return
	}
	if !man.Host.Window.Keyboard.HasCtrlOrMeta() {
		return
	}
	switch keyId {
	case hid.KeyboardKeyC:
		if text := label.SelectedText(); text != "" {
			man.Host.Window.CopyToClipboard(text)
		}
	case hid.KeyboardKeyA:
		// Only claim Ctrl+A when the user is interacting with this label;
		// otherwise it belongs to whatever else is on screen.
		if label.Base().flags.hovering() || ld.selStart != ld.selEnd {
			label.SelectAll()
		}
	}
}

// labelNextClickCount advances the double/triple click counter. Clicks
// spaced further apart than labelMultiClickTime restart at a single click,
// and a fourth click wraps back to a single click.
func labelNextClickCount(current int, lastClickTime, now time.Time) int {
	if now.Sub(lastClickTime) > labelMultiClickTime {
		return 1
	}
	current++
	if current > 3 {
		current = 1
	}
	return current
}

// labelWordRange returns the rune index range of the word containing index.
// An index on whitespace (or at the end of the text) selects the word that
// ends at that index.
func labelWordRange(text string, index int) (int, int) {
	count := editableTextRuneCount(text)
	index = editableTextClamp(index, 0, count)
	runes := []rune(text)
	if index >= count || unicode.IsSpace(runes[index]) {
		start := editableTextWordBoundary(text, index, -1)
		return start, index
	}
	start := editableTextWordBoundary(text, index, -1)
	end := editableTextWordBoundary(text, index+1, 1)
	return start, end
}

// labelDragSelection computes the selection for a drag frame. A single-click
// anchor (anchorStart == anchorEnd) extends rune-wise from the anchor. A word
// anchor (a double-clicked word, anchorStart < anchorEnd) keeps the anchor
// word selected and extends word-wise: dragging before the anchor selects
// back to the start of the word under the cursor, dragging after it selects
// through the end of that word, and hovering back inside the anchor word
// collapses to just the anchor word. Vertical dragging lands on whatever
// rune the cursor is over (nearest line), so the range between the anchor
// and the cursor is selected either way.
func labelDragSelection(text string, anchorStart, anchorEnd, idx int) (int, int) {
	if anchorStart == anchorEnd {
		return min(anchorStart, idx), max(anchorStart, idx)
	}
	if idx <= anchorStart {
		return editableTextWordBoundary(text, idx, -1), anchorEnd
	}
	if idx >= anchorEnd {
		return anchorStart, editableTextWordBoundary(text, idx+1, 1)
	}
	return anchorStart, anchorEnd
}

// pointerIndexWithin maps the window cursor to a rune index in the label's
// rendered text. It hit-tests the baked glyph instances, so it follows word
// wrap, justify, baseline, letter spacing, and ellipsis exactly as rendered.
// The instances are rebuilt from the label's world matrix each time it
// paints (see paintTextEffects), so they follow moves of the label and of
// its ancestors. A scroll that the renderer applies does not paint the
// label again, so the cursor is moved back by the scroll since then.
func (label *Label) pointerIndexWithin() int {
	ld := label.LabelData()
	if len(ld.runeInstances) == 0 {
		return 0
	}
	man := label.man.Value()
	if man == nil {
		return 0
	}
	// Glyph boxes are recorded before ancestor CSS transforms. Undo the
	// paint transform so a drag follows the text in translated dialogs.
	base := label.Base()
	x, y, ok := localPaintPoint(base.applyPaintTransform(matrix.Mat4Identity()), base.cursorPos(&man.Host.Window.Cursor))
	if !ok {
		return 0
	}
	pos := matrix.Vec2{x, y}.Add(ld.runeOffset).Subtract(base.scrollContentOffset())
	return labelSelectionIndex(label.selectionText(), ld.runeInstances, pos)
}

// labelHitLine is one visual line of baked glyph instances (world space:
// UI camera space, window-center origin, y-up).
type labelHitLine struct {
	start, end int // instance index range [start, end)
	centerY    float32
	halfHeight float32
	top        float32
	bottom     float32
	left       float32
	right      float32
}

func labelAbsF32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// labelHitLines groups consecutive glyph instances into visual lines.
// Instances are in render order and share an exact y center per line, while
// wrapped lines sit a full line advance apart, so a tolerance of the
// combined half heights cleanly separates them.
func labelHitLines(instances []*glyphBox) []labelHitLine {
	lines := make([]labelHitLine, 0, 4)
	for i, inst := range instances {
		cx := inst.Model[12]
		cy := inst.Model[13]
		hw := labelAbsF32(float32(inst.Model[0])) * 0.5
		hh := labelAbsF32(float32(inst.Model[5])) * 0.5
		if n := len(lines); n > 0 &&
			labelAbsF32(float32(cy-matrix.Float(lines[n-1].centerY))) <= hh+lines[n-1].halfHeight {
			l := &lines[n-1]
			l.end = i + 1
			l.top = max(l.top, float32(cy+matrix.Float(hh)))
			l.bottom = min(l.bottom, float32(cy-matrix.Float(hh)))
			l.left = min(l.left, float32(cx-matrix.Float(hw)))
			l.right = max(l.right, float32(cx+matrix.Float(hw)))
			continue
		}
		lines = append(lines, labelHitLine{
			start: i, end: i + 1,
			centerY: float32(cy), halfHeight: hh,
			top: float32(cy + matrix.Float(hh)), bottom: float32(cy - matrix.Float(hh)),
			left: float32(cx - matrix.Float(hw)), right: float32(cx + matrix.Float(hw)),
		})
	}
	return lines
}

// labelSelectionIndex maps a point (UI camera space: window-center origin,
// y-up) to a rune index in text using the label's baked glyph instances.
// Within a line, the first glyph whose center is right of the point wins
// (the same midpoint rule PointOffsetWithin applies); past the end of a line
// selects up to the line's last rune. The point's y picks the containing
// line, or the nearest one, so dragging above/below the text clamps to the
// first/last line.
func labelSelectionIndex(text string, instances []*glyphBox, point matrix.Vec2) int {
	if len(instances) == 0 {
		return 0
	}
	lines := labelHitLines(instances)
	line := &lines[0]
	bestDist := matrix.FloatMax
	for li := range lines {
		l := &lines[li]
		d := matrix.Float(0)
		if point.Y() > matrix.Float(l.top) {
			d = point.Y() - matrix.Float(l.top)
		} else if point.Y() < matrix.Float(l.bottom) {
			d = matrix.Float(l.bottom) - point.Y()
		}
		if d < bestDist {
			bestDist = d
			line = l
		}
	}
	if point.X() <= matrix.Float(line.left) {
		return labelRuneIndexOfInstance(text, line.start)
	}
	for i := line.start; i < line.end; i++ {
		if point.X() < instances[i].Model[12] {
			return labelRuneIndexOfInstance(text, i)
		}
	}
	return labelRuneIndexOfInstance(text, line.end)
}

// labelRuneIndexOfInstance converts a glyph instance index to its rune index
// in text. BuildGlyphDraws emits one instance per rune except '\n', so the
// walk counts every rune but only advances the instance counter on rendered
// ones. An instance index of len(instances) maps to the index just past the
// last rendered rune.
func labelRuneIndexOfInstance(text string, instanceIndex int) int {
	inst, runeIdx := 0, 0
	for _, r := range text {
		if r != '\n' {
			if inst == instanceIndex {
				return runeIdx
			}
			inst++
		}
		runeIdx++
	}
	return runeIdx
}

// labelInstanceRange maps a rune index range (over the full rune sequence,
// including '\n') to glyph instance indices. See labelRuneIndexOfInstance.
func labelInstanceRange(text string, runeStart, runeEnd int) (int, int) {
	inst, runeIdx, instStart, instEnd := 0, 0, -1, -1
	for _, r := range text {
		// The end boundary is checked on every rune (including '\n') so a
		// range ending at a newline stops before it.
		if runeIdx == runeEnd && instEnd < 0 {
			instEnd = inst
		}
		if r != '\n' {
			if runeIdx == runeStart && instStart < 0 {
				instStart = inst
			}
			inst++
		}
		runeIdx++
	}
	if instStart < 0 {
		instStart = inst
	}
	if instEnd < 0 {
		instEnd = inst
	}
	return instStart, instEnd
}

// selectionScissor returns the same world-space clip rect the glyph
// instances carry, so the highlight is clipped exactly like the text.
func (label *Label) selectionScissor() matrix.Vec4 {
	s := label.Base().selfScissor()
	if label.entity.Parent != nil {
		s = FirstOnEntity(label.entity.Parent).childScissor()
	}
	return s
}

func (label *Label) applySelectionColors() {
	ld := label.LabelData()
	first, last := labelInstanceRange(label.selectionText(), ld.selStart, ld.selEnd)
	ld.highlightRects = labelSelectionRects(ld.runeInstances, first, last)
}

// labelSelectionRects computes one uniform highlight rect per selected line
// from the baked glyph instances. Rects are world-space (x0, yBottom, x1,
// yTop). The height is shared by every rect (the tallest glyph in the label),
// so multi-line selections read as one uniform block instead of ragged
// per-glyph ink boxes.
func labelSelectionRects(instances []*glyphBox, instStart, instEnd int) []matrix.Vec4 {
	rects := make([]matrix.Vec4, 0, 2)
	if instStart >= instEnd || len(instances) == 0 {
		return rects
	}
	maxH := float32(0)
	for _, inst := range instances {
		maxH = max(maxH, labelAbsF32(float32(inst.Model[5])))
	}
	if maxH <= 0 {
		maxH = 1
	}
	for _, line := range labelHitLines(instances) {
		s := max(line.start, instStart)
		e := min(line.end, instEnd)
		if s >= e {
			continue
		}
		first := instances[s]
		last := instances[e-1]
		x0 := first.Model[12] - matrix.Float(labelAbsF32(float32(first.Model[0]))*0.5)
		x1 := last.Model[12] + matrix.Float(labelAbsF32(float32(last.Model[0]))*0.5)
		rects = append(rects, matrix.NewVec4(
			x0, line.centerY-maxH*0.5, x1, line.centerY+maxH*0.5))
	}
	return rects
}

func (l *Label) paintTextEffects(man *Manager) {
	d := l.LabelData()
	if !d.selectable && d.decoration == nil {
		return
	}
	// The native glyph mesh spans (0,0)..(1,1). Convert each world-space
	// ink box to the center-based geometry used by selection and decoration.
	used := 0
	for _, sd := range d.runeShaderData {
		m := matrix.Mat4Multiply(sd.InitModel, l.entity.Transform.WorldMatrix())
		m[12] += (m[0] + m[4]) / 2
		m[13] += (m[1] + m[5]) / 2
		if used == len(d.runeInstances) {
			d.runeInstances = append(d.runeInstances, new(glyphBox))
		}
		d.runeInstances[used].Model = m
		used++
	}
	d.runeInstances = d.runeInstances[:used]
	d.runeOffset = man.native.space.offset
	z := l.entity.Transform.WorldPosition().Z()
	l.applySelectionColors()
	for _, r := range d.highlightRects {
		m := matrix.Mat4Identity()
		m.Scale(matrix.Vec3{r.Z() - r.X(), r.W() - r.Y(), 1})
		m.Translate(matrix.Vec3{(r.X() + r.Z()) / 2, (r.Y() + r.W()) / 2, z - .001})
		l.Base().paintQuad(man, nil, m, d.selectionColor)
	}
	l.prepareDecoration(man)
}
