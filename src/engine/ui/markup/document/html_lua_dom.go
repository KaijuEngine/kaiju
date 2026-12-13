/******************************************************************************/
/* html_lua_dom.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"errors"
	"slices"
	"strings"
	"weak"

	"kaijuengine.com/engine/ui"
	"kaijuengine.com/lua"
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
	lua.NewTable(vm, 0, 0)
	lua.PushGoFunction(vm, d.docGetElementById)
	lua.SetField(vm, -2, lua.StringToBytes("getElementById"))
	lua.PushGoFunction(vm, d.docGetElementsByClassName)
	lua.SetField(vm, -2, lua.StringToBytes("getElementsByClassName"))
	lua.PushGoFunction(vm, d.docGetElementsByTagName)
	lua.SetField(vm, -2, lua.StringToBytes("getElementsByTagName"))
	d.bindLuaListeners(true)
	lua.SetGlobal(vm, lua.StringToBytes("document"))

	// Element type table. The type table itself is just a method holder; each
	// element instance carries a document-local userdata token in _goPtr.
	lua.NewTable(vm, 0, 0)
	lua.PushGoFunction(vm, func(L *lua.State) int {
		a, ok := d.elementAt(L, 1)
		b, other := d.elementAt(L, 2)
		lua.PushGoBoolean(L, ok && other && a == b)
		return 1
	})
	lua.SetField(vm, -2, lua.StringToBytes("__eq"))
	lua.PushGoFunction(vm, d.elmGetElementById)
	lua.SetField(vm, -2, lua.StringToBytes("getElementById"))
	lua.PushGoFunction(vm, d.elmGetElementsByClassName)
	lua.SetField(vm, -2, lua.StringToBytes("getElementsByClassName"))
	lua.PushGoFunction(vm, d.elmGetElementsByTagName)
	lua.SetField(vm, -2, lua.StringToBytes("getElementsByTagName"))
	lua.PushGoFunction(vm, d.elmGetParent)
	lua.SetField(vm, -2, lua.StringToBytes("getParent"))
	lua.PushGoFunction(vm, d.elmGetChildren)
	lua.SetField(vm, -2, lua.StringToBytes("getChildren"))
	lua.PushGoFunction(vm, d.elmGetFirstChild)
	lua.SetField(vm, -2, lua.StringToBytes("getFirstChild"))
	lua.PushGoFunction(vm, d.elmGetLastChild)
	lua.SetField(vm, -2, lua.StringToBytes("getLastChild"))
	lua.PushGoFunction(vm, d.elmGetNextSibling)
	lua.SetField(vm, -2, lua.StringToBytes("getNextSibling"))
	lua.PushGoFunction(vm, d.elmGetPreviousSibling)
	lua.SetField(vm, -2, lua.StringToBytes("getPreviousSibling"))
	lua.PushGoFunction(vm, d.elmGetAttribute)
	lua.SetField(vm, -2, lua.StringToBytes("getAttribute"))
	lua.PushGoFunction(vm, d.elmHasAttribute)
	lua.SetField(vm, -2, lua.StringToBytes("hasAttribute"))
	lua.PushGoFunction(vm, d.elmHasClass)
	lua.SetField(vm, -2, lua.StringToBytes("hasClass"))
	lua.PushGoFunction(vm, d.elmGetText)
	lua.SetField(vm, -2, lua.StringToBytes("getText"))
	lua.PushGoFunction(vm, d.elmGetTextContent)
	lua.SetField(vm, -2, lua.StringToBytes("getTextContent"))
	lua.PushGoFunction(vm, d.elmGetTagName)
	lua.SetField(vm, -2, lua.StringToBytes("getTagName"))
	lua.PushGoFunction(vm, d.elmSetAttribute)
	lua.SetField(vm, -2, lua.StringToBytes("setAttribute"))
	lua.PushGoFunction(vm, d.elmRemoveAttribute)
	lua.SetField(vm, -2, lua.StringToBytes("removeAttribute"))
	lua.PushGoFunction(vm, d.elmSetText)
	lua.SetField(vm, -2, lua.StringToBytes("setText"))
	lua.PushGoFunction(vm, d.elmAppendChild)
	lua.SetField(vm, -2, lua.StringToBytes("appendChild"))
	lua.PushGoFunction(vm, d.elmRemoveChild)
	lua.SetField(vm, -2, lua.StringToBytes("removeChild"))
	d.bindLuaListeners(false)
	lua.PushValue(vm, -1)
	lua.SetField(vm, -2, lua.StringToBytes("__index"))
	lua.SetGlobal(vm, lua.StringToBytes("Element"))
}

// Go retains the element and Lua retains its opaque token in the registry.
func (d *Document) pushElementObject(L *lua.State, elm *Element) {
	if elm == nil {
		lua.PushNil(L)
		return
	}
	lua.NewTable(L, 0, 1)
	lua.GetGlobal(L, lua.StringToBytes("Element"))
	lua.SetMetatable(L, -2)
	ref, ok := d.scriptElementRefs[elm]
	if !ok {
		if d.scriptElementRefs == nil {
			d.scriptElementRefs = make(map[*Element]int)
		}
		d.scriptElements = append(d.scriptElements, elm)
		lua.NewUserdataUV(L, 0, 1)
		lua.PushInteger(L, int64(len(d.scriptElements)))
		lua.SetIUserValue(L, -2, 1)
		lua.PushValue(L, -1)
		d.scriptElementRefs[elm] = lua.LuaL_Ref(L, lua.LUA_REGISTRYINDEX)
	} else {
		lua.RawGetI(L, lua.LUA_REGISTRYINDEX, int64(ref))
	}
	lua.SetField(L, -2, lua.StringToBytes(luaGoPtrField))
}

func (d *Document) pushElementArray(L *lua.State, elms []*Element) {
	lua.NewTable(L, len(elms), 0)
	for i, e := range elms {
		d.pushElementObject(L, e)
		lua.RawSetI(L, -2, int64(i+1))
	}
}

func (d *Document) elementAt(L *lua.State, idx int) (*Element, bool) {
	if lua.Type(L, idx) != lua.LUA_TTABLE {
		return nil, false
	}
	lua.GetField(L, idx, lua.StringToBytes(luaGoPtrField))
	defer lua.Pop(L, 1)
	if lua.Type(L, -1) != lua.LUA_TUSERDATA {
		return nil, false
	}
	lua.GetIUserValue(L, -1, 1)
	defer lua.Pop(L, 1)
	id := lua.ToIntegerX(L, -1, nil)
	if id < 1 || id > int64(len(d.scriptElements)) {
		return nil, false
	}
	return d.scriptElements[id-1], true
}

// ---- document query methods -------------------------------------------

func (d *Document) docGetElementById(L *lua.State) int {
	if lua.GetTop(L) < 2 || lua.IsString(L, 2) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("getElementById expects an id string"))
	}
	if elm, ok := d.GetElementById(lua.ToGoString(L, 2)); ok {
		d.pushElementObject(L, elm)
	} else {
		lua.PushNil(L)
	}
	return 1
}

func (d *Document) docGetElementsByClassName(L *lua.State) int {
	if lua.GetTop(L) < 2 || lua.IsString(L, 2) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("getElementsByClassName expects a class string"))
	}
	d.pushElementArray(L, d.GetElementsByClass(lua.ToGoString(L, 2)))
	return 1
}

func (d *Document) docGetElementsByTagName(L *lua.State) int {
	if lua.GetTop(L) < 2 || lua.IsString(L, 2) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("getElementsByTagName expects a tag string"))
	}
	d.pushElementArray(L, d.GetElementsByTagName(lua.ToGoString(L, 2)))
	return 1
}

// ---- Element traversal / read methods ----------------------------------

func (d *Document) elmGetElementById(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	if lua.GetTop(L) < 2 || lua.IsString(L, 2) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("getElementById expects an id string"))
	}
	if result := elm.FindElementById(lua.ToGoString(L, 2)); result != nil {
		d.pushElementObject(L, result)
	} else {
		lua.PushNil(L)
	}
	return 1
}

func (d *Document) elmGetElementsByClassName(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	if lua.GetTop(L) < 2 || lua.IsString(L, 2) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("getElementsByClassName expects a class string"))
	}
	d.pushElementArray(L, d.collectElementsByClass(elm, lua.ToGoString(L, 2)))
	return 1
}

func (d *Document) elmGetElementsByTagName(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	if lua.GetTop(L) < 2 || lua.IsString(L, 2) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("getElementsByTagName expects a tag string"))
	}
	d.pushElementArray(L, d.collectElementsByTag(elm, lua.ToGoString(L, 2)))
	return 1
}

func (d *Document) elmGetParent(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	d.pushElementObject(L, elm.Parent.Value())
	return 1
}

func (d *Document) elmGetChildren(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	d.pushElementArray(L, elm.Children)
	return 1
}

func (d *Document) elmGetFirstChild(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	var child *Element
	if len(elm.Children) > 0 {
		child = elm.Children[0]
	}
	d.pushElementObject(L, child)
	return 1
}

func (d *Document) elmGetLastChild(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	var child *Element
	if n := len(elm.Children); n > 0 {
		child = elm.Children[n-1]
	}
	d.pushElementObject(L, child)
	return 1
}

func (d *Document) elmGetNextSibling(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	d.pushElementObject(L, d.siblingOf(elm, 1))
	return 1
}

func (d *Document) elmGetPreviousSibling(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	d.pushElementObject(L, d.siblingOf(elm, -1))
	return 1
}

func (d *Document) elmGetAttribute(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	if lua.GetTop(L) < 2 || lua.IsString(L, 2) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("getAttribute expects an attribute name string"))
	}
	lua.PushGoString(L, elm.Attribute(lua.ToGoString(L, 2)))
	return 1
}

func (d *Document) elmHasAttribute(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	if lua.GetTop(L) < 2 || lua.IsString(L, 2) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("hasAttribute expects an attribute name string"))
	}
	lua.PushGoBoolean(L, elm.HasAttribute(lua.ToGoString(L, 2)))
	return 1
}

func (d *Document) elmHasClass(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	if lua.GetTop(L) < 2 || lua.IsString(L, 2) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("hasClass expects a class string"))
	}
	lua.PushGoBoolean(L, elm.HasClass(lua.ToGoString(L, 2)))
	return 1
}

func (d *Document) elmGetText(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	lua.PushGoString(L, elm.textContent())
	return 1
}

func (d *Document) elmGetTextContent(L *lua.State) int {
	return d.elmGetText(L)
}

func (d *Document) elmGetTagName(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	lua.PushGoString(L, elm.Data)
	return 1
}

// ---- Element mutation methods ------------------------------------------

func (d *Document) elmSetAttribute(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	if lua.GetTop(L) < 3 || lua.IsString(L, 2) == 0 || lua.IsString(L, 3) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("setAttribute expects name and value strings"))
	}
	name, value := lua.ToGoString(L, 2), lua.ToGoString(L, 3)
	scope := d.attributeChangeScope(elm, name, value, true)
	if name == "class" {
		elm.setClasses(strings.Split(value, " "))
	} else {
		elm.setAttribute(name, value)
	}
	if name == "class" || name == "id" {
		d.reloadElementCaches()
	}
	if d.stylizer != nil {
		d.restyle(elm, scope)
	}
	return 0
}

func (d *Document) elmRemoveAttribute(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	if lua.GetTop(L) < 2 || lua.IsString(L, 2) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("removeAttribute expects an attribute name string"))
	}
	name := lua.ToGoString(L, 2)
	scope := d.attributeChangeScope(elm, name, "", false)
	elm.removeAttribute(name)
	if name == "class" || name == "id" {
		d.reloadElementCaches()
	}
	if d.stylizer != nil {
		d.restyle(elm, scope)
	}
	return 0
}

func (d *Document) elmSetText(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	if lua.GetTop(L) < 2 || lua.IsString(L, 2) == 0 {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("setText expects a text string"))
	}
	d.setElementText(elm, lua.ToGoString(L, 2))
	return 0
}

func (d *Document) elmAppendChild(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	child, ok := d.elementAt(L, 2)
	if !ok {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("appendChild expects an Element child"))
	}
	d.appendElementChild(elm, child)
	return 0
}

func (d *Document) elmRemoveChild(L *lua.State) int {
	elm, ok := d.elementAt(L, 1)
	if !ok {
		return lua.LuaL_ArgError(L, 1, lua.StringToBytes("expected Element receiver"))
	}
	child, ok := d.elementAt(L, 2)
	if !ok {
		return lua.LuaL_ArgError(L, 2, lua.StringToBytes("removeChild expects an Element child"))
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
	vm := lua.LuaL_NewState()
	if vm == nil {
		return nil, errors.New("failed to create document Lua state")
	}
	const libs = lua.LUA_GLIBK | lua.LUA_COLIBK | lua.LUA_MATHLIBK | lua.LUA_STRLIBK | lua.LUA_TABLIBK | lua.LUA_UTF8LIBK
	lua.OpenSelectedLibs(vm, libs, 0)
	for _, name := range []string{"load", "loadfile", "dofile"} {
		lua.PushNil(vm)
		lua.SetGlobal(vm, lua.StringToBytes(name))
	}
	return vm, nil
}
