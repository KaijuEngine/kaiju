/******************************************************************************/
/* input.go                                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package ui

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"weak"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

type InputType = int32

const (
	InputTypeDefault = iota
	InputTypeText
	InputTypeNumber
	InputTypePhone
	InputTypeDatetime
	InputTypeEmail
	InputTypePassword
)

const (
	cursorWidth            float32 = 2.0
	cursorBlinkRate        float32 = 0.75
	holdKeyPressedDuration int64   = 500
)

type inputData struct {
	panelData
	label                             *Label
	placeholder                       *Label
	highlight                         *Panel
	cursor                            *Panel
	text                              string
	title                             string
	description                       string
	onUpDown                          events.Event
	cursorOffset                      int
	dragStartClick, cursorBlink       float32
	selectStart, selectEnd, dragStart int
	inputType                         InputType
	inputMode                         string
	required                          bool
	isActive                          bool
	submitOnBlur                      bool
	prevFocusInput                    weak.Pointer[Input]
	nextFocusInput                    weak.Pointer[Input]
	prevFocusElement                  weak.Pointer[UI]
	nextFocusElement                  weak.Pointer[UI]
	labelShift                        float32
	textOnFocus                       string
	lastClickTime                     time.Time
	lastDownTime                      time.Time
}

func (i *inputData) innerPanelData() *panelData { return &i.panelData }

type Input Panel

func (u *UI) ToInput() *Input  { return (*Input)(u) }
func (input *Input) Base() *UI { return (*UI)(input) }

func (input *Input) InputData() *inputData {
	return input.elmData.(*inputData)
}

// Label returns the input's text label. Callers that place an input over
// other art must lift the label's draw sort key above it (glyph batches
// tying with same-key art lose the paint order).
func (input *Input) Label() *Label { return input.InputData().label }

// Placeholder returns the input's placeholder label (same sort-key rule as
// Label).
func (input *Input) Placeholder() *Label { return input.InputData().placeholder }

// Cursor returns the input's cursor panel (same sort-key rule as Label).
func (input *Input) Cursor() *Panel { return input.InputData().cursor }

func (input *Input) SetNextFocusedInput(next *Input) {
	input.SetNextFocusedElement(next.Base())
	next.InputData().prevFocusInput = weak.Make(input)
	input.InputData().nextFocusInput = weak.Make(next)
}

func (input *Input) SetNextFocusedElement(next *UI) {
	data := input.InputData()
	if next == nil {
		data.prevFocusElement = weak.Pointer[UI]{}
		data.nextFocusElement = weak.Pointer[UI]{}
		return
	}
	data.nextFocusElement = weak.Make(next)
	switch next.Type() {
	case ElementTypeInput:
		next.ToInput().InputData().prevFocusElement = weak.Make(input.Base())
	case ElementTypeTextArea:
		next.ToTextArea().Data().prevFocusElement = weak.Make(input.Base())
	}
}

func (input *Input) Init(placeholderText string) {
	data := &inputData{submitOnBlur: true}
	input.elmData = data
	p := input.Base().ToPanel()
	man := p.man.Value()
	host := man.Host
	tex := controlTexture(host, assets.TextureSquare)
	p.Init(tex, ElementTypeInput)
	p.DontFitContent()
	p.SetOverflow(OverflowHidden)

	// Label
	data.label = man.Add().ToLabel()
	data.label.Init("")
	data.label.layout.Stylizer = StretchCenterStylizer{BasicStylizer{weak.Make(p.Base())}}
	p.AddChild(data.label.Base())
	data.label.SetBaseline(rendering.FontBaselineCenter)
	data.label.SetMaxWidth(100000.0)
	data.label.LabelData().wordWrap = false
	data.label.layout.SetPositioning(PositioningAbsolute)

	// Placeholder
	data.placeholder = man.Add().ToLabel()
	data.placeholder.Init(placeholderText)
	data.placeholder.layout.Stylizer = data.label.layout.Stylizer
	p.AddChild(data.placeholder.Base())
	data.placeholder.SetBaseline(rendering.FontBaselineCenter)
	data.placeholder.SetMaxWidth(100000.0)
	data.placeholder.LabelData().wordWrap = false
	data.placeholder.layout.SetPositioning(PositioningAbsolute)

	// Create the cursor
	data.cursor = man.Add().ToPanel()
	data.cursor.Init(tex, ElementTypePanel)
	data.cursor.DontFitContent()
	data.cursor.SetColor(matrix.ColorBlack())
	data.cursor.layout.SetPositioning(PositioningAbsolute)
	data.cursor.AllowClickThrough()
	p.AddChild((*UI)(data.cursor))

	// Create the highlight
	data.highlight = man.Add().ToPanel()
	data.highlight.Init(tex, ElementTypePanel)
	data.highlight.DontFitContent()
	data.highlight.SetColor(matrix.Color{1, 1, 0, 0.5})
	data.highlight.layout.SetZ(1)
	data.highlight.layout.SetPositioning(PositioningAbsolute)
	data.highlight.AllowClickThrough()
	p.AddChild((*UI)(data.highlight))
	input.hideHighlight()

	base := input.Base()
	base.AddEvent(EventTypeEnter, base.enterTextCursor)
	base.AddEvent(EventTypeExit, base.releaseTextCursor)
	base.AddEvent(EventTypeDown, input.onDown)
	base.AddEvent(EventTypeClick, input.onClick)
	base.AddEvent(EventTypeDoubleClick, input.onDoubleClick)
	base.AddStateMissEvent(input.RemoveFocus)
	base.AddEvent(EventTypeRebuild, input.onRebuild)
	input.SetFGColor(matrix.ColorBlack())
	input.SetBGColor(matrix.ColorWhite())
	id := host.Window.Keyboard.AddTextKeyCallback(input.keyPressed, func(text string) {
		if input.man.Value() != nil && !input.entity.IsDestroyed() && input.entity.IsActive() && !input.IsDisabled() && input.InputData().isActive {
			input.InsertText(text)
			input.man.Value().Group.triggerRequestStartState()
		}
	})
	base.AddEvent(EventTypeDestroy, func() {
		base.hideKeyboard()
		host.Window.Keyboard.RemoveKeyCallback(id)
	})
	input.entity.OnDeactivate.Add(input.deactivated)
	input.entity.OnActivate.Add(input.activated)
	input.hideCursor()
}

func (input *Input) SetFontFace(face rendering.FontFace) {
	defer tracing.NewRegion("Input.SetFontFace").End()
	data := input.elmData.(*inputData)
	data.label.SetFontFace(face)
	data.placeholder.SetFontFace(face)
}

func (input *Input) SetFontWeight(weight string) {
	defer tracing.NewRegion("Input.SetFontWeight").End()
	data := input.elmData.(*inputData)
	data.label.SetFontWeight(weight)
	data.placeholder.SetFontWeight(weight)
}

func (input *Input) SetFontStyle(style string) {
	defer tracing.NewRegion("Input.SetFontStyle").End()
	data := input.elmData.(*inputData)
	data.label.SetFontStyle(style)
	data.placeholder.SetFontStyle(style)
}

func (input *Input) onLayoutUpdating() {
	data := input.InputData()
	// Absolute children already start inside the border. Apply the content
	// padding once for both text states and the editing decorations.
	pad := input.layout.Padding()
	data.label.layout.SetOffset(float32(pad.Left()+matrix.Float(data.labelShift)), float32(pad.Top()))
	data.placeholder.layout.SetOffset(float32(pad.Left()), float32(pad.Top()))
	input.layoutHighlight()
	h := min(data.label.FontSize(), float32(max(1, input.layout.ContentSize().Height())))
	data.cursor.layout.Scale(cursorWidth, h)
	data.cursor.layout.SetOffsetY(input.centeredContentY(h))
	if data.isActive {
		input.updateCursorPosition()
	}
}

// contentBounds is the stationary viewport for the scrolling text and editing
// decorations, in world coordinates before CSS transforms.
func (input *Input) contentBounds() matrix.Vec4 {
	pos, size := input.entity.Transform.WorldPosition(), input.layout.PixelSize()
	inset := input.layout.Border().Add(input.layout.Padding())
	content := input.layout.ContentSize()
	left := pos.X() - size.X()/2 + inset.Left()
	top := pos.Y() + size.Y()/2 - inset.Top()
	return matrix.Vec4{left, top - max(0, content.Y()), left + max(0, content.X()), top}
}

func (input *Input) centeredContentY(height float32) float32 {
	return float32(input.layout.Padding().Top() + (input.layout.ContentSize().Height()-matrix.Float(height))*0.5)
}

func (input *Input) layoutHighlight() {
	data := input.InputData()
	if !data.highlight.entity.IsActive() {
		return
	}
	start, end := input.charX(data.selectStart), input.charX(data.selectEnd)
	h := min(data.label.FontSize()+4, float32(max(1, input.layout.ContentSize().Height())))
	data.highlight.layout.Scale(end-start, h)
	data.highlight.layout.SetOffset(start+data.labelShift, input.centeredContentY(h))
}

func (input *Input) showCursor() {
	data := input.InputData()
	input.showCursorAtOffset(data.cursorOffset)
}

func (input *Input) showCursorAtOffset(newPos int) {
	data := input.InputData()
	if data.isActive {
		data.cursor.Base().Show()
	}
	data.cursorBlink = cursorBlinkRate
	if data.cursorOffset != newPos {
		input.moveCursor(newPos)
	} else {
		input.updateCursorPosition()
	}
}

func (input *Input) hideCursor() {
	data := input.InputData()
	data.cursor.Base().Hide()
	data.cursorBlink = cursorBlinkRate
}

func (input *Input) hideHighlight() {
	input.InputData().highlight.Base().Hide()
}

func (input *Input) updatePlaceholderVisibility() {
	data := input.InputData()
	if !input.entity.IsActive() {
		return
	}
	if data.text == "" {
		data.placeholder.Show()
	} else {
		data.placeholder.Hide()
	}
}

func (input *Input) moveCursor(newPos int) {
	data := input.InputData()
	data.cursorOffset = editableTextClampOffset(data.text, newPos)
	if data.isActive {
		input.updateCursorPosition()
	}
}

func (input *Input) focus()  { (*UI)(input).requestEvent(EventTypeFocus) }
func (input *Input) blur()   { (*UI)(input).requestEvent(EventTypeBlur) }
func (input *Input) submit() { (*UI)(input).requestEvent(EventTypeSubmit) }
func (input *Input) change() { (*UI)(input).requestEvent(EventTypeChange) }

func (input *Input) charX(index int) float32 {
	data := input.InputData()
	left := input.layout.Padding().Left()
	strWidth := float32(0)
	tmp := editableTextSlice(data.label.LabelData().text, 0, index)
	if len(tmp) == 0 {
		strWidth = 0
	} else {
		host := input.Base().Host()
		strWidth = host.FontCache().MeasureString(data.label.LabelData().fontFace, tmp, data.label.LabelData().fontSize)
	}
	return float32(left + matrix.Float(strWidth))
}

func (input *Input) setSelect(start, end int) {
	data := input.InputData()
	start, end = editableTextNormalizeSelection(data.text, start, end)
	if data.selectStart != start || data.selectEnd != end {
		data.selectStart = start
		data.selectEnd = end
		data.highlight.Base().SetVisibility(start != end)
		// Selection is painted by the highlight panel. Keep the label's
		// foreground and background independent of the selected range.
		input.layoutHighlight()
	}
}

func (input *Input) setText(text string, skipEvent bool) {
	data := input.InputData()
	wasValid := input.IsValid()
	// An unfocused input has no cursor update to bring the new value
	// back into view after editing a horizontally scrolled string.
	if !data.isActive && data.labelShift != 0 {
		data.labelShift = 0
		data.label.layout.SetOffsetX(float32(input.layout.Padding().Left()))
	}
	data.text = input.sanitizeText(text)
	data.label.SetText(input.displayText(data.text))
	// Setting the select here fixes a delayed mem stomping bug with colors and text
	data.selectStart = 0
	data.selectEnd = 0
	input.updatePlaceholderVisibility()
	if !skipEvent {
		input.change()
	}
	if wasValid != input.IsValid() {
		input.Base().SetDirty(DirtyTypeGenerated)
	}
	input.hideHighlight()
}

func (input *Input) displayText(text string) string {
	if input.InputData().inputType == InputTypePassword {
		return strings.Repeat("*", utf8.RuneCountInString(text))
	}
	return text
}

func (input *Input) sanitizeText(text string) string {
	if input.InputData().inputType == InputTypeDefault {
		return text
	}
	if input.InputData().inputType == InputTypeNumber {
		if host := input.Base().Host(); host != nil && host.NormalizeDecimalInput {
			text = strings.ReplaceAll(text, ",", ".")
		}
	}
	out := strings.Builder{}
	for _, r := range text {
		if input.acceptsRune(r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func (input *Input) acceptsRune(r rune) bool {
	switch input.InputData().inputType {
	case InputTypeNumber:
		return unicode.IsDigit(r) || r == '-' || r == '+' || r == '.' || r == 'e' || r == 'E'
	case InputTypeEmail:
		return r > 32 && !unicode.IsSpace(r)
	case InputTypePhone:
		return unicode.IsDigit(r) || r == '+' || r == '-' || r == '(' || r == ')' ||
			r == '.' || r == ' ' || r == '\t'
	default:
		return true
	}
}

func (input *Input) resetSelect() {
	input.setSelect(0, 0)
}

func (input *Input) findNextBreak(start, dir int) int {
	return editableTextWordBoundary(input.InputData().text, start, dir)
}

func (input *Input) arrowMoveCursor(kb *hid.Keyboard, dir int) {
	data := input.InputData()
	newPos := data.cursorOffset + dir
	if kb.HasMeta() {
		if dir < 0 {
			newPos = 0
		} else {
			newPos = editableTextRuneCount(data.text)
		}
	} else if kb.HasCtrl() || kb.HasAlt() {
		newPos = input.findNextBreak(newPos, dir)
	}
	input.moveCursorTo(newPos, kb.HasShift())
}

func (input *Input) moveCursorTo(pos int, extend bool) {
	data := input.InputData()
	previous := data.cursorOffset
	input.moveCursor(pos)
	if !extend {
		input.resetSelect()
	} else if previous != data.cursorOffset {
		// Keep the other end fixed even when one keystroke crosses it.
		anchor := previous
		if data.selectStart != data.selectEnd {
			anchor = data.selectStart
			if previous == anchor {
				anchor = data.selectEnd
			}
		}
		input.setSelect(anchor, data.cursorOffset)
	}
	input.showCursor()
}

func (input *Input) textRightOf(pos int, outLen *int) string {
	text := input.InputData().text
	count := editableTextRuneCount(text)
	pos = editableTextClamp(pos, 0, count)
	*outLen = count - pos
	return editableTextSlice(text, pos, count)
}

func (input *Input) InsertText(text string) {
	data := input.InputData()
	text = input.sanitizeText(text)
	if len(text) > 0 {
		input.deleteSelection(true)
		str := editableTextInsert(data.text, data.cursorOffset, text)
		input.setText(str, false)
		data.cursorOffset += utf8.RuneCountInString(text)
		input.showCursor()
		input.updatePlaceholderVisibility()
		input.updateCursorPosition()
	}
}

func (input *Input) copyToClipboard() {
	input.internalCopyToClipboard()
}

func (input *Input) cutToClipboard() {
	input.internalCutToClipboard()
}

func (input *Input) pasteFromClipboard() {
	input.internalPasteFromClipboard()
}

func (input *Input) SelectAll() {
	data := input.InputData()
	data.label.Base().Clean()
	input.setSelect(0, editableTextRuneCount(data.text))
}

func (input *Input) pointerPosWithin() int {
	data := input.InputData()
	if len(data.text) == 0 {
		return 0
	}
	// Undo paint transforms (such as a centered dialog) before measuring
	// the pointer against the horizontally scrolled text.
	pos, ok := input.Base().CursorPositionInBox()
	if !ok {
		return data.cursorOffset
	}
	pos = pos.Multiply(input.layout.PixelSize())
	inset := input.layout.Border().Add(input.layout.Padding())
	pos[matrix.Vx] -= inset.Left() + matrix.Float(data.labelShift)
	pos[matrix.Vy] -= inset.Top()
	ld := data.label.LabelData()
	return input.Base().Host().FontCache().PointOffsetWithin(
		ld.fontFace, ld.text, pos, ld.fontSize, data.label.MaxWidth())
}

func (input *Input) update(deltaTime float64) {
	defer tracing.NewFineRegion("Input.update").End()
	input.Base().ToPanel().update(deltaTime)
	data := input.InputData()
	if data.isActive {
		if !input.entity.IsActive() {
			data.isActive = false
			return
		}
		data.cursorBlink -= float32(deltaTime)
		if data.cursorBlink <= 0 {
			if data.cursor.entity.IsActive() {
				input.hideCursor()
			} else {
				input.showCursor()
			}
			data.cursorBlink = cursorBlinkRate
		}
		if input.flags.drag() {
			offset := input.pointerPosWithin()
			if data.selectStart == data.selectEnd {
				data.dragStart = data.cursorOffset
				data.selectStart = data.cursorOffset
				data.selectEnd = data.cursorOffset
			}
			if offset < data.dragStart {
				input.setSelect(offset, data.dragStart)
			} else if offset > data.dragStart {
				input.setSelect(data.dragStart, offset)
			} else {
				input.resetSelect()
			}
			input.moveCursor(offset)
		}
	}
}

func (input *Input) updateCursorPosition() {
	data := input.InputData()
	x := input.charX(data.cursorOffset) + data.labelShift
	left := input.layout.Padding().Left()
	right := left + input.layout.ContentSize().Width() - matrix.Float(cursorWidth)
	if right > left {
		if visible := matrix.Clamp(x, float32(left), float32(right)); visible != matrix.Float(x) {
			data.labelShift += float32(visible - matrix.Float(x))
			data.label.layout.SetOffsetX(float32(left + matrix.Float(data.labelShift)))
			input.layoutHighlight()
			x = float32(visible)
		}
	}
	data.cursor.layout.SetOffsetX(x)
}

func (input *Input) onRebuild() {
	input.updateCursorPosition()
}

func (input *Input) onDown() {
	if input.IsDisabled() {
		return
	}
	// Hit-test the visible text before focus can scroll to the old caret.
	offset := input.pointerPosWithin()
	if input.IsFocused() {
		input.Base().showKeyboard()
		input.resetSelect()
		input.showCursorAtOffset(offset)
	} else {
		input.moveCursor(offset)
		input.Focus()
	}
	placePressedCaret(input.Cursor())
}

// Down runs after layout. Place the caret and its clip before this frame's
// paint, without forcing a second layout of the entire document.
func placePressedCaret(cursor *Panel) {
	layoutFloating(&cursor.layout)
	cursor.Base().GenerateScissor()
	cursor.Base().paintChanged()
}

func (input *Input) onClick() {
	if input.IsDisabled() {
		return
	}
	if input.detectDoubleClick() {
		input.onDoubleClick()
		return
	}
	input.Focus()
}

func (input *Input) onDoubleClick() {
	if input.IsDisabled() {
		return
	}
	input.Focus()
	input.SelectAll()
}

func (input *Input) detectDoubleClick() bool {
	data := input.InputData()
	now := time.Now()

	clickDuration := now.Sub(data.lastDownTime)
	if clickDuration > 200*time.Millisecond {
		data.lastClickTime = time.Time{}
		return false
	}

	if !data.lastClickTime.IsZero() {
		delta := now.Sub(data.lastClickTime)
		if delta > 0 && delta <= 300*time.Millisecond {
			data.lastClickTime = time.Time{}
			return true
		}
	}

	data.lastClickTime = now
	return false
}

func (input *Input) deactivated() {
	input.RemoveFocus()
}

func (input *Input) activated() {
	data := input.InputData()
	input.hideCursor()
	if len(data.text) == 0 {
		data.placeholder.Show()
	} else {
		data.placeholder.Hide()
	}
	input.resetSelect()
	input.hideHighlight()
}

func focusEditableElement(target *UI) {
	if target == nil || !target.entity.IsActive() || target.IsDisabled() {
		return
	}
	switch target.Type() {
	case ElementTypeInput:
		input := target.ToInput()
		input.Focus()
		input.SelectAll()
	case ElementTypeTextArea:
		textarea := target.ToTextArea()
		textarea.Focus()
		textarea.SelectAll()
	}
}

// moveFocusNextFrame runs move on the next frame, so the key press that asked
// for it can't reach the newly focused element too. The element can be
// destroyed before then, and its pooled slot reused, in which case there is no
// focus left to move.
func (ui *UI) moveFocusNextFrame(move func()) {
	data := ui.elmData
	ui.Host().RunAfterFrames(1, func() {
		if ui.elmData == data {
			move()
		}
	})
}

func nextEnabledFocusable(start, target *UI, forward bool) *UI {
	for target != nil && target != start && target.IsValid() {
		if target.entity.IsActive() && !target.IsDisabled() {
			return target
		}
		switch target.Type() {
		case ElementTypeInput:
			data := target.ToInput().InputData()
			if forward {
				target = data.nextFocusElement.Value()
			} else {
				target = data.prevFocusElement.Value()
			}
		case ElementTypeTextArea:
			data := target.ToTextArea().Data()
			if forward {
				target = data.nextFocusElement.Value()
			} else {
				target = data.prevFocusElement.Value()
			}
		default:
			return nil
		}
	}
	return nil
}

func (input *Input) changeFocusToAnotherElement(target *UI) {
	data := input.InputData()
	if !data.isActive {
		return
	}
	if target == nil || !target.entity.IsActive() || target.IsDisabled() {
		return
	}
	input.RemoveFocus()
	focusEditableElement(target)
}

func (input *Input) changeFocusToAnother(target *Input) {
	if target == nil {
		return
	}
	input.changeFocusToAnotherElement(target.Base())
}

func (input *Input) focusNext() {
	if n := input.InputData().nextFocusElement.Value(); n != nil {
		input.changeFocusToAnotherElement(nextEnabledFocusable(input.Base(), n, true))
		return
	}
	n := input.InputData().nextFocusInput.Value()
	if n != nil {
		input.changeFocusToAnother(n)
	}
}

func (input *Input) focusPrevious() {
	if p := input.InputData().prevFocusElement.Value(); p != nil {
		input.changeFocusToAnotherElement(nextEnabledFocusable(input.Base(), p, false))
		return
	}
	p := input.InputData().prevFocusInput.Value()
	if p != nil {
		input.changeFocusToAnother(p)
	}
}

func (input *Input) Text() string {
	return input.InputData().text
}

func (input *Input) SetText(text string) {
	if input.Text() != text {
		input.moveCursor(0)
		input.setText(text, false)
	}
}

func (input *Input) SetTextWithoutEvent(text string) {
	if input.Text() != text {
		input.moveCursor(0)
		input.setText(text, true)
		input.moveCursor(utf8.RuneCountInString(text))
	}
}

func (input *Input) SetPlaceholder(text string) {
	data := input.InputData()
	data.placeholder.SetText(text)
	input.updatePlaceholderVisibility()
}

func (input *Input) SetTitle(text string) {
	input.InputData().title = text
}

func (input *Input) SetDescription(text string) {
	input.InputData().description = text
}

func (input *Input) SetType(inputType InputType) {
	data := input.InputData()
	if data.inputType != inputType {
		wasValid := input.IsValid()
		data.inputType = inputType
		data.text = input.sanitizeText(data.text)
		data.label.SetText(input.displayText(data.text))
		input.updatePlaceholderVisibility()
		input.moveCursor(data.cursorOffset)
		if wasValid != input.IsValid() {
			input.Base().SetDirty(DirtyTypeGenerated)
		}
	}
}

func (input *Input) IsRequired() bool {
	return input.InputData().required
}

func (input *Input) SetRequired(required bool) {
	data := input.InputData()
	if data.required != required {
		data.required = required
		input.Base().SetDirty(DirtyTypeGenerated)
	}
}

func (input *Input) IsValid() bool {
	text := input.Text()
	if input.IsRequired() && text == "" {
		return false
	}
	if text == "" {
		return true
	}
	switch input.InputData().inputType {
	case InputTypeEmail:
		return inputTextIsEmail(text)
	case InputTypeNumber:
		return inputTextIsNumber(text)
	case InputTypePhone:
		return inputTextIsPhone(text)
	default:
		return true
	}
}

func inputTextIsEmail(text string) bool {
	if strings.ContainsAny(text, " \t\r\n") {
		return false
	}
	at := strings.IndexRune(text, '@')
	return at > 0 && at == strings.LastIndex(text, "@") && at < len(text)-1
}

func inputTextIsNumber(text string) bool {
	if strings.TrimSpace(text) != text {
		return false
	}
	v, err := strconv.ParseFloat(text, 64)
	return err == nil && !math.IsInf(v, 0) && !math.IsNaN(v)
}

func inputTextIsPhone(text string) bool {
	hasDigit := false
	for _, r := range text {
		if unicode.IsDigit(r) {
			hasDigit = true
		} else if !(r == '+' || r == '-' || r == '(' || r == ')' || r == '.' || unicode.IsSpace(r)) {
			return false
		}
	}
	return hasDigit
}

func (input *Input) SetFGColor(newColor matrix.Color) {
	data := input.InputData()
	data.label.SetColor(newColor)
	data.cursor.SetColor(newColor)
	phColor := matrix.ColorMix(newColor, newColor.Inverted(), 0.4)
	data.placeholder.SetColor(phColor)
}

func (input *Input) SetBGColor(newColor matrix.Color) {
	data := input.InputData()
	(*Panel)(input).SetColor(newColor)
	data.label.SetBGColor(newColor)
	data.placeholder.SetBGColor(newColor)
	useBlending := newColor.A() <= (1.0 - math.SmallestNonzeroFloat32)
	(*Panel)(input).SetUseBlending(useBlending)
}

func (input *Input) SetCursorColor(newColor matrix.Color) {
	data := input.InputData()
	data.cursor.SetColor(newColor)
}

func (input *Input) SetSelectColor(newColor matrix.Color) {
	data := input.InputData()
	data.highlight.SetColor(newColor)
}

func (input *Input) IsFocused() bool {
	return input.InputData().isActive
}

func (input *Input) IsDisabled() bool {
	return input.Base().IsDisabled()
}

func (input *Input) SetDisabled(disabled bool) {
	input.Base().SetDisabled(disabled)
}

func (input *Input) Focus() {
	if input.IsDisabled() {
		return
	}
	data := input.InputData()
	if !data.isActive {
		data.isActive = true
		input.resetSelect()
		input.showCursor()
		data.textOnFocus = input.Text()
		man := input.man.Value()
		if man != nil {
			man.Group.setFocus((*UI)(input))
		}
		input.focus()
		input.Base().showKeyboard()
	}
}

func (input *Input) removeFocusWithoutEvents() {
	input.Base().hideKeyboard()
	data := input.InputData()
	if !data.isActive {
		input.resetSelect()
		input.hideCursor()
		input.hideHighlight()
		return
	}
	data.isActive = false
	input.resetSelect()
	input.hideCursor()
	input.hideHighlight()
	data.textOnFocus = input.Text()
	man := input.man.Value()
	if man != nil {
		if man.Group.focus == input.Base() {
			man.Group.focus = nil
		}
	}
}

// SetSubmitOnBlur controls whether leaving an edited field submits its value.
// It defaults to true. Enter always submits the field.
func (input *Input) SetSubmitOnBlur(enabled bool) {
	input.InputData().submitOnBlur = enabled
}

func (input *Input) RemoveFocus() {
	data := input.InputData()
	if data.isActive {
		input.Base().hideKeyboard()
		data.isActive = false
		input.resetSelect()
		input.hideCursor()
		txt := input.Text()
		if data.textOnFocus != txt {
			data.textOnFocus = txt
			if data.submitOnBlur {
				input.submit()
			}
		}
		man := input.man.Value()
		if man != nil {
			man.Group.setFocus(nil)
		}
		input.blur()
	}
}

func (input *Input) SetFontSize(fontSize float32) {
	data := input.InputData()
	data.label.SetFontSize(fontSize)
	data.placeholder.SetFontSize(fontSize)
}

func (input *Input) FontSize() float32 {
	return input.InputData().label.FontSize()
}

func (input *Input) FontFace() rendering.FontFace {
	return input.InputData().label.FontFace()
}

func (input *Input) SetLineHeight(lineHeight float32) {
	data := input.InputData()
	data.label.SetLineHeight(lineHeight)
	data.placeholder.SetLineHeight(lineHeight)
}

func (input *Input) SetWrap(wrap bool) {
	data := input.InputData()
	data.label.SetWrap(wrap)
	data.placeholder.SetWrap(wrap)
}

func (input *Input) SetCursorOffset(offset int) {
	offset = editableTextClampOffset(input.InputData().text, offset)
	input.moveCursor(offset)
}

func (input *Input) keyPressed(keyId int, keyState hid.KeyState) {
	if input.IsDisabled() {
		return
	}
	// doKeyCallbacks invokes this for EVERY registered input on every keypress,
	// regardless of focus. A destroyed/recycled input (pooled UI) can still have
	// a live callback for a frame; its manager weak-ref is then dead. Guard it so
	// a stray keypress no-ops instead of nil-derefing host below.
	man := input.man.Value()
	if man == nil || input.entity.IsDestroyed() {
		return
	}
	host := man.Host
	data := input.InputData()
	if input.entity.IsActive() && data.isActive {
		if keyState == hid.KeyStateDown || keyState == hid.KeyStatePressedAndReleased {
			if keyId == hid.KeyboardKeyEscape {
				// Live bindings have already seen the edits. Notify them
				// when Escape restores the original value as well.
				input.SetText(data.textOnFocus)
				input.RemoveFocus()
				return
			}
			kb := &host.Window.Keyboard
			c := host.Localization.KeyToRune(kb, keyId)
			if c != 0 {
				if kb.NativeText() && (!kb.HasCtrlOrMeta() || kb.HasAlt()) {
					// Text arrives in a separate commit. Still notify key listeners
					// and consume this keystroke before global shortcuts run.
				} else if !kb.HasCtrlOrMeta() {
					if kb.IsToggleKeyOn(hid.KeyboardKeyCapsLock) {
						input.InsertText(string(unicode.ToUpper(c)))
					} else {
						input.InsertText(string(c))
					}
				} else {
					switch c {
					case 'c':
						input.copyToClipboard()
					case 'x':
						input.cutToClipboard()
					case 'v':
						input.pasteFromClipboard()
					case 'a':
						input.SelectAll()
					}
				}
				// Normally the key down event will cause the group go go to the
				// event request start state, however, if that's not bound, it
				// wont and will cause type-through (hotkey triggers) in other
				// parts of the code that rely on Group.HasRequests
				if !input.Base().hasEvent(EventTypeKeyDown) {
					input.man.Value().Group.triggerRequestStartState()
				}
			} else {
				switch keyId {
				case hid.KeyboardKeyBackspace:
					input.backspace(kb)
				case hid.KeyboardKeyDelete:
					input.delete(kb)
				case hid.KeyboardKeyRight:
					input.arrowMoveCursor(kb, 1)
				case hid.KeyboardKeyLeft:
					input.arrowMoveCursor(kb, -1)
				case hid.KeyboardKeyHome:
					input.moveCursorTo(0, kb.HasShift())
				case hid.KeyboardKeyEnd:
					input.moveCursorTo(editableTextRuneCount(data.text), kb.HasShift())
				case hid.KeyboardKeyUp:
					//input.exec_evt(input.onUpDown) // 1
				case hid.KeyboardKeyDown:
					//input.exec_evt(input.onUpDown) // -1
				case hid.KeyboardKeyReturn:
					fallthrough
				case hid.KeyboardKeyEnter:
					input.submit()
				case hid.KeyboardKeyTab:
					// Delay a frame so we don't hit a loop of going to next
					if host.Window.Keyboard.HasShift() {
						input.Base().moveFocusNextFrame(input.focusPrevious)
					} else {
						input.Base().moveFocusNextFrame(input.focusNext)
					}
				}
			}
			(*UI)(input).requestEvent(EventTypeKeyDown)
		} else if keyState == hid.KeyStateUp {
			(*UI)(input).requestEvent(EventTypeKeyUp)
		} else if keyState == hid.KeyStateHeld {
			kb := &host.Window.Keyboard
			switch keyId {
			case hid.KeyboardKeyBackspace:
				prev := kb.GetKeyLastClicked(keyId)
				dt := time.Since(prev)
				if dt.Milliseconds() > holdKeyPressedDuration {
					input.backspace(kb)
				}
			case hid.KeyboardKeyLeft:
				prev := kb.GetKeyLastClicked(keyId)
				dt := time.Since(prev)
				if dt.Milliseconds() > holdKeyPressedDuration {
					input.arrowMoveCursor(kb, -1)
				}
			case hid.KeyboardKeyRight:
				prev := kb.GetKeyLastClicked(keyId)
				dt := time.Since(prev)
				if dt.Milliseconds() > holdKeyPressedDuration {
					input.arrowMoveCursor(kb, 1)
				}
			}
		}
	}
}

func (input *Input) deleteSelection(skipEvent bool) {
	data := input.InputData()
	if data.selectStart != data.selectEnd {
		str, cursorOffset, _ := editableTextDeleteRange(data.text,
			data.selectStart, data.selectEnd)
		input.setText(str, skipEvent)
		input.moveCursor(cursorOffset)
		input.resetSelect()
		input.hideHighlight()
	}
}

func (input *Input) backspace(kb *hid.Keyboard) {
	data := input.InputData()
	if data.highlight.entity.IsActive() {
		input.deleteSelection(false)
	} else if kb.HasMeta() {
		input.setSelect(0, data.cursorOffset)
		input.deleteSelection(false)
	} else if kb.HasCtrl() || kb.HasAlt() {
		from := input.findNextBreak(data.cursorOffset-1, -1)
		input.setSelect(from, data.cursorOffset)
		input.deleteSelection(false)
	} else if len(data.text) > 0 && data.cursorOffset > 0 {
		str, cursorOffset, _ := editableTextDeleteBefore(data.text, data.cursorOffset)
		input.setText(str, false)
		input.moveCursor(cursorOffset)
	}
}

func (input *Input) delete(kb *hid.Keyboard) {
	data := input.InputData()
	if data.highlight.entity.IsActive() {
		input.deleteSelection(false)
	} else if kb.HasCtrl() {
		to := input.findNextBreak(data.cursorOffset+1, 1)
		input.setSelect(data.cursorOffset, to)
		input.deleteSelection(false)
	} else if data.cursorOffset < editableTextRuneCount(data.text) {
		str, cursorOffset, _ := editableTextDeleteAfter(data.text, data.cursorOffset)
		input.setText(str, false)
		input.moveCursor(cursorOffset)
	}
}

func (input *Input) forceLabelAndPlaceholderRerender() {
	id := input.InputData()
	id.label.LabelData().renderRequired = true
	id.placeholder.LabelData().renderRequired = true
}

func (input *Input) internalCopyToClipboard() {
	data := input.InputData()
	if data.selectEnd != data.selectStart {
		str := editableTextSlice(data.text, data.selectStart, data.selectEnd)
		input.Base().Host().Window.CopyToClipboard(str)
	}
}

func (input *Input) internalCutToClipboard() {
	input.internalCopyToClipboard()
	input.deleteSelection(false)
}

func (input *Input) internalPasteFromClipboard() {
	text := input.Base().Host().Window.ClipboardContents()
	input.InsertText(text)
}
