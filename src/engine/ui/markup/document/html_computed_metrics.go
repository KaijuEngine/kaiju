package document

import (
	"slices"
	"strings"
	"sync/atomic"
	"unicode/utf8"
	"weak"

	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/rendering"
)

// SetAncestorRules computes inherited state on boxless ancestors such as html.
func (d *Document) SetAncestorRules(e *Element, next []style.Rule) {
	e.doc = weak.Make(d)
	e.Stylizer.useRuleSet(internRuleSet(d, style.CloneRules(next)))
	invalidateFontMetrics()
	// The html element owns viewport scrollbar styling. Its rendered
	// scrollport is the body panel, even though the html node has no UI box.
	if d.StandardsMode && e.Data == "html" {
		if body := d.GetElementsByTagName("body"); len(body) > 0 && body[0].UIPanel != nil {
			body[0].UIPanel.SetScrollbarsVisible(e.cssValues("scrollbar-width", false).Keyword() != "none")
		}
	}
	e.cursor = nil
	for i := len(next) - 1; i >= 0; i-- {
		r := next[i]
		if r.Property == "cursor" && r.Invocation.Matches(e.Stylizer.currentState) {
			err := e.SetCursorStyle(r.Values)
			if d.StyleTrace != nil && r.SourceAsset != "" {
				d.StyleTrace(r, err)
			}
			break
		}
	}
}

func (e *Element) cssMetricDeclaration(property string) style.Value {
	var v style.Value
	if e == nil {
		return v
	}
	if m := e.Stylizer.motion; m != nil {
		if p := m.override(property); p != nil && len(p.shown) == 1 {
			return p.shown[0]
		}
	}
	for _, r := range e.Stylizer.styleRules {
		if !r.Invocation.Matches(e.Stylizer.currentState) {
			continue
		}
		if r.Property == property && len(r.Values) == 1 {
			v = r.Values[0]
		}
		if r.Property == "font" {
			if k := r.Values.Keyword(); k == "inherit" || k == "unset" || k == "initial" {
				v = r.Values[0]
				continue
			}
			if f, err := r.Values.Font(); err == nil {
				switch property {
				case "font-size":
					v = f.Size
				case "font-weight":
					v = style.Value{Str: f.Weight}
				case "line-height":
					v = f.Line
				}
			}
		}
	}
	return v
}

// UIScale returns the scale of this element's owning window.
func (e *Element) UIScale() float32 {
	if e != nil {
		if d := e.doc.Value(); d != nil && d.uiMan != nil && d.uiMan.Host != nil {
			return d.uiMan.Host.UIScale()
		}
	}
	return rendering.UIScale
}

func (e *Element) fontContext(parent, root float32) style.LengthContext {
	c := style.LengthContext{PixelScale: e.UIScale(), ParentFontSize: parent, FontSize: parent, RootFontSize: root, PercentBasis: parent}
	if d := e.doc.Value(); d != nil && d.uiMan != nil && d.uiMan.Host != nil && d.uiMan.Host.Window != nil {
		w := d.uiMan.Host.Window
		c.ViewportWidth = float32(w.GameWidth())
		c.ViewportHeight = float32(w.GameHeight())
	}
	return c
}

type ruleFontMetrics struct {
	size, parent, root float32
	valid              bool
}

// fontEpoch counts changes to what font sizes are computed from: an
// element's rules, pseudo-class state or animated font-size, and the element
// tree. Font metrics resolved by layout are remembered for the epoch they
// were resolved in (see fontMemo), so later layout passes reuse them instead
// of re-resolving every ancestor's font size.
var fontEpoch atomic.Uint64

// invalidateFontMetrics forgets every remembered font metric. Call it after
// a change that fontEpoch counts, once the change is complete.
func invalidateFontMetrics() { fontEpoch.Add(1) }

// fontMemo is an element's font metrics as last resolved by layout, and the
// inputs they were resolved with that fontEpoch does not count.
type fontMemo struct {
	metrics ruleFontMetrics
	key     fontMemoKey
}

type fontMemoKey struct {
	epoch                                uint64
	scale, viewportWidth, viewportHeight float32
}

// fontMemoKey returns the inputs the element's font metrics resolve with.
// The epoch is read first, so a change made while metrics are resolved
// leaves them stale under an older epoch, not under a current one.
func (e *Element) fontMemoKey() fontMemoKey {
	key := fontMemoKey{epoch: fontEpoch.Load(), scale: rendering.UIScale}
	if d := e.doc.Value(); d != nil && d.uiMan != nil && d.uiMan.Host != nil {
		host := d.uiMan.Host
		key.scale = host.UIScale()
		if host.Window != nil {
			key.viewportWidth = float32(host.Window.GameWidth())
			key.viewportHeight = float32(host.Window.GameHeight())
		}
	}
	return key
}

// rememberedFontMetrics returns the font metrics last resolved by layout if
// nothing they depend on has changed since. Animated elements resolve their
// font size afresh each time.
func (e *Element) rememberedFontMetrics() (ruleFontMetrics, bool) {
	memo := &e.Stylizer.font
	if !memo.metrics.valid || e.Stylizer.motion != nil || memo.key != e.fontMemoKey() {
		return ruleFontMetrics{}, false
	}
	return memo.metrics, true
}

