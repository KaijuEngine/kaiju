/******************************************************************************/
/* html_parser.go                                                             */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"html/template"
	"log/slog"
	"path"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"weak"

	xhtml "golang.org/x/net/html"
	"kaijuengine.com/debug"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/css/syntax"
	"kaijuengine.com/engine/ui/markup/elements"
	"kaijuengine.com/klib"
	"kaijuengine.com/localization"
	"kaijuengine.com/lua"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

type TemplateIndexedAny struct {
	Idx   int
	Value any
}

var funcMap = template.FuncMap{
	"add":    func(a, b int) int { return a + b },
	"sub":    func(a, b int) int { return a - b },
	"mul":    func(a, b int) int { return a * b },
	"div":    func(a, b int) int { return a / b },
	"muladd": func(a, b, c int) int { return a*b + c },
	"addf":   func(a, b float32) float32 { return a + b },
	"subf":   func(a, b float32) float32 { return a - b },
	"mulf":   func(a, b float32) float32 { return a * b },
	"divf":   func(a, b float32) float32 { return a / b },
	"indexed": func(idx int, value any) TemplateIndexedAny {
		return TemplateIndexedAny{idx, value}
	},
	"count": func(count int) []int {
		out := make([]int, count)
		for i := 0; i < count; i++ {
			out[i] = i
		}
		return out
	},
}

type htmlInputType int

const (
	htmlInputTypeText htmlInputType = iota
	htmlInputTypeCheckbox
	htmlInputTypeEmail
	htmlInputTypeSlider
	htmlInputTypeNumber
	htmlInputTypePassword
	htmlInputTypePhone
	htmlInputTypeDatetime
)

func classifyHTMLInputType(rawType string) htmlInputType {
	switch strings.ToLower(strings.TrimSpace(rawType)) {
	case "checkbox", "radio":
		return htmlInputTypeCheckbox
	case "email":
		return htmlInputTypeEmail
	case "slider", "range":
		return htmlInputTypeSlider
	case "number":
		return htmlInputTypeNumber
	case "password":
		return htmlInputTypePassword
	case "tel":
		return htmlInputTypePhone
	case "datetime", "datetime-local", "date", "time":
		return htmlInputTypeDatetime
	default:
		// unknown input types default to text
		return htmlInputTypeText
	}
}

type Document struct {
	// StandardsMode enables HTML intrinsic sizes for unstyled native controls.
	StandardsMode bool
	// OnNavigate lets the host handle same-window links to another document.
	// Fragment links are resolved by the document itself.
	OnNavigate func(href string)
	host       weak.Pointer[engine.Host]
	// uiMan is a STRONG reference to the manager that owns this document's UI
	// elements. The manager's update is registered with only a weak self-ref and
	// is torn down by runtime.AddCleanup when the manager is GC'd, and elements
	// hold the manager weakly too. A dedicated manager (e.g. a floating overlay's
	// NewContext manager) therefore has no strong owner once its builder returns
	// and would be collected mid-use — its update stops (the overlay never
	// renders) and element.man goes nil (nil-deref on input). Keeping it alive as
	// long as the document lives ties the manager's lifetime to the widget; it is
	// released on Destroy (doc cleared) so the manager is then cleaned up.
	uiMan *ui.Manager
	// DOM parent links are weak. Keep html and head alive for rem, inherited
	// cursor state, and selectors that walk above the rendered body.
	domRoot           *Element
	Elements          []*Element
	TopElements       []*Element
	HeadElements      []*Element
	cleanup           runtime.Cleanup
	reflow            *reflowBinding
	groups            map[string][]*Element
	ids               map[string]*Element
	idsMutex          sync.RWMutex
	classElements     map[string][]*Element
	tagElements       map[string][]*Element
	style             style.StyleSheet
	stylizer          Stylizer
	stylesStale       bool         // a style-affecting change wasn't applied, so the next restyle covers everything
	ruleSets          ruleSetCache // shares computed styles between elements
	firstFocusElement *ui.UI
	lastFocusElement  *ui.UI
	fragmentStart     weak.Pointer[Element] // sequential focus starting point after following a fragment
	modal             *Element
	defaultSummaries  map[*Element]*Element
	backdrop          *Element
	restoreFocus      *ui.UI
	motion            documentMotion
	motionEvents      cssEventRegistry
	motionDestroyed   bool
	animationTime     float64
	animationFrozen   bool
	StyleTrace        func(style.Rule, error)
	cursorCache       map[string]*windowing.CSSCursor
	keyboardCallback  hid.KeyCallbackId
	keyboardWindow    weak.Pointer[windowing.Window]
	keyboardBound     bool
	navigationPaused  bool
	pointerFocus      bool
	funcMap           map[string]func(*Element)
	// scriptVM is the Lua VM scoped to this document. It is lazily created the
	// first time a <script> element is encountered and is closed by Destroy.
	// basePath is the directory of the originating HTML file, used to resolve
	// relative <script src="..."> paths against the asset database.
	scriptVM          *lua.State
	scriptElementRefs map[*Element]int
	scriptElements    []*Element
	basePath          string
	//Debug      struct {
	//	ReloadEventId events.Id
	//}
}

// Each registration has its own identity, even when returning to a previous
// host. Event IDs belong to the window that issued them.
type reflowBinding struct {
	host          weak.Pointer[engine.Host]
	win           weak.Pointer[windowing.Window]
	resize, scale events.Id
}

func (b *reflowBinding) remove() {
	if w := b.win.Value(); w != nil {
		w.OnResize.Remove(b.resize)
		w.OnDisplayScaleChanged.Remove(b.scale)
	}
}

func (d *Document) detachReflow() {
	if d.reflow != nil {
		d.cleanup.Stop()
		d.reflow.remove()
		d.reflow = nil
	}
}

