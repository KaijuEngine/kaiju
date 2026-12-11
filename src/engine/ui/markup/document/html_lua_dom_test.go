/******************************************************************************/
/* html_lua_dom_test.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"kaijuengine.com/lua"
	"testing"
)

// newLuaDOMDocument builds a Document whose caches are populated from a parsed
// HTML tree and whose scriptVM is a real, fresh Lua VM with DOM bindings
// installed. It intentionally skips the full DocumentFromHTMLString builder
// (which needs a UI host) so the DOM bridge is testable headlessly. The VM is
// closed via t.Cleanup.
func newLuaDOMDocument(t *testing.T, htmlStr string) *Document {
	t.Helper()
	root := NewHTML(htmlStr)
	doc := &Document{
		Elements:      make([]*Element, 0),
		groups:        map[string][]*Element{},
		ids:           map[string]*Element{},
		classElements: map[string][]*Element{},
		tagElements:   map[string][]*Element{},
		HeadElements:  make([]*Element, 0),
	}
	doc.indexElementTree(root)
	doc.reloadElementCaches()

	vm, err := newDocumentVM()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(vm.Close)
	doc.scriptVM = vm
	doc.registerDOMBindings()
	return doc
}

// indexElementTree walks the parsed root and indexes every element (id/class/
// tag) so document queries are populated. The real builder indexes via
// createUIElement; here we index the raw Element tree.
func (d *Document) indexElementTree(root *Element) {
	var walk func(*Element)
	walk = func(e *Element) {
		if !e.IsText() && e.Data != "" {
			d.indexElement(e)
		}
		for _, c := range e.Children {
			walk(c)
		}
	}
	walk(root)
}

// runLuaScript runs a Lua chunk against the document VM and returns the boolean
// global `result`.
func runLuaScript(t *testing.T, doc *Document, script string) bool {
	t.Helper()
	if err := lua.DoStringNamed(doc.scriptVM, script, "@test"); err != nil {
		t.Fatalf("lua script failed to run: %v", err)
	}
	lua.GetGlobal(doc.scriptVM, lua.StringToBytes("result"))
	defer lua.Pop(doc.scriptVM, 1)
	if !lua.IsBoolean(doc.scriptVM, -1) {
		t.Fatalf("expected boolean result, got %q", lua.ToGoString(doc.scriptVM, -1))
	}
	return lua.ToBoolean(doc.scriptVM, -1) != 0
}

func TestLuaDOMGetElementById(t *testing.T) {
	doc := newLuaDOMDocument(t, `<div id="app"><span id="title">Hello</span></div>`)

	if ok := runLuaScript(t, doc, `
local elm = document:getElementById("title")
result = elm ~= nil and elm:getTagName() == "span"
	`); !ok {
		t.Fatal("document:getElementById should return the span element")
	}
}

func TestLuaDOMGetElementByIdMissing(t *testing.T) {
	doc := newLuaDOMDocument(t, `<div id="app"><span id="title">Hello</span></div>`)

	if ok := runLuaScript(t, doc, `
local elm = document:getElementById("nope")
result = elm == nil
	`); !ok {
		t.Fatal("document:getElementById for a missing id should return nil")
	}
}

func TestLuaDOMCoroutineUsesCallingStack(t *testing.T) {
	doc := newLuaDOMDocument(t, `<div id="app"></div>`)
	if !runLuaScript(t, doc, `
local app = document:getElementById("app")
local thread = coroutine.create(function()
    local target = document:getElementById("app")
    target:setAttribute("data-thread", "ready")
    coroutine.yield(target)
    return target:getAttribute("data-thread")
end)
local started, target = coroutine.resume(thread)
collectgarbage()
local finished, value = coroutine.resume(thread)
result = started and target == app and finished and value == "ready"
`) {
		t.Fatal("expected a document element to retain its identity across coroutine calls")
	}
}

func TestLuaDOMGetElementsByClassName(t *testing.T) {
	doc := newLuaDOMDocument(t, `<div><p class="note">a</p><p class="note">b</p><span class="other">c</span></div>`)

	if ok := runLuaScript(t, doc, `
local elms = document:getElementsByClassName("note")
result = #elms == 2 and elms[1]:getText() == "a" and elms[2]:getText() == "b"
	`); !ok {
		t.Fatal("document:getElementsByClassName should return both note elements")
	}
}

func TestLuaDOMGetElementsByTagName(t *testing.T) {
	doc := newLuaDOMDocument(t, `<ul><li>x</li><li>y</li><li>z</li></ul>`)

	if ok := runLuaScript(t, doc, `
local elms = document:getElementsByTagName("li")
result = #elms == 3 and elms[1]:getText() == "x" and elms[3]:getText() == "z"
	`); !ok {
		t.Fatal("document:getElementsByTagName should return all li elements")
	}
}

func TestLuaDOMElementTraversal(t *testing.T) {
	doc := newLuaDOMDocument(t, `<div id="parent"><span id="a">A</span><span id="b">B</span><span id="c">C</span></div>`)

	if ok := runLuaScript(t, doc, `
local a = document:getElementById("a")
local parent = a:getParent()
local children = parent:getChildren()
local first = parent:getFirstChild()
local last = parent:getLastChild()
local next = a:getNextSibling()
local prev = a:getPreviousSibling()
result = parent ~= nil
	and parent:getTagName() == "div"
	and #children == 3
	and first:getTagName() == "span"
	and first:getAttribute("id") == "a"
	and last:getAttribute("id") == "c"
	and next:getAttribute("id") == "b"
	and prev == nil
	and a:getPreviousSibling() == nil
	and last:getNextSibling() == nil
	`); !ok {
		t.Fatal("Element traversal (parent/children/siblings) failed")
	}
}

func TestLuaDOMElementScopedQueries(t *testing.T) {
	doc := newLuaDOMDocument(t, `<div id="outer"><div class="box"><span class="dot">x</span></div><div class="box"></div></div>`)

	if ok := runLuaScript(t, doc, `
local outer = document:getElementById("outer")
local boxes = outer:getElementsByClassName("box")
local spans = outer:getElementsByTagName("span")
local dot = boxes[1]:getElementById("missing")
result = #boxes == 2 and #spans == 1 and spans[1]:getTagName() == "span" and dot == nil
	`); !ok {
		t.Fatal("Element-scoped getElementsByClassName/getElementsByTagName failed")
	}
}

func TestLuaDOMReadAttributesAndText(t *testing.T) {
	doc := newLuaDOMDocument(t, `<button id="btn" disabled class="primary big">Click me</button>`)

	if ok := runLuaScript(t, doc, `
local btn = document:getElementById("btn")
result = btn:getAttribute("class") == "primary big"
	and btn:hasAttribute("disabled")
	and btn:hasClass("primary")
	and btn:hasClass("big")
	and not btn:hasClass("missing")
	and btn:getText() == "Click me"
	and btn:getTextContent() == "Click me"
	`); !ok {
		t.Fatal("Element attribute/text reads failed")
	}
}

func TestLuaDOMSetAttributeRefreshesCache(t *testing.T) {
	doc := newLuaDOMDocument(t, `<div id="target" class="old"></div>`)

	if ok := runLuaScript(t, doc, `
local elm = document:getElementById("target")
elm:setAttribute("id", "renamed")
elm:setAttribute("class", "new")
local byNewId = document:getElementById("renamed")
local byOldId = document:getElementById("target")
local byClass = document:getElementsByClassName("new")
result = elm:getAttribute("id") == "renamed"
	and elm:getAttribute("class") == "new"
	and byNewId ~= nil
	and byOldId == nil
	and #byClass == 1
	`); !ok {
		t.Fatal("setAttribute should update live caches (id/class)")
	}
}

func TestLuaDOMRemoveAttribute(t *testing.T) {
	doc := newLuaDOMDocument(t, `<div id="target" data-x="1"></div>`)

	if ok := runLuaScript(t, doc, `
local elm = document:getElementById("target")
elm:removeAttribute("data-x")
result = not elm:hasAttribute("data-x") and elm:getAttribute("data-x") == ""
	`); !ok {
		t.Fatal("removeAttribute should clear the attribute")
	}
}

func TestLuaDOMAppendRemoveChildRearrangesTree(t *testing.T) {
	doc := newLuaDOMDocument(t, `<div id="a"><span id="one">1</span></div><div id="b"><span id="two">2</span></div>`)

	if ok := runLuaScript(t, doc, `
local a = document:getElementById("a")
local b = document:getElementById("b")
local two = document:getElementById("two")
b:removeChild(two)
a:appendChild(two)
local moved = a:getElementById("two")
result = #a:getChildren() == 2 and #b:getChildren() == 0
	and moved ~= nil
	and moved:getAttribute("id") == "two"
	and moved:getParent():getAttribute("id") == "a"
	`); !ok {
		t.Fatal("appendChild/removeChild should reparent elements")
	}
}

func TestLuaDOMBadArgumentsRaiseError(t *testing.T) {
	doc := newLuaDOMDocument(t, `<div id="app"></div>`)

	if err := lua.DoStringNamed(doc.scriptVM, `
local elm = document:getElementById("app")
local ok, err = pcall(function() elm:getAttribute() end)
result = not ok and string.find(tostring(err), "getAttribute", 1, true) ~= nil
	`, "@test"); err != nil {
		t.Fatalf("lua pcall should have caught the error, got %v", err)
	}
	lua.GetGlobal(doc.scriptVM, lua.StringToBytes("result"))
	defer lua.Pop(doc.scriptVM, 1)
	if !lua.IsBoolean(doc.scriptVM, -1) || lua.ToBoolean(doc.scriptVM, -1) == 0 {
		t.Fatal("expected an error when calling getAttribute with no arguments")
	}
}

// TestLuaDOMRunScriptsInline verifies the <script> execution path wires up the
// document global automatically: runScripts creates the VM (if needed), calls
// registerDOMBindings, then runs inline script that queries the DOM.
func TestLuaDOMRunScriptsInline(t *testing.T) {
	root := NewHTML(`<div id="app"><span id="title">Hello</span></div>`)
	doc := &Document{
		Elements:      make([]*Element, 0),
		groups:        map[string][]*Element{},
		ids:           map[string]*Element{},
		classElements: map[string][]*Element{},
		tagElements:   map[string][]*Element{},
		HeadElements:  make([]*Element, 0),
	}
	doc.indexElementTree(root)
	doc.reloadElementCaches()

	scriptElm := NewHTML(`<script>result = document:getElementById("title") ~= nil</script>`).FindElementByTag("script")
	doc.runScripts([]*Element{scriptElm})

	lua.GetGlobal(doc.scriptVM, lua.StringToBytes("result"))
	defer lua.Pop(doc.scriptVM, 1)
	if !lua.IsBoolean(doc.scriptVM, -1) || lua.ToBoolean(doc.scriptVM, -1) == 0 {
		t.Fatal("inline <script> should have the document global available")
	}
}

// TestLuaDOMDocumentGlobalIsTable verifies the document global is a table and
// that re-registering bindings is harmless.
func TestLuaDOMDocumentGlobalIsTable(t *testing.T) {
	doc := newLuaDOMDocument(t, `<div id="app"></div>`)
	doc.registerDOMBindings()
	lua.GetGlobal(doc.scriptVM, lua.StringToBytes("document"))
	defer lua.Pop(doc.scriptVM, 1)
	if lua.Type(doc.scriptVM, -1) != lua.LUA_TTABLE {
		t.Fatal("the document global should be a table")
	}
}
