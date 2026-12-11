/******************************************************************************/
/* html_lua_dom.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"reflect"
	"slices"
	"weak"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/plugins/lua"
)

// luaGoPtrField is the table field that carries a VM-local handle on a Lua
// object. It mirrors scripting's unexported goPtrField so that document DOM
// objects follow the same object model as reflected scripting types.
const luaGoPtrField = "_goPtr"

// registerDOMBindings exposes the document's Element tree to the document-scoped
// Lua VM. It installs two globals:
//
//   - document: a table of query methods (getElementById, getElementsByClassName,
//     getElementsByTagName) operating on the owning Document.
//   - Element:  a type table whose methods operate on a wrapped *Element (the
//     receiver carries its VM-local handle in luaGoPtrField).
//
// It is called once, right after the document VM is created in runScripts, and
// requires d.scriptVM to be non-nil. No-op otherwise.
func (d *Document) registerDOMBindings() {
	vm := d.scriptVM
	if vm == nil {
		return
	}

	// document global.
	vm.NewTable()
	vm.PushGoFunction(d.docGetElementById)
	vm.SetField(-2, "getElementById")
	vm.PushGoFunction(d.docGetElementsByClassName)
	vm.SetField(-2, "getElementsByClassName")
	vm.PushGoFunction(d.docGetElementsByTagName)
	vm.SetField(-2, "getElementsByTagName")
	d.bindLuaListeners(true)
	vm.SetGlobal("document")

	// Element type table. The type table itself is just a method holder; each
	// element instance is a table that carries its pinned *Element in _goPtr.
	vm.NewTable()
	vm.PushGoFunction(func(L *lua.State) int {
		a, ok := d.elementAt(L, 1)
		b, other := d.elementAt(L, 2)
		vm.PushBoolean(ok && other && a == b)
		return 1
	})
	vm.SetField(-2, "__eq")
	vm.PushGoFunction(d.elmGetElementById)
	vm.SetField(-2, "getElementById")
	vm.PushGoFunction(d.elmGetElementsByClassName)
	vm.SetField(-2, "getElementsByClassName")
	vm.PushGoFunction(d.elmGetElementsByTagName)
	vm.SetField(-2, "getElementsByTagName")
	vm.PushGoFunction(d.elmGetParent)
	vm.SetField(-2, "getParent")
	vm.PushGoFunction(d.elmGetChildren)
	vm.SetField(-2, "getChildren")
	vm.PushGoFunction(d.elmGetFirstChild)
	vm.SetField(-2, "getFirstChild")
	vm.PushGoFunction(d.elmGetLastChild)
	vm.SetField(-2, "getLastChild")
	vm.PushGoFunction(d.elmGetNextSibling)
	vm.SetField(-2, "getNextSibling")
	vm.PushGoFunction(d.elmGetPreviousSibling)
	vm.SetField(-2, "getPreviousSibling")
	vm.PushGoFunction(d.elmGetAttribute)
	vm.SetField(-2, "getAttribute")
	vm.PushGoFunction(d.elmHasAttribute)
	vm.SetField(-2, "hasAttribute")
	vm.PushGoFunction(d.elmHasClass)
	vm.SetField(-2, "hasClass")
	vm.PushGoFunction(d.elmGetText)
	vm.SetField(-2, "getText")
	vm.PushGoFunction(d.elmGetTextContent)
	vm.SetField(-2, "getTextContent")
	vm.PushGoFunction(d.elmGetTagName)
	vm.SetField(-2, "getTagName")
	vm.PushGoFunction(d.elmSetAttribute)
	vm.SetField(-2, "setAttribute")
	vm.PushGoFunction(d.elmRemoveAttribute)
	vm.SetField(-2, "removeAttribute")
	vm.PushGoFunction(d.elmSetText)
	vm.SetField(-2, "setText")
	vm.PushGoFunction(d.elmAppendChild)
	vm.SetField(-2, "appendChild")
	vm.PushGoFunction(d.elmRemoveChild)
	vm.SetField(-2, "removeChild")
	d.bindLuaListeners(false)
	vm.PushValue(-1)
	vm.SetField(-2, "__index")
	vm.SetGlobal("Element")
}

// pushElementObject wraps a *Element into a Lua object that carries its VM-local
// handle in the luaGoPtrField. It mirrors the reflection bridge object
// model: the Element metatable supplies methods, and the
// element's pointer is stored on it as _goPtr. A nil element pushes nil.
func (d *Document) pushElementObject(elm *Element) {
	vm := d.scriptVM
	if elm == nil {
		vm.PushNil()
		return
	}
	vm.NewTable()
	vm.Global("Element")
	vm.SetMetatable(-2)
	vm.PushUserData(reflect.ValueOf(elm))
	vm.SetField(-2, luaGoPtrField)
}

// pushElementArray pushes a Lua array (1-indexed) of wrapped elements.
func (d *Document) pushElementArray(elms []*Element) {
	vm := d.scriptVM
	vm.CreateTable(len(elms), 0)
	for i, e := range elms {
		d.pushElementObject(e)
		vm.RawSetI(-2, i+1)
	}
}

// receiverElement extracts the wrapped *Element from the method receiver at
// stack index 1 (the self argument). It returns the element, the argument index
// to report on failure, and whether extraction succeeded.
func (d *Document) receiverElement(L *lua.State) (*Element, int, bool) {
	state := d.scriptVM
	if !state.IsTable(1) {
		return nil, 1, false
	}
	state.Field(1, luaGoPtrField)
	defer state.Pop(1)
	if !state.IsUserData(-1) {
		return nil, 1, false
	}
	ptr := state.ToUserData(-1)
	elm, ok := ptr.(*Element)
	if !ok || elm == nil {
		return nil, 1, false
	}
	return elm, 1, true
}

// elementAt extracts the wrapped *Element from a Lua table at the given
// (absolute) stack index. Used to resolve a child argument to append/remove.
func (d *Document) elementAt(L *lua.State, idx int) (*Element, bool) {
	state := d.scriptVM
	if !state.IsTable(idx) {
		return nil, false
	}
	state.Field(idx, luaGoPtrField)
	defer state.Pop(1)
	if !state.IsUserData(-1) {
		return nil, false
	}
	ptr := state.ToUserData(-1)
	elm, ok := ptr.(*Element)
	if !ok || elm == nil {
		return nil, false
	}
	return elm, true
}

// ---- document query methods -------------------------------------------

func (d *Document) docGetElementById(L *lua.State) int {
	state := d.scriptVM
	if state.Top() < 2 || !state.IsString(2) {
		return state.ArgError(2, "getElementById expects an id string")
	}
	if elm, ok := d.GetElementById(state.ToString(2)); ok {
		d.pushElementObject(elm)
	} else {
		d.scriptVM.PushNil()
	}
	return 1
}

func (d *Document) docGetElementsByClassName(L *lua.State) int {
	state := d.scriptVM
	if state.Top() < 2 || !state.IsString(2) {
		return state.ArgError(2, "getElementsByClassName expects a class string")
	}
	d.pushElementArray(d.GetElementsByClass(state.ToString(2)))
	return 1
}

func (d *Document) docGetElementsByTagName(L *lua.State) int {
	state := d.scriptVM
	if state.Top() < 2 || !state.IsString(2) {
		return state.ArgError(2, "getElementsByTagName expects a tag string")
	}
	d.pushElementArray(d.GetElementsByTagName(state.ToString(2)))
	return 1
}

// ---- Element traversal / read methods ----------------------------------

func (d *Document) elmGetElementById(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	if state.Top() < 2 || !state.IsString(2) {
		return state.ArgError(2, "getElementById expects an id string")
	}
	if result := elm.FindElementById(state.ToString(2)); result != nil {
		d.pushElementObject(result)
	} else {
		d.scriptVM.PushNil()
	}
	return 1
}

func (d *Document) elmGetElementsByClassName(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	if state.Top() < 2 || !state.IsString(2) {
		return state.ArgError(2, "getElementsByClassName expects a class string")
	}
	d.pushElementArray(d.collectElementsByClass(elm, state.ToString(2)))
	return 1
}

func (d *Document) elmGetElementsByTagName(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	if state.Top() < 2 || !state.IsString(2) {
		return state.ArgError(2, "getElementsByTagName expects a tag string")
	}
	d.pushElementArray(d.collectElementsByTag(elm, state.ToString(2)))
	return 1
}

func (d *Document) elmGetParent(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	d.pushElementObject(elm.Parent.Value())
	return 1
}

func (d *Document) elmGetChildren(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	d.pushElementArray(elm.Children)
	return 1
}

func (d *Document) elmGetFirstChild(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	var child *Element
	if len(elm.Children) > 0 {
		child = elm.Children[0]
	}
	d.pushElementObject(child)
	return 1
}

func (d *Document) elmGetLastChild(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	var child *Element
	if n := len(elm.Children); n > 0 {
		child = elm.Children[n-1]
	}
	d.pushElementObject(child)
	return 1
}

func (d *Document) elmGetNextSibling(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	d.pushElementObject(d.siblingOf(elm, 1))
	return 1
}

func (d *Document) elmGetPreviousSibling(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	d.pushElementObject(d.siblingOf(elm, -1))
	return 1
}

func (d *Document) elmGetAttribute(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	if state.Top() < 2 || !state.IsString(2) {
		return state.ArgError(2, "getAttribute expects an attribute name string")
	}
	state.PushString(elm.Attribute(state.ToString(2)))
	return 1
}

func (d *Document) elmHasAttribute(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	if state.Top() < 2 || !state.IsString(2) {
		return state.ArgError(2, "hasAttribute expects an attribute name string")
	}
	state.PushBoolean(elm.HasAttribute(state.ToString(2)))
	return 1
}

func (d *Document) elmHasClass(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	if state.Top() < 2 || !state.IsString(2) {
		return state.ArgError(2, "hasClass expects a class string")
	}
	state.PushBoolean(elm.HasClass(state.ToString(2)))
	return 1
}

func (d *Document) elmGetText(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	state.PushString(elm.textContent())
	return 1
}

func (d *Document) elmGetTextContent(L *lua.State) int {
	return d.elmGetText(L)
}

func (d *Document) elmGetTagName(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	state.PushString(elm.Data)
	return 1
}

// ---- Element mutation methods ------------------------------------------

func (d *Document) elmSetAttribute(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	if state.Top() < 3 || !state.IsString(2) || !state.IsString(3) {
		return state.ArgError(2, "setAttribute expects name and value strings")
	}
	name := state.ToString(2)
	elm.SetAttribute(name, state.ToString(3))
	if name == "class" || name == "id" {
		d.reloadElementCaches()
	}
	if d.stylizer != nil {
		d.ApplyStyles()
	}
	return 0
}

func (d *Document) elmRemoveAttribute(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	if state.Top() < 2 || !state.IsString(2) {
		return state.ArgError(2, "removeAttribute expects an attribute name string")
	}
	name := state.ToString(2)
	elm.RemoveAttribute(name)
	if name == "class" || name == "id" {
		d.reloadElementCaches()
	}
	if d.stylizer != nil {
		d.ApplyStyles()
	}
	return 0
}

func (d *Document) elmSetText(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	if state.Top() < 2 || !state.IsString(2) {
		return state.ArgError(2, "setText expects a text string")
	}
	d.setElementText(elm, state.ToString(2))
	return 0
}

func (d *Document) elmAppendChild(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	child, ok := d.elementAt(L, 2)
	if !ok {
		return state.ArgError(2, "appendChild expects an Element child")
	}
	d.appendElementChild(elm, child)
	return 0
}

func (d *Document) elmRemoveChild(L *lua.State) int {
	state := d.scriptVM
	elm, _, ok := d.receiverElement(L)
	if !ok {
		return state.ArgError(1, "expected Element receiver")
	}
	child, ok := d.elementAt(L, 2)
	if !ok {
		return state.ArgError(2, "removeChild expects an Element child")
	}
	d.removeElementChild(elm, child)
	return 0
}

// ---- helpers used by the mutators --------------------------------------

// setElementText updates the rendered text of an element. It targets the
// element's own label (when the element is a text node), its first child label,
// or the first descendant label. The document UI is dirtied so it re-renders.
// When no label exists (headless document) it is a no-op.
func (d *Document) setElementText(elm *Element, text string) {
	var label *ui.Label
	if elm.UI != nil && elm.UI.IsType(ui.ElementTypeLabel) {
		label = elm.UI.ToLabel()
	} else {
		label = d.findDescendantLabel(elm)
	}
	if label == nil {
		return
	}
	label.SetText(text)
}

func (d *Document) findDescendantLabel(elm *Element) *ui.Label {
	var found *ui.Label
	var search func(*Element)
	search = func(e *Element) {
		if found != nil {
			return
		}
		if e.UI != nil && e.UI.IsType(ui.ElementTypeLabel) {
			found = e.UI.ToLabel()
			return
		}
		for _, c := range e.Children {
			search(c)
		}
	}
	search(elm)
	return found
}

// appendElementChild reparents child under parent, detaching it from its
// previous parent first. It is a UI-safe version of ChangeElementParent: the
// panel wiring is applied only when both elements have live UI, so headless
// documents can still rearrange the Element tree.
func (d *Document) appendElementChild(parent, child *Element) {
	if parent == nil || child == nil {
		return
	}
	if d.isElementAncestor(child, parent) {
		return
	}
	if previous := child.Parent.Value(); previous != nil {
		if idx := previous.IndexOfChild(child); idx >= 0 {
			previous.Children = slices.Delete(previous.Children, idx, idx+1)
		}
		child.Parent = weak.Make[Element](nil)
		if previous.UI != nil && child.UI != nil {
			previous.UI.ToPanel().RemoveChild(child.UI)
		}
	}
	parent.Children = append(parent.Children, child)
	child.Parent = weak.Make(parent)
	if parent.UI != nil && child.UI != nil {
		parent.UIPanel.AddChild(child.UI)
	}
	d.reloadElementCaches()
	if d.stylizer != nil {
		d.ApplyStyles()
	}
}

// removeElementChild detaches child from parent, leaving the element object
// and its subtree intact so it can be re-appended. The parent loses the child
// in both the Element tree and (when live) the panel tree.
func (d *Document) removeElementChild(parent, child *Element) {
	if parent == nil || child == nil {
		return
	}
	if idx := parent.IndexOfChild(child); idx >= 0 {
		parent.Children = slices.Delete(parent.Children, idx, idx+1)
		if parent.UI != nil && child.UI != nil {
			parent.UI.ToPanel().RemoveChild(child.UI)
		}
		child.Parent = weak.Make[Element](nil)
	}
	d.reloadElementCaches()
	if d.stylizer != nil {
		d.ApplyStyles()
	}
}

// isElementAncestor reports whether ancestor is an ancestor of (or equal to)
// node. Used to reject cycle-forming appends.
func (d *Document) isElementAncestor(ancestor, node *Element) bool {
	for n := node; n != nil; n = n.Parent.Value() {
		if n == ancestor {
			return true
		}
	}
	return false
}

// siblingOf returns the sibling of elm offset by offset (+1 next, -1 previous)
// or nil when there is no such sibling.
func (d *Document) siblingOf(elm *Element, offset int) *Element {
	parent := elm.Parent.Value()
	if parent == nil {
		return nil
	}
	idx := parent.IndexOfChild(elm)
	next := idx + offset
	if next < 0 || next >= len(parent.Children) {
		return nil
	}
	return parent.Children[next]
}

// collectElementsByClass returns the descendants of elm (not including elm
// itself) whose class list contains class.
func (d *Document) collectElementsByClass(elm *Element, class string) []*Element {
	out := make([]*Element, 0)
	var walk func(*Element)
	walk = func(e *Element) {
		for _, c := range e.Children {
			if c.HasClass(class) {
				out = append(out, c)
			}
			walk(c)
		}
	}
	walk(elm)
	return out
}

// collectElementsByTag returns the descendants of elm (not including elm
// itself) whose tag name equals tag.
func (d *Document) collectElementsByTag(elm *Element, tag string) []*Element {
	out := make([]*Element, 0)
	for _, c := range elm.Children {
		out = append(out, c.FindElementsByTag(tag)...)
	}
	return out
}

func newDocumentVM() (*lua.State, error) {
	vm := lua.New()
	if err := vm.OpenLibraries(); err != nil {
		vm.Close()
		return nil, err
	}
	vm.SandboxLibraries()
	return &vm, nil
}
