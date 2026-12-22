package document

import (
	"weak"

	"golang.org/x/net/html"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/css/syntax"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func (d *Document) SetProgressRules(owner *Element, trackRules, valueRules []style.Rule) {
	if len(trackRules)+len(valueRules) == 0 && owner.progressParts[0] == nil {
		return
	}
	track, fill := owner.UI.ToProgressBar().CSSParts()
	for i, p := range []*ui.Panel{track, fill} {
		part := owner.progressParts[i]
		if part == nil {
			part = &Element{Type: html.ElementNode, Data: []string{"::progress-track", "::progress-value"}[i], UI: p.Base(), UIPanel: p, Parent: weak.Make(owner), GeneratedOwner: weak.Make(owner), doc: weak.Make(d)}
			part.Stylizer.element = weak.Make(part)
			owner.progressParts[i] = part
			p.EnableCSSPaint()
			part.UI.Layout().Stylizer = &part.Stylizer
		}
		list := trackRules
		if i == 1 {
			list = valueRules
		}
		part.Stylizer.ReplaceRules(list)
	}
}

func (d *Document) SetGeneratedRules(owner *Element, target string, next []style.Rule) {
	if owner.UI == nil || owner.UI.IsType(ui.ElementTypeLabel) || d.uiMan == nil {
		return
	}
	index := 0
	if target == "after" {
		index = 1
	} else if target != "before" {
		return
	}
	var content style.Values
	for i := len(next) - 1; i >= 0; i-- {
		r := next[i]
		if r.Property == "content" && owner.ObserveSelectorState(owner, r.Invocation) {
			content = r.Values
			if d.StyleTrace != nil && r.SourceAsset != "" && (content.Keyword() == "none" || content.Keyword() == "normal") {
				d.StyleTrace(r, nil)
			}
			break
		}
	}
	current := owner.Generated[index]
	text, quoted := generatedString(content)
	if !quoted {
		if current != nil {
			current.Stylizer.ReleaseStyle()
			current.Stylizer.clearRuleBindings()
			d.uiMan.Host.DestroyEntity(current.UI.Entity())
			owner.Generated[index] = nil
		}
		return
	}
	if current == nil {
		current = &Element{Type: html.ElementNode, Data: "::" + target, Parent: weak.Make(owner), GeneratedOwner: weak.Make(owner), doc: weak.Make(d)}
		current.Stylizer.element = weak.Make(current)
		current.UI = d.uiMan.Add()
		current.UIPanel = current.UI.ToPanel()
		current.UIPanel.Init(nil, ui.ElementTypePanel)
		current.UIPanel.EnableCSSPaint()
		current.UIPanel.SetOverflow(ui.OverflowVisible)
		current.UIPanel.AllowClickThrough()
		current.UIPanel.SetCSSDisplay(ui.CSSDisplayInline)
		if target == "before" {
			owner.UIPanel.InsertChild(current.UI, 0)
		} else {
			owner.UIPanel.AddChild(current.UI)
		}
		current.UI.Layout().Scale(0, 0)
		owner.Generated[index] = current
	}
	if text != "" || len(current.Children) > 0 {
		if len(current.Children) == 0 {
			child := &Element{Type: html.TextNode, Parent: weak.Make(current), Data: text, doc: weak.Make(d)}
			label := d.uiMan.Add().ToLabel()
			label.Init(text)
			label.SetJustify(rendering.FontJustifyLeft)
			label.SetBaseline(rendering.FontBaselineLineBox)
			label.SetBGColor(matrix.Color{})
			child.UI = label.Base()
			current.Children = []*Element{child}
			current.UIPanel.AddChild(child.UI)
		} else {
			current.Children[0].UI.ToLabel().SetText(text)
			current.Children[0].Data = text
		}
	}
	current.Stylizer.ReplaceRules(next)
	current.UI.Layout().Stylizer = &current.Stylizer
	current.UI.SetDirty(ui.DirtyTypeLayout)
}

// Generated content in the NES profile is a CSS string or a non-generating keyword.
func generatedString(values style.Values) (string, bool) {
	if len(values) != 1 || values[0].Kind != syntax.String {
		return "", false
	}
	return values[0].Str, true
}