func (d *Document) SetupStyle(style style.StyleSheet, host *engine.Host, stylizer Stylizer) {
	if b := d.reflow; b != nil && (b.host.Value() != host || b.win.Value() != host.Window) {
		d.detachReflow()
	}
	d.style = style
	d.stylizer = stylizer
	d.host = weak.Make(host)
	d.ApplyStyles()
	if d.keyboardBound && d.uiMan.Host == host && d.keyboardWindow.Value() != host.Window {
		d.bindKeyboard(host.Window)
	}
	if d.reflow != nil {
		return
	}
	b := &reflowBinding{host: d.host, win: weak.Make(host.Window)}
	d.reflow = b
	wd := weak.Make(d)
	apply := func() {
		sd := wd.Value()
		if sd == nil || sd.reflow != b {
			return
		}
		if h := b.host.Value(); h != nil && h.Window != nil && h.Window == b.win.Value() {
			sd.ApplyStyles()
		}
	}
	reflow := func() {
		if h := b.host.Value(); h != nil {
			h.RunOnMainThread(apply)
		}
	}
	b.resize = host.Window.OnResize.Add(reflow)
	b.scale = host.Window.OnDisplayScaleChanged.Add(reflow)
	d.cleanup = runtime.AddCleanup(d, func(b *reflowBinding) {
		if h := b.host.Value(); h != nil {
			h.RunOnMainThread(b.remove)
		}
	}, b)
}

func (h *Document) GetElementById(id string) (*Element, bool) {
	if e, ok := h.readId(id); ok {
		return e, ok
	} else {
		return nil, ok
	}
}

func (h *Document) GetElementsByGroup(group string) []*Element {
	if e, ok := h.groups[group]; ok {
		return e
	} else {
		return []*Element{}
	}
}

func (h *Document) reloadElementCaches() {
	h.recacheElementIds()
	h.recacheElementTags()
	h.recacheElementGroups()
	h.recacheElementClasses()
}

func (h *Document) recacheElementClasses() {
	clear(h.classElements)
	for i := range h.Elements {
		e := h.Elements[i]
		classList := e.ClassList()
		for _, c := range classList {
			if len(c) == 0 {
				continue
			}
			if m, ok := h.classElements[c]; ok {
				h.classElements[c] = append(m, e)
			} else {
				h.classElements[c] = []*Element{e}
			}
		}
	}
}

func (h *Document) recacheElementGroups() {
	clear(h.groups)
	for i := range h.Elements {
		e := h.Elements[i]
		if group := e.Attribute("group"); group != "" {
			g, ok := h.groups[group]
			if !ok {
				g = make([]*Element, 0, 1)
			}
			g = append(g, e)
			h.groups[group] = g
		}
	}
}

func (h *Document) recacheElementTags() {
	clear(h.tagElements)
	for i := range h.Elements {
		e := h.Elements[i]
		if e.IsText() {
			continue
		}
		if tag, ok := elements.ElementMap[strings.ToLower(e.Data)]; ok {
			h.tagElement(e, tag.Key())
		}
	}
}

func (h *Document) recacheElementIds() {
	h.idsMutex.Lock()
	defer h.idsMutex.Unlock()
	clear(h.ids)
	for i := range h.Elements {
		e := h.Elements[i]
		if id := e.Attribute("id"); id != "" {
			h.ids[id] = e
		}
	}
}

func (h *Document) GetElementsByClass(class string) []*Element {
	if e, ok := h.classElements[class]; ok {
		return e
	} else {
		return []*Element{}
	}
}

func (h *Document) GetElementsByTagName(tag string) []*Element {
	if e, ok := h.tagElements[tag]; ok {
		return e
	} else {
		return []*Element{}
	}
}

func TransformHTML(htmlStr string, withData any) (string, error) {
	return TransformHTMLWithMessages(htmlStr, withData, nil)
}

func TransformHTMLWithMessages(htmlStr string, withData any, messages *localization.Messages) (string, error) {
	tpl, err := template.New("html").Funcs(funcMap).Funcs(messages.TemplateFuncs()).Parse(htmlStr)
	if err != nil {
		return "", err
	}
	sb := strings.Builder{}
	if err := tpl.ExecuteTemplate(&sb, "html", withData); err != nil {
		slog.Error("there was an error in the html template", "error", err)
	}
	return sb.String(), nil
}