// ruleFontMetrics resolves the element's font metrics for layout and
// remembers them for later passes and for the element's descendants.
func (e *Element) ruleFontMetrics() ruleFontMetrics {
	key := e.fontMemoKey()
	memo := &e.Stylizer.font
	animated := e.Stylizer.motion != nil
	if !animated && memo.metrics.valid && memo.key == key {
		return memo.metrics
	}
	parent, root := e.CSSParentFontSize(), e.CSSRootFontSize()
	size := root
	if e.Data != "html" {
		size = e.InheritedFontSize(parent, root)
	}
	metrics := ruleFontMetrics{size: size, parent: parent, root: root, valid: true}
	if !animated {
		*memo = fontMemo{metrics: metrics, key: key}
	}
	return metrics
}

func (e *Element) CSSParentFontSize() float32 {
	if e != nil {
		if e.Stylizer.fontMetrics.valid {
			return e.Stylizer.fontMetrics.parent
		}
		if parent := e.Parent.Value(); parent != nil {
			return parent.CSSFontSize()
		}
	}
	return 16 * e.UIScale()
}

func (e *Element) CSSRootFontSize() float32 {
	if e != nil {
		if e.Stylizer.fontMetrics.valid {
			return e.Stylizer.fontMetrics.root
		}
		if metrics, ok := e.rememberedFontMetrics(); ok {
			return metrics.root
		}
	}
	scale := e.UIScale()
	for ; e != nil; e = e.Parent.Value() {
		if e.Data == "html" {
			return e.cssMetricDeclaration("font-size").FontSize(e.fontContext(16*scale, 16*scale))
		}
	}
	return 16 * scale
}

// CSSFontWeight includes inherited declarations and the font shorthand.
func (e *Element) CSSFontWeight() string {
	for ; e != nil; e = e.Parent.Value() {
		switch weight := e.cssMetricDeclaration("font-weight").Str; weight {
		case "", "inherit", "unset":
			continue
		case "initial":
			return "normal"
		default:
			return weight
		}
	}
	return "normal"
}

func (e *Element) CSSFontSize() float32 {
	if e == nil {
		return 16 * e.UIScale()
	}
	if e.Stylizer.fontMetrics.valid {
		return e.Stylizer.fontMetrics.size
	}
	if metrics, ok := e.rememberedFontMetrics(); ok {
		return metrics.size
	}
	return e.ResolveFontSize(e.cssMetricDeclaration("font-size"))
}

// InheritedFontSize resolves this element's own declaration during a
// parent-to-child font update, including relative sizes and animated values.
func (e *Element) InheritedFontSize(parent, root float32) float32 {
	if metrics, ok := e.rememberedFontMetrics(); ok && metrics.parent == parent && metrics.root == root {
		return metrics.size
	}
	return e.cssMetricDeclaration("font-size").FontSize(e.fontContext(parent, root))
}

func (e *Element) ResolveFontSize(v style.Value) float32 {
	root := 16 * e.UIScale()
	parent := e.CSSParentFontSize()
	if e.Data != "html" {
		root = e.CSSRootFontSize()
	}
	return v.FontSize(e.fontContext(parent, root))
}

// Inherited unitless line heights retain their multiplier, not the ancestor's
// used pixel height. Lengths and percentages inherit as computed pixel lengths.
func (e *Element) cssLineHeight() (float32, bool) {
	if e == nil {
		return 1.5, true
	}
	v := e.cssMetricDeclaration("line-height")
	switch v.Str {
	case "", "inherit", "unset":
		return e.Parent.Value().cssLineHeight()
	case "normal", "initial":
		return 1.5, true
	}
	if n, ok := v.Number(); ok && n >= 0 {
		return n, true
	}
	n, err := v.ResolveLength(e.fontContext(e.CSSFontSize(), e.CSSRootFontSize()))
	if err != nil || n < 0 {
		return e.Parent.Value().cssLineHeight()
	}
	return n, false
}
func (e *Element) CSSLineHeight() float32 {
	n, factor := e.cssLineHeight()
	if factor {
		return n * e.CSSFontSize()
	}
	return n
}

// CollapseHTMLWhitespace keeps boundary separators and authored text separate.
// The formatter, not the parser, removes spaces at line boundaries.
func CollapseHTMLWhitespace(data string) string {
	if isCollapsedHTMLWhitespace(data) {
		return data
	}
	var b strings.Builder
	b.Grow(len(data))
	space := false
	for _, r := range data {
		ws := r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == '\f'
		if ws {
			if !space {
				b.WriteByte(' ')
			}
			space = true
		} else {
			b.WriteRune(r)
			space = false
		}
	}
	return b.String()
}