func (e *Element) defersAbsoluteInset(r style.Rule) bool {
	switch r.Property {
	case "left", "right", "top", "bottom":
	default:
		return false
	}
	if e.UIPanel == nil || e.UI.Entity().Parent == nil {
		return false
	}
	if d := e.doc.Value(); (d == nil || !d.StandardsMode) && e.GeneratedOwner.Value() == nil {
		return false
	}
	switch r.Values.Keyword() {
	case "auto", "unset", "initial", "inherit":
		return true
	}
	return len(r.Values) == 1 && r.Values[0].IsLength()
}

// Resolve opposing insets together, after the border box has its authored size.
// The result is relative to the UI parent, which can be a static descendant
// of the CSS containing block.
func (e *Element) applyAbsoluteInsets(all []style.Rule) {
	layout := e.UI.Layout()
	block := e.UIPanel.CSSAbsoluteContainingBlock()
	parent := ui.FirstPanelOnEntity(e.UI.Entity().Parent)
	if block == nil || parent == nil {
		return
	}
	area := e.UIPanel.CSSContainingSize()
	w := e.UI.Host().Window
	ctx := style.LengthContext{PixelScale: w.UIScale(), FontSize: e.CSSFontSize(), RootFontSize: e.CSSRootFontSize(), ViewportWidth: float32(w.GameWidth()), ViewportHeight: float32(w.GameHeight())}
	var inset [4]float32
	var set [4]bool
	for side, name := range [...]string{"left", "top", "right", "bottom"} {
		values := ruleValues(all, name)
		if m := e.Stylizer.motion; m != nil {
			if p := m.override(name); p != nil {
				values = p.shown
			}
		}
		if values.Keyword() == "inherit" {
			values = e.cssValues(name, false)
		}
		if len(values) != 1 {
			continue
		}
		ctx.PercentBasis = float32(area[side%2])
		value, err := values[0].ResolveLength(ctx)
		if err == nil {
			inset[side], set[side] = value, true
		}
	}
	margin := layout.Margin()
	autoSize := func(property string) bool {
		values := e.cssValues(property, false)
		if m := e.Stylizer.motion; m != nil {
			if p := m.override(property); p != nil {
				values = p.shown
			}
		}
		switch values.Keyword() {
		case "auto", "initial", "unset":
			return true
		}
		return len(values) == 0
	}
	stretch := func(axis int, margins, decoration matrix.Float) float32 {
		size := area[axis] - matrix.Float(inset[axis]) - matrix.Float(inset[axis+2]) - margins
		extra := decoration
		if e.UIPanel.GetUsesBorderBox() {
			extra = 0
		}
		if limit := e.UIPanel.GetMaxSize()[axis]; limit >= 0 {
			size = min(size, limit+extra)
		}
		if limit := e.UIPanel.GetMinSize()[axis]; limit >= 0 {
			size = max(size, limit+extra)
		}
		return float32(max(1, decoration, size))
	}
	if set[0] && set[2] && autoSize("width") {
		e.UIPanel.DontFitContentWidth()
		layout.ScaleWidth(stretch(0, margin.Horizontal(), layout.Padding().Horizontal()+layout.Border().Horizontal()))
	}
	if set[1] && set[3] && autoSize("height") {
		e.UIPanel.DontFitContentHeight()
		layout.ScaleHeight(stretch(1, margin.Vertical(), layout.Padding().Vertical()+layout.Border().Vertical()))
	}
	var origin matrix.Vec2
	if parent != block {
		paddingOrigin := func(p *ui.Panel) matrix.Vec2 {
			l := p.Base().Layout()
			pos := p.Base().Entity().Transform.WorldPosition()
			size := l.PixelSize()
			return matrix.Vec2{pos.X() - size.X()/2 + l.Border().Left(), -pos.Y() - size.Y()/2 + l.Border().Top()}
		}
		origin = paddingOrigin(block).Subtract(paddingOrigin(parent))
	}
	if set[0] {
		layout.SetInnerOffsetLeft(float32(origin.X() + matrix.Float(inset[0]) + margin.Left()))
	} else if set[2] {
		layout.SetInnerOffsetLeft(float32(origin.X() + area[0] - layout.PixelSize().X() - matrix.Float(inset[2]) - margin.Right()))
	}
	if set[1] {
		layout.SetInnerOffsetTop(float32(-origin.Y() - matrix.Float(inset[1]) - margin.Top()))
	} else if set[3] {
		layout.SetInnerOffsetTop(float32(-origin.Y() - area[1] + layout.PixelSize().Y() + matrix.Float(inset[3]) + margin.Bottom()))
	}
}