func (d *Document) createUIElement(uiMan *ui.Manager, e *Element, parent *ui.Panel) {
	if e.IsSelectOption() {
		return
	}
	// <script> tags are interpreted as Lua and should not produce UI panels.
	if e.IsScript() {
		return
	}
	appendElement := func(uiElm *ui.UI, panel *ui.Panel) *Element {
		e.UI = uiElm
		e.UIPanel = panel
		d.Elements = append(d.Elements, e)
		parent.AddChild(uiElm)
		return e
	}
	if e.IsText() {
		txt := CollapseHTMLWhitespace(e.Data)
		label := uiMan.Add().ToLabel()
		label.Init(txt)
		label.SetJustify(rendering.FontJustifyLeft)
		label.SetBaseline(rendering.FontBaselineLineBox)
		label.SetBGColor(matrix.ColorTransparent())
		if parent := e.Parent.Value(); parent != nil && parent.IsButton() && parent.UI != nil {
			label.Base().Layout().Stylizer = ui.StretchCenterStylizer{
				BasicStylizer: ui.BasicStylizer{Parent: weak.Make(parent.UI)},
			}
			label.SetJustify(rendering.FontJustifyCenter)
			label.SetBaseline(rendering.FontBaselineLineBox)
		}
		appendElement(label.Base(), nil)
	} else if tag, ok := elements.ElementMap[strings.ToLower(e.Data)]; ok {
		panel := uiMan.Add().ToPanel()
		host := uiMan.Host
		if e.inlineSVG != "" {
			tex, err := ui.InlineSVGTexture(host, e.inlineSVG)
			if err != nil {
				slog.Error("inline SVG", "error", err)
				panel.Init(nil, ui.ElementTypePanel)
			} else {
				panel.Base().ToImage().Init(tex)
				panel.DontFitContent()
				panel.Base().Layout().Scale(float32(tex.Width), float32(tex.Height))
			}
		} else if e.IsImage() {
			src := d.assetPath(d.basePath, e.Attribute("src"))
			var tex *rendering.Texture
			var err error
			var spriteJSON string
			if strings.HasSuffix(src, ".gif") {
				root := strings.TrimSuffix(src, ".gif")
				pngSrc := root + ".png"
				jsonSrc := pngSrc + ".json"
				assets := host.AssetDatabase()
				if !assets.Exists(jsonSrc) {
					slog.Error("failed to find the JSON for the sprite sheet", "png", pngSrc, "json", jsonSrc)
					return
				}
				if tex, err = host.TextureCache().Texture(pngSrc, textures.TextureFilterLinear); err != nil {
					slog.Error("failed to read the sprite sheet PNG file", "png", pngSrc, "error", err)
					return
				}
				if spriteJSON, err = assets.ReadText(jsonSrc); err != nil {
					slog.Error("failed to read the sprite sheet JSON file", "json", jsonSrc, "error", err)
					return
				}
				assets.Cache(jsonSrc, []byte(spriteJSON))
			} else {
				tex, err = host.TextureCache().Texture(src, textures.TextureFilterLinear)
			}
			missing := err != nil
			if err != nil {
				slog.Error(err.Error())
				tex, _ = host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
			}
			img := panel.Base().ToImage()
			if strings.HasSuffix(src, ".gif") {
				img.InitSpriteSheet(12, tex, spriteJSON)
				img.PlayAnimation()
			} else {
				img.Init(tex)
			}
			panel = (*ui.Panel)(img)
			if missing {
				panel.SetColor(matrix.ColorMagenta())
			}
		} else if e.IsInput() {
			initTextInput := func(inputType ui.InputType) {
				input := panel.Base().ToInput()
				input.Init(e.Attribute("placeholder"))
				input.SetType(inputType)
				input.SetInputMode(e.Attribute("inputmode"))
				input.SetRequired(e.HasAttribute("required"))
				input.SetTextWithoutEvent(e.Attribute("value"))
				d.linkFocusableElement(input.Base())
			}
			switch classifyHTMLInputType(e.Attribute("type")) {
			case htmlInputTypeCheckbox:
				cb := panel.Base().ToCheckbox()
				cb.Init()
				cb.SetRadio(strings.EqualFold(e.Attribute("type"), "radio"))
				cb.SetCheckedWithoutEvent(e.HasAttribute("checked"))
				cb.SetDisabled(e.HasAttribute("disabled"))
				panel.SetOverflow(ui.OverflowVisible)
			case htmlInputTypeSlider:
				slider := panel.Base().ToSlider()
				slider.Init()
				panel.DontFitContent()
				slider.SetValueWithoutEvent(e.sliderInitialValue())
				slider.SetDisabled(e.HasAttribute("disabled"))
				panel.SetOverflow(ui.OverflowVisible)
			case htmlInputTypeNumber:
				initTextInput(ui.InputTypeNumber)
			case htmlInputTypeEmail:
				initTextInput(ui.InputTypeEmail)
			case htmlInputTypePassword:
				initTextInput(ui.InputTypePassword)
			case htmlInputTypePhone:
				initTextInput(ui.InputTypePhone)
			case htmlInputTypeDatetime:
				initTextInput(ui.InputTypeDatetime)
			default:
				initTextInput(ui.InputTypeText)
			}
		} else if e.IsTextArea() {
			textarea := panel.Base().ToTextArea()
			textarea.Init(e.Attribute("placeholder"))
			textarea.SetRequired(e.HasAttribute("required"))
			textarea.SetTextWithoutEvent(e.textAreaInitialValue())
			textarea.SetDisabled(e.HasAttribute("disabled"))
			d.linkFocusableElement(textarea.Base())
		} else if e.IsSelect() {
			sel := panel.Base().ToSelect()
			options, selected := selectOptions(e)
			sel.Init("", options)
			sel.PickOptionWithoutEvent(selected)
			sel.SetDisabled(e.HasAttribute("disabled"))
		} else if e.IsProgress() {
			// <progress> renders as a read-only progress bar. The value is
			// normalized against max (HTML default max is 1) and the fill is
			// driven by game code through ProgressBar.SetValue.
			bar := panel.Base().ToProgressBar()
			var tex *rendering.Texture
			if host.HasRenderer() {
				tex, _ = host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
			}
			bar.Init(tex, tex)
			panel.DontFitContent()
			panel.SetOverflow(ui.OverflowVisible)
			max := float32(1)
			if a := e.Attribute("max"); a != "" {
				if f, err := strconv.ParseFloat(a, 32); err == nil && f > 0 {
					max = float32(f)
				}
			}
			if a := e.Attribute("value"); a != "" {
				if f, err := strconv.ParseFloat(a, 32); err == nil {
					bar.SetValue(float32(f) / max)
				}
			}
		} else {
			panel.Init(nil, ui.ElementTypePanel)
			panel.SetOverflow(ui.OverflowVisible)
		}
		entry := appendElement(panel.Base(), panel)
		syncElementDisabledState(entry)
		if !e.IsTextArea() && e.inlineSVG == "" {
			for i := range e.Children {
				d.createUIElement(uiMan, e.Children[i], panel)
			}
		}
		id := e.Attribute("id")
		group := e.Attribute("group")
		if len(id) > 0 {
			d.setId(id, entry)
			panel.Base().Entity().SetName(id)
		} else {
			panel.Base().Entity().SetName(e.Attribute("name"))
		}
		if len(group) > 0 {
			d.groups[group] = append(d.groups[group], entry)
		}
		classList := e.ClassList()
		for _, c := range classList {
			if len(c) == 0 {
				continue
			}
			if m, ok := d.classElements[c]; ok {
				d.classElements[c] = append(m, entry)
			} else {
				d.classElements[c] = []*Element{entry}
			}
		}
		d.tagElement(entry, tag.Key())
	}
}

func (e *Element) textAreaInitialValue() string {
	if e.HasAttribute("value") {
		return e.Attribute("value")
	}
	return strings.ReplaceAll(e.textContent(), "\r", "")
}

func (e *Element) sliderInitialValue() float32 {
	v, err := strconv.ParseFloat(e.Attribute("value"), 32)
	if err != nil {
		return 0
	}
	return float32(v)
}

func (e *Element) textContent() string {
	sb := strings.Builder{}
	var collect func(target *Element)
	collect = func(target *Element) {
		if target.Type == xhtml.TextNode {
			sb.WriteString(target.Data)
			return
		}
		for i := range target.Children {
			collect(target.Children[i])
		}
	}
	collect(e)
	return sb.String()
}