// isCollapsedHTMLWhitespace reports whether CollapseHTMLWhitespace would
// return data unchanged: its only whitespace is single spaces, and it is
// valid UTF-8, which collapsing would otherwise repair. Whitespace is ASCII,
// which no multi-byte rune contains, so the bytes can be checked one by one.
func isCollapsedHTMLWhitespace(data string) bool {
	space := false
	for i := 0; i < len(data); i++ {
		switch data[i] {
		case ' ':
			if space {
				return false
			}
			space = true
		case '\t', '\r', '\n', '\f':
			return false
		default:
			space = false
		}
	}
	return utf8.ValidString(data)
}

// collapsedData returns CollapseHTMLWhitespace(e.Data). Every restyle formats
// the text nodes it reaches again, mostly with unchanged data, so the result
// is kept until Data changes.
func (e *Element) collapsedData() string {
	if e.Data != e.collapsedFrom {
		e.collapsed, e.collapsedFrom = CollapseHTMLWhitespace(e.Data), e.Data
	}
	return e.collapsed
}

func (e *Element) CSSWhiteSpace() string {
	for e != nil {
		if raw := e.cssMetricDeclaration("white-space").Str; raw != "" && raw != "inherit" {
			return raw
		}
		e = e.Parent.Value()
	}
	return "normal"
}

func (e *Element) FilterValues() style.Values { return e.cssValues("filter", false) }

// inlineNeighbor follows nested inline boxes up to the nearest formatting
// context. Whitespace at its start or end contributes no advance.
func (e *Element) inlineNeighbor(direction int) *Element {
	for n := e; n != nil; {
		parent := n.Parent.Value()
		if parent == nil {
			break
		}
		index := slices.Index(parent.Children, n)
		if index < 0 {
			break
		}
		for i := index + direction; i >= 0 && i < len(parent.Children); i += direction {
			sibling := parent.Children[i]
			if sibling.IsText() {
				if sibling.Data != "" {
					return sibling
				}
				continue
			}
			switch sibling.CSSDisplayName() {
			case "none":
				continue
			case "inline", "inline-block", "inline-flex", "inline-grid":
				if sibling.Data != "br" {
					return sibling
				}
			}
			return nil
		}
		if parent.CSSDisplayName() != "inline" {
			break
		}
		n = parent
	}
	return nil
}

func endsWithCollapsibleSpace(e *Element) bool {
	for !e.IsText() {
		if len(e.Children) == 0 || e.CSSDisplayName() != "inline" {
			return false
		}
		e = e.Children[len(e.Children)-1]
	}
	if len(e.Data) == 0 {
		return false
	}
	return strings.ContainsRune(" \t\n\r\f", rune(e.Data[len(e.Data)-1]))
}

func (e *Element) LayoutText() string {
	mode := e.CSSWhiteSpace()
	switch mode {
	case "pre", "pre-wrap", "break-spaces":
		return e.Data
	case "pre-line":
		lines := strings.Split(e.Data, "\n")
		for i, line := range lines {
			lines[i] = strings.Trim(CollapseHTMLWhitespace(line), " ")
		}
		return strings.Join(lines, "\n")
	}
	text := e.collapsedData()
	if d := e.doc.Value(); d != nil && d.StandardsMode {
		if strings.HasPrefix(text, " ") {
			if previous := e.inlineNeighbor(-1); previous == nil || endsWithCollapsibleSpace(previous) {
				text = strings.TrimPrefix(text, " ")
			}
		}
		if strings.HasSuffix(text, " ") && e.inlineNeighbor(1) == nil {
			text = strings.TrimSuffix(text, " ")
		}
	}
	return text
}

func (d *Document) FormatTextNodes() {
	for _, e := range d.Elements {
		if e.IsText() {
			e.RefreshLayoutText()
		}
	}
}

func (e *Element) RefreshLayoutText() {
	if e.UI == nil || !e.IsText() {
		return
	}
	mode := e.CSSWhiteSpace()
	label := e.UI.ToLabel()
	label.SetWrap(mode != "pre" && mode != "nowrap")
	wrap := e.cssUsedDeclaration("overflow-wrap", "normal", true)
	label.SetBreakWords(wrap == "anywhere" || wrap == "break-word")
	text := e.LayoutText()
	if e.formattedText == text && e.hasFormattedText {
		return
	}
	e.formattedText, e.hasFormattedText = text, true
	if e.cssUsedDeclaration("text-transform", "none", true) == "none" {
		label.SetText(text)
	}
}

func (e *Element) CSSFontFamily() string {
	values := e.cssValues("font-family", true)
	if len(values) == 0 {
		return ""
	}
	for _, name := range values.FontFamilies() {
		if e.UI == nil || e.UI.Host() == nil || e.UI.Host().AssetDatabase() == nil {
			return name
		}
		host := e.UI.Host()
		if host.Window != nil {
			if host.FontCache().HasFace(rendering.FontFace(name)) {
				return name
			}
		} else if host.AssetDatabase().Exists(name + ".bin") {
			return name
		}
		switch strings.ToLower(name) {
		case "monospace":
			return string(rendering.FontMono)
		case "serif", "sans-serif", "system-ui", "cursive", "fantasy":
			return string(rendering.FontRegular)
		}
	}
	return string(rendering.FontRegular)
}