func (d *Document) linkFocusableElement(next *ui.UI) {
	if d.keyboardBound || next == nil {
		return
	}
	if d.firstFocusElement == nil {
		d.firstFocusElement = next
	}
	if d.lastFocusElement != nil {
		setNextFocusableElement(d.lastFocusElement, next)
	}
	d.lastFocusElement = next
	setNextFocusableElement(d.lastFocusElement, d.firstFocusElement)
}

func setNextFocusableElement(current, next *ui.UI) {
	if current == nil {
		return
	}
	switch current.Type() {
	case ui.ElementTypeInput:
		current.ToInput().SetNextFocusedElement(next)
	case ui.ElementTypeTextArea:
		current.ToTextArea().SetNextFocusedElement(next)
	}
}

func elementSupportsDisabled(elm *Element) bool {
	return elm != nil && (elm.IsInput() || elm.IsButton() || elm.IsSelect() || elm.IsTextArea())
}

func syncElementDisabledState(elm *Element) {
	if !elementSupportsDisabled(elm) || elm.UI == nil {
		return
	}
	elm.UI.SetDisabled(elm.HasAttribute("disabled"))
}

func (d *Document) tagElement(elm *Element, tag string) {
	if m, ok := d.tagElements[tag]; ok {
		d.tagElements[tag] = append(m, elm)
	} else {
		d.tagElements[tag] = []*Element{elm}
	}
}

func (d *Document) setupBody(h *Element, uiMan *ui.Manager) *Element {
	body := h.Body()
	bodyPanel := uiMan.Add().ToPanel()
	bodyPanel.Init(nil, ui.ElementTypePanel)
	bodyPanel.AllowClickThrough()
	bodyPanel.DontFitContent()
	bodyPanel.Base().Clean()
	body.UI = bodyPanel.Base()
	body.UIPanel = bodyPanel
	d.indexElement(body)
	return body
}

func DocumentFromHTMLString(uiMan *ui.Manager, htmlStr string, withData any, funcMap map[string]func(*Element)) *Document {
	return DocumentFromHTMLStringWithMode(uiMan, htmlStr, "", withData, funcMap, false)
}

// DocumentFromHTMLStringWithMode applies the document mode when binding native elements.
func DocumentFromHTMLStringWithMode(uiMan *ui.Manager, htmlStr, basePath string, withData any, funcMap map[string]func(*Element), standard bool) *Document {
	parsed := &Document{
		StandardsMode: standard,
		uiMan:         uiMan,
		Elements:      make([]*Element, 0),
		groups:        map[string][]*Element{},
		ids:           map[string]*Element{},
		classElements: map[string][]*Element{},
		tagElements:   map[string][]*Element{},
		HeadElements:  make([]*Element, 0),
		funcMap:       funcMap,
		basePath:      basePath,
	}
	var messages *localization.Messages
	if uiMan != nil && uiMan.Host != nil {
		messages = uiMan.Host.Messages
	}
	transformed, err := TransformHTMLWithMessages(htmlStr, withData, messages)
	if err != nil {
		slog.Error("failed to parse the html file", "error", err)
		return parsed
	}
	parsed.StandardsMode = standard || hasHTML5Doctype(transformed)
	h := NewHTML(transformed)
	parsed.domRoot = h
	body := parsed.setupBody(h, uiMan)
	bodyPanel := body.UIPanel
	bodyPanel.Base().Entity().SetName("htmlBody")
	for i := range body.Children {
		idx := len(parsed.Elements)
		parsed.createUIElement(uiMan, body.Children[i], bodyPanel)
		if idx < len(parsed.Elements) {
			parsed.TopElements = append(parsed.TopElements, parsed.Elements[idx])
		}
	}
	for i := range parsed.Elements {
		setupEvents(parsed.Elements[i], parsed.funcMap)
		parsed.bindControl(parsed.Elements[i])
	}
	for _, elm := range h.Children[len(h.Children)-1].Children {
		if elm.Data == "head" {
			for _, child := range elm.Children {
				parsed.HeadElements = append(parsed.HeadElements, child)
			}
		}
	}
	parsed.runScripts(h.FindElementsByTag("script"))
	return parsed
}

func (d *Document) IsActive() bool {
	anyActive := false
	for i := range d.Elements {
		anyActive = anyActive || d.Elements[i].UI.Entity().IsActive()
	}
	return anyActive
}

func (d *Document) Activate() {
	for _, e := range d.Elements {
		e.UI.SetDocumentHidden(false)
	}
	if d.backdrop != nil {
		d.backdrop.UI.SetDocumentHidden(false)
	}
}

func (d *Document) Deactivate() {
	// Suspend the body and any detached roots (such as modal dialogs).
	// Activating every child directly would override its local visibility.
	for i, e := range d.Elements {
		if i == 0 || e.UI.Entity().Parent == nil {
			e.UI.SetDocumentHidden(true)
		}
	}
	if d.backdrop != nil {
		d.backdrop.UI.SetDocumentHidden(true)
	}
}

func (d *Document) Destroy() {
	if d.motionDestroyed {
		return
	}
	d.detachReflow()
	if w := d.keyboardWindow.Value(); w != nil {
		w.Keyboard.RemoveKeyCallback(d.keyboardCallback)
	}
	if d.modal != nil {
		d.CloseDialog(d.modal)
	}
	d.destroyMotion()
	for _, e := range d.TopElements {
		if e.Parent.Value() != nil {
			for i, c := range e.Parent.Value().Children {
				if c == e {
					parent := e.Parent.Value()
					parent.Children = slices.Delete(parent.Children, i, i+1)
					if parent.UI != nil {
						parent.UI.SetDirty(ui.DirtyTypeLayout)
					}
					break
				}
			}
		}
	}
	if host := d.host.Value(); host != nil {
		for _, e := range d.Elements {
			if e.UI != nil {
				if e.UI.IsType(ui.ElementTypeSelect) {
					host.DestroyEntity(e.UI.ToSelect().OptionsPanel().Base().Entity())
				}
				host.DestroyEntity(e.UI.Entity())
			}
		}
	}
	if d.scriptVM != nil {
		d.scriptVM.Close()
		d.scriptVM = nil
	}
	clear(d.funcMap)
	*d = Document{motionDestroyed: true}
}

// runScripts executes the Lua source of each <script> element against a Lua VM
// scoped to this document. The VM is created lazily the first time a script is
// encountered, so documents without scripts pay no setup cost. Inline script
// content is run verbatim; <script src="..."> content is read from the asset
// database relative to the document's basePath. Execution errors are logged and
// the remaining scripts still run so the document builds.
func (d *Document) runScripts(scripts []*Element) {
	if len(scripts) == 0 {
		return
	}
	if d.scriptVM == nil {
		vm, err := newDocumentVM()
		if err != nil {
			slog.Error("failed to create the document lua VM", "error", err)
			return
		}
		d.scriptVM = vm
		// Expose the document Element tree to Lua (document + Element globals).
		// Registered once, immediately after the VM is created and before any
		// <script> runs, so inline and src-backed scripts can query the DOM.
		d.registerDOMBindings()
	}
	for _, script := range scripts {
		if script == nil || !script.IsScript() {
			continue
		}
		src := script.Attribute("src")
		code := ""
		name := "@script"
		if src != "" {
			resolved := resolveScriptSrc(d.basePath, src)
			if resolved == "" {
				slog.Error("failed to resolve script src", "src", src, "basePath", d.basePath)
				continue
			}
			var err error
			code, err = d.uiMan.Host.AssetDatabase().ReadText(resolved)
			if err != nil {
				slog.Error("failed to read script src", "src", src, "path", resolved, "error", err)
				continue
			}
			name = "@" + resolved
		} else {
			code = script.textContent()
		}
		if err := lua.DoStringNamed(d.scriptVM, code, name); err != nil {
			slog.Error("failed to execute document script", "script", name, "error", err)
		}
	}
}

// resolveScriptSrc resolves a <script src="..."> path relative to the
// document's basePath (the path of the originating HTML file). It mirrors the
// include-path rules used by markup's kaiju-include expansion: absolute roots
// and "editor/"-prefixed paths are kept as-is (leading slash stripped), and
// relative paths are joined to the directory containing the HTML file. A
// relative path with an empty basePath cannot be resolved and returns "".
func resolveScriptSrc(basePath, src string) string {
	// Detect URL/root prefixes before cleaning: path.Clean mangles "://" by
	// collapsing the double slash into a single one.
	if strings.Contains(src, "://") {
		return src
	}
	src = filepathToSlash(path.Clean(src))
	if strings.HasPrefix(src, "/") || strings.HasPrefix(src, "editor/") {
		return strings.TrimPrefix(src, "/")
	}
	if basePath == "" {
		return ""
	}
	return path.Clean(path.Join(path.Dir(filepathToSlash(basePath)), src))
}

func filepathToSlash(p string) string {
	return strings.ReplaceAll(p, "\\", "/")
}

func (d *Document) MarkDirty() {
	for i := range d.Elements {
		d.Elements[i].UI.SetDirty(ui.DirtyTypeGenerated)
	}
}

func (d *Document) Clean() {
	if len(d.Elements) > 0 {
		d.Elements[0].UI.Clean()
	}
}

func (d *Document) indexElement(elm *Element) {
	d.bindControl(elm)
	d.Elements = append(d.Elements, elm)
	d.stylesStale = true
	if id := elm.Attribute("id"); id != "" {
		d.setId(id, elm)
	}
	if group := elm.Attribute("group"); group != "" {
		d.groups[group] = append(d.groups[group], elm)
	}
	if tag, ok := elements.ElementMap[strings.ToLower(elm.Data)]; ok {
		d.tagElement(elm, tag.Key())
	}
	for _, c := range elm.ClassList() {
		if len(c) == 0 {
			continue
		}
		if m, ok := d.classElements[c]; ok {
			d.classElements[c] = append(m, elm)
		} else {
			d.classElements[c] = []*Element{elm}
		}
	}
}

func (d *Document) removeIndexedElement(elm *Element) {
	d.stylesStale = true
	elm.Stylizer.ReleaseStyle()
	delete(d.defaultSummaries, elm)
	for _, source := range d.Elements {
		delete(source.dependents, elm)
	}
	elm.doc = weak.Pointer[Document]{}
	for i, e := range d.Elements {
		if e == elm {
			d.Elements = klib.RemoveUnordered(d.Elements, i)
			break
		}
	}
	d.removeId(elm.Attribute("id"))
	if group := elm.Attribute("group"); group != "" {
		for i := range d.groups[group] {
			if d.groups[group][i] == elm {
				// TODO:  Is sorted remove required here?
				d.groups[group] = slices.Delete(d.groups[group], i, i+1)
				break
			}
		}
	}
	if tag, ok := elements.ElementMap[strings.ToLower(elm.Data)]; ok {
		if _, ok := d.tagElements[tag.Key()]; ok {
			for i := range d.tagElements[tag.Key()] {
				if d.tagElements[tag.Key()][i] == elm {
					// TODO:  Is sorted remove required here?
					d.tagElements[tag.Key()] = slices.Delete(d.tagElements[tag.Key()], i, i+1)
					break
				}
			}
		}
	}
	for _, c := range elm.ClassList() {
		if len(c) == 0 {
			continue
		}
		if _, ok := d.classElements[c]; !ok {
			continue
		}
		for i := range d.classElements[c] {
			if d.classElements[c][i] == elm {
				// TODO:  Is sorted remove required here?
				d.classElements[c] = slices.Delete(d.classElements[c], i, i+1)
				break
			}
		}
	}
}

func (d *Document) AddChildElement(parent *Element, elm *Element) {
	parent.Children = append(parent.Children, elm)
	d.indexElement(elm)
}

// RemoveElement removes the specified element from the document by first
// recursively removing all child elements, then removing the element from
// its parent's children list, destroying the UI entity, and updating the
// document's element caches. Finally, it reapplies all document styles.
//
// Parameters:
//   - elm: pointer to the Element to be removed from the document
//
// The function performs the following operations:
// 1. Recursively removes all child elements starting from the last child
// 2. Removes the element from its parent's Children list if it has a parent
// 3. Destroys the UI entity associated with the element
// 4. Updates the parent's layout dirty flag
// 5. Removes the element from document's indexed elements
// 6. Applies all document styles to reflect changes
func (d *Document) RemoveElement(elm *Element) {
	d.RemoveElementWithoutApplyStyles(elm)
	d.ApplyStyles()
}

func (d *Document) RemoveElementWithoutApplyStyles(elm *Element) {
	for _, g := range elm.Generated {
		if g != nil {
			g.Stylizer.ReleaseStyle()
		}
	}
	for _, g := range elm.progressParts {
		if g != nil {
			g.Stylizer.ReleaseStyle()
		}
	}
	for i := len(elm.Children) - 1; i >= 0; i-- {
		d.RemoveElementWithoutApplyStyles(elm.Children[i])
	}
	if elm.Parent.Value() != nil {
		for i, c := range elm.Parent.Value().Children {
			if c == elm {
				if host := d.host.Value(); host != nil && c.UI != nil {
					host.DestroyEntity(c.UI.Entity())
				}
				parent := elm.Parent.Value()
				parent.Children = slices.Delete(parent.Children, i, i+1)
				if parent.UI != nil {
					parent.UI.SetDirty(ui.DirtyTypeLayout)
				}
				break
			}
		}
	}
	d.removeIndexedElement(elm)
}

// SetElementClassesWithoutApply updates the class list of the given element
// without applying styles or dirtying live UI. It removes the element from its
// previous class lists, sets the new classes, and updates the document's
// classElements map. Call ApplyStyles after batching changes.
//
// Parameters:
//   - elm: pointer to the Element whose classes will be updated
//   - classes: variadic string parameters representing the new class names
//
// The function performs the following operations:
// 1. Sorts both the input classes and existing element classes
// 2. Returns early if classes are identical
// 3. Removes element from previous class lists in classElements map
// 4. Sets the new class list on the element
// 5. Adds element to the appropriate class lists in classElements map
func (d *Document) SetElementClassesWithoutApply(elm *Element, classes ...string) {
	if before, changed := d.updateElementClasses(elm, classes); changed {
		d.deferRestyle(d.style.ClassChangeScope(before, classes))
	}
}

// SetElementClasses updates the class list of the given element and restyles
// the elements the change can affect (see restyle).
//
// Parameters:
//   - elm: pointer to the Element whose classes will be updated
//   - classes: variadic string parameters representing the new class names
func (d *Document) SetElementClasses(elm *Element, classes ...string) {
	scope := style.ScopeNone
	if before, changed := d.updateElementClasses(elm, classes); changed {
		scope = d.style.ClassChangeScope(before, classes)
	}
	d.restyle(elm, scope)
}

// updateElementClasses sorts classes, gives them to elm and updates the
// class index, unless elm already has them. It returns the classes elm had.
func (d *Document) updateElementClasses(elm *Element, classes []string) (before []string, changed bool) {
	elmClasses := elm.ClassList()
	sort.Strings(classes)
	sort.Strings(elmClasses)
	if klib.SlicesAreTheSame(classes, elmClasses) {
		return elmClasses, false
	}
	for i := range elmClasses {
		elms := d.classElements[elmClasses[i]]
		target := slices.Index(elms, elm)
		if target >= 0 {
			d.classElements[elmClasses[i]] = slices.Delete(elms, target, target+1)
		}
	}
	elm.setClasses(classes)
	for _, c := range classes {
		if len(c) == 0 {
			continue
		}
		if m, ok := d.classElements[c]; ok {
			d.classElements[c] = append(m, elm)
		} else {
			d.classElements[c] = []*Element{elm}
		}
	}
	return elmClasses, true
}

// SetElementStylePropertyWithoutApply adds or overwrites a single inline CSS
// property on the given element without applying styles or dirtying live UI.
// This is useful when changing several runtime style values before calling
// ApplyStyles once.
func (d *Document) SetElementStylePropertyWithoutApply(elm *Element, property, value string) {
	if d.updateElementStyleProperty(elm, property, value) {
		d.deferRestyle(d.ownAttributeChangeScope("style"))
	}
}

// SetElementStyleProperty adds or overwrites a single inline CSS property on
// the given element and restyles the elements the change can affect.
func (d *Document) SetElementStyleProperty(elm *Element, property, value string) {
	scope := style.ScopeNone
	if d.updateElementStyleProperty(elm, property, value) {
		scope = d.ownAttributeChangeScope("style")
	}
	d.restyle(elm, scope)
}

// updateElementStyleProperty sets one inline declaration on elm and reports
// whether its style attribute changed.
func (d *Document) updateElementStyleProperty(elm *Element, property, value string) bool {
	property = strings.TrimSpace(property)
	value = strings.TrimSpace(value)
	value = strings.TrimSuffix(value, ";")
	value = strings.TrimSpace(value)
	if property == "" {
		return false
	}
	next := setInlineStyleProperty(elm.Attribute("style"), property, value)
	if next == elm.Attribute("style") {
		return false
	}
	elm.setAttribute("style", next)
	return true
}

func (d *Document) SetElementDisabled(elm *Element, disabled bool) {
	if elm == nil || !elementSupportsDisabled(elm) {
		return
	}
	scope := style.ScopeNone
	if elm.HasAttribute("disabled") != disabled {
		scope = d.ownAttributeChangeScope("disabled")
	}
	if disabled {
		elm.setAttribute("disabled", "")
	} else {
		elm.removeAttribute("disabled")
	}
	syncElementDisabledState(elm)
	if d.stylizer != nil {
		d.restyle(elm, scope)
	}
}

func setInlineStyleProperty(style, property, value string) string {
	return syntax.SetDeclaration(style, property, value)
}

// ApplyStyles will go through and apply styles to all elements within the
// document. This is typically used after [SetElementClassesWithoutApply]. The
// typical flow is to call [SetElementClassesWithoutApply] in a loop to change
// styles of many elements at the same time, then apply styles after.
func (d *Document) ApplyStyles() {
	d.stylesStale = false
	d.stylizer.ApplyStyles(d.style, d)
}

// ApplySubtreeStyles rematches a local change, including descendant selectors
// and inherited styles. Use ApplyStyles if siblings or ancestors can also match.
func (d *Document) ApplySubtreeStyles(root *Element) {
	z, ok := d.stylizer.(elementStylizer)
	if !ok {
		d.ApplyStyles()
		return
	}
	d.applyTreeStyles(z, root)
}

// DuplicateElement will create a duplicate of a given element, nesting it under
// the same parent as the given element (at the end). If you wish to just
// duplicate an element and use one of the Insert functions, then use
// Element.Clone followed by an Insert function instead
func (d *Document) DuplicateElement(elm *Element) *Element {
	cpy := d.DuplicateElementWithoutApplyStyles(elm)
	d.ApplyStyles()
	return cpy
}

func (d *Document) DuplicateElementWithoutApplyStyles(elm *Element) *Element {
	cpy := elm.Clone(elm.Parent.Value())
	if elm.Attribute("id") != "" {
		cpy.SetAttribute("id", "")
	}
	d.appendElement(cpy)
	return cpy
}

func (d *Document) SetupInputTabIndexs() {
	// Document navigation already handles Tab. Linking the inputs as well
	// would move focus twice for a single keypress.
	if d.keyboardBound {
		return
	}
	var firstInput *ui.UI
	var lastInput *ui.UI
	var setupTabs func(e *Element)
	setupTabs = func(e *Element) {
		if e.UI == nil || e.IsText() {
			return
		}
		if e.UI.IsType(ui.ElementTypeInput) || e.UI.IsType(ui.ElementTypeTextArea) {
			if firstInput == nil {
				firstInput = e.UI
			}
			if lastInput != nil {
				setNextFocusableElement(lastInput, e.UI)
			}
			lastInput = e.UI
		} else {
			for _, c := range e.Children {
				setupTabs(c)
			}
		}
	}
	for _, h := range d.TopElements {
		setupTabs(h)
	}
	if lastInput != nil {
		setNextFocusableElement(lastInput, firstInput)
	}
}

func (d *Document) DuplicateElementToParent(elm, parent *Element) *Element {
	cpy := elm.Clone(elm.Parent.Value())
	if elm.Attribute("id") != "" {
		cpy.SetAttribute("id", "")
	}
	d.appendElement(cpy)
	d.ChangeElementParentWithoutApply(cpy, parent)
	d.ApplyStyles()
	return cpy
}

// DuplicateElementToParentWithoutApplyStyles appends a template directly
// under its destination. Cloning under a hidden template container first
// would also deactivate its controls. Index only the new tree so creating
// a panel of rows does not rebuild every document index for every row.
func (d *Document) DuplicateElementToParentWithoutApplyStyles(elm, parent *Element) *Element {
	cpy := elm.Clone(parent)
	cpy.RemoveAttribute("id")
	var add func(*Element)
	add = func(e *Element) {
		if e.UI != nil {
			setupEvents(e, d.funcMap)
			d.indexElement(e)
		}
		for _, child := range e.Children {
			add(child)
		}
	}
	add(cpy)
	return cpy
}

// DuplicateElementRepeat is the same as [DuplicateElement], but will duplicate
// the element a specified number of times. This is an optimization to avoid
// calling [ApplyStyles] on each duplicated element and instead call it at the
// end, after all copies are created.
func (d *Document) DuplicateElementRepeat(elm *Element, count int) []*Element {
	elms := d.DuplicateElementRepeatWithoutApplyStyles(elm, count)
	d.ApplyStyles()
	return elms
}

func (d *Document) DuplicateElementRepeatWithoutApplyStyles(elm *Element, count int) []*Element {
	elms := make([]*Element, count)
	for i := range count {
		elms[i] = elm.Clone(elm.Parent.Value())
		if elm.Attribute("id") != "" {
			elms[i].SetAttribute("id", "")
		}
		d.appendElementTree(elms[i])
	}
	if count > 0 {
		d.reloadElementCaches()
	}
	return elms
}

func (d *Document) SetElementIdWithoutApplyStyles(elm *Element, id string) {
	defer tracing.NewRegion("Document.SetElementIdWithoutApplyStyles").End()
	if before, changed := d.updateElementId(elm, id); changed {
		d.deferRestyle(d.style.IDChangeScope(before, id))
	}
}

// SetElementId changes the id of elm and restyles the elements the change
// can affect.
func (d *Document) SetElementId(elm *Element, id string) {
	defer tracing.NewRegion("Document.SetElementId").End()
	scope := style.ScopeNone
	if before, changed := d.updateElementId(elm, id); changed {
		scope = d.style.IDChangeScope(before, id)
	}
	d.restyle(elm, scope)
}

// updateElementId gives elm the id and updates the id index. It returns the
// id elm had and whether its id attribute changed.
func (d *Document) updateElementId(elm *Element, id string) (before string, changed bool) {
	before = elm.Attribute("id")
	changed = !elm.HasAttribute("id") || before != id
	if before != "" {
		d.removeId(before)
	}
	elm.setAttribute("id", id)
	if id != "" {
		d.setId(id, elm)
	}
	return before, changed
}

func (d *Document) ChangeElementParent(child, parent *Element) {
	d.ChangeElementParentWithoutApply(child, parent)
	d.ApplyStyles()
}

func (d *Document) ChangeElementParentWithoutApply(child, parent *Element) {
	// Check to see if anywhere in newParent's hierarchy is this entity
	// if so, then set it's direct descendant to take this entity's parent.
	{
		p := parent
		for p != nil {
			if p.Parent.Value() == child {
				d.ChangeElementParentWithoutApply(p, child.Parent.Value())
				break
			}
			p = p.Parent.Value()
		}
	}
	current := child.Parent.Value()
	if current != nil {
		current.Children = klib.SlicesRemoveElement(current.Children, child)
		child.Parent = weak.Make[Element](nil)
		current.UI.ToPanel().RemoveChild(child.UI)
	}
	parent.Children = append(parent.Children, child)
	child.Parent = weak.Make(parent)
	parent.UIPanel.AddChild(child.UI)
	invalidateFontMetrics()
	d.stylesStale = true
}

func (d *Document) appendElement(elm *Element) {
	d.appendElementTree(elm)
	d.reloadElementCaches()
}

func (d *Document) appendElementTree(elm *Element) {
	d.stylesStale = true
	var addChildren func(target *Element)
	addChildren = func(target *Element) {
		if target.UI != nil {
			d.Elements = append(d.Elements, target)
			setupEvents(target, d.funcMap)
			if d.StandardsMode {
				d.bindControl(target)
			}
		}
		for i := range target.Children {
			addChildren(target.Children[i])
		}
	}
	addChildren(elm)
}

// SortChildrenWithoutApply keeps DOM order and layout order in sync, preserving
// the slots occupied by native controls such as scrollbars. Apply styles once
// after a batch so structural selectors see the final sibling order.
func (d *Document) SortChildrenWithoutApply(parent *Element, compare func(a, b *Element) int) {
	if slices.IsSortedFunc(parent.Children, compare) {
		return
	}
	d.stylesStale = true
	slices.SortStableFunc(parent.Children, compare)
	ordered := make([]*engine.Entity, 0, len(parent.Children))
	members := make(map[*engine.Entity]bool, len(parent.Children))
	for _, child := range parent.Children {
		if child.UI != nil && child.UI.Entity().Parent == parent.UI.Entity() {
			entity := child.UI.Entity()
			ordered = append(ordered, entity)
			members[entity] = true
		}
	}
	for i, entity := range parent.UI.Entity().Children {
		if members[entity] {
			parent.UI.Entity().Children[i] = ordered[0]
			ordered = ordered[1:]
		}
	}
	parent.UI.SetDirty(ui.DirtyTypeGenerated)
}

func (d *Document) isElementInDocument(elm *Element) bool {
	for i := range d.Elements {
		if d.Elements[i] == elm {
			return true
		}
	}
	return false
}

// InsertElementBefore inserts the given element elm into the document before
// the specified element before. It handles the removal of elm from its current
// parent if it has one, and then inserts it into the children of before's
// parent at the correct position. The function ensures that elm is properly
// added to the document's element list and updates all necessary caches and
// styles after the insertion.
//
// Parameters:
//   - elm: the element to be inserted
//   - before: the element before which elm should be inserted
//
// Preconditions:
//   - Both elm and before must not be nil (enforced by debug.Ensure)
func (d *Document) InsertElementBefore(elm *Element, before *Element) {
	debug.Ensure(elm != nil)
	debug.Ensure(before != nil)
	parent := before.Parent.Value()
	idx := -1
	if parent != nil {
		idx = parent.IndexOfChild(before)
	}
	d.insertElementAt(elm, before.Parent.Value(), idx)
}

// InsertElementAfter inserts the given element elm into the document after
// the specified element after. It handles the removal of elm from its current
// parent if it has one, and then inserts it into the children of after's
// parent at the correct position. The function ensures that elm is properly
// added to the document's element list and updates all necessary caches and
// styles after the insertion.
//
// Parameters:
//   - elm: the element to be inserted
//   - after: the element after which elm should be inserted
//
// Preconditions:
//   - Both elm and after must not be nil (enforced by debug.Ensure)
func (d *Document) InsertElementAfter(elm *Element, after *Element) {
	debug.Ensure(elm != nil)
	debug.Ensure(after != nil)
	parent := after.Parent.Value()
	idx := -1
	if parent != nil {
		idx = parent.IndexOfChild(after) + 1
	}
	d.insertElementAt(elm, after.Parent.Value(), idx)
}

func (d *Document) insertElementAt(elm *Element, parent *Element, index int) {
	fromParent := elm.Parent.Value()
	if fromParent != nil {
		idx := fromParent.IndexOfChild(elm)
		fromParent.Children = slices.Delete(fromParent.Children, idx, idx+1)
		elm.Parent = weak.Make[Element](nil)
	}
	if parent != nil {
		parent.Children = slices.Insert(parent.Children, index, elm)
		elm.Parent = weak.Make(parent)
		parent.UI.ToPanel().InsertChild(elm.UI, index)
	}
	if !d.isElementInDocument(elm) {
		d.appendElement(elm)
	}
	d.ApplyStyles()
}

func (d *Document) setId(id string, elm *Element) {
	d.idsMutex.Lock()
	d.ids[id] = elm
	d.idsMutex.Unlock()
}

func (d *Document) readId(id string) (*Element, bool) {
	d.idsMutex.RLock()
	out, ok := d.ids[id]
	d.idsMutex.RUnlock()
	return out, ok
}

func (d *Document) removeId(id string) {
	d.idsMutex.Lock()
	delete(d.ids, id)
	d.idsMutex.Unlock()
}

// AssetPath resolves a reference against its stylesheet or owning HTML asset,
// with support for existing database-root keys in game and editor templates.
func (e *Element) AssetPath(key string) string {
	if d := e.doc.Value(); d != nil {
		owner := e.Stylizer.activeStylesheet
		if owner == "" {
			owner = d.basePath
		}
		return d.assetPath(owner, key)
	}
	return key
}
func (d *Document) assetPath(owner, key string) string {
	if key == "" || strings.HasPrefix(key, "data:") {
		return key
	}
	resolved := resolveScriptSrc(owner, key)
	if resolved == "" {
		return key
	}
	if d.uiMan != nil && d.uiMan.Host != nil {
		if db := d.uiMan.Host.AssetDatabase(); db != nil && !db.Exists(resolved) && db.Exists(key) {
			return key
		}
	}
	return resolved
}

func hasHTML5Doctype(source string) bool {
	tokens := xhtml.NewTokenizer(strings.NewReader(strings.TrimPrefix(source, "\uFEFF")))
	for {
		switch tokens.Next() {
		case xhtml.CommentToken:
			continue
		case xhtml.TextToken:
			if strings.TrimSpace(string(tokens.Text())) != "" {
				return false
			}
		case xhtml.DoctypeToken:
			return strings.EqualFold(strings.TrimSpace(tokens.Token().Data), "html")
		default:
			return false
		}
	}
}
