/******************************************************************************/
/* html_parser_test.go                                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package document

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/windowing"
)

func TestBodyIndexedLikeOtherElements(t *testing.T) {
	host := engine.NewHost("body", nil, assets.NewMockDB(nil))
	host.Window = &windowing.Window{}
	host.UILateUpdater = engine.NewUpdater()
	man := &ui.Manager{Host: host}
	man.Group.Attach(host)
	doc := DocumentFromHTMLString(man, `<body id="menu" class="active" group="chrome"><div></div></body>`, nil, nil)
	body, ok := doc.GetElementById("menu")
	if !ok || body != doc.Elements[0] {
		t.Fatal("missing body ID")
	}
	for _, result := range [][]*Element{doc.GetElementsByTagName("body"), doc.GetElementsByClass("active"), doc.GetElementsByGroup("chrome")} {
		if len(result) != 1 || result[0] != body {
			t.Fatal("expected the body to be indexed exactly once")
		}
	}
}

func TestClassifyHTMLInputType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want htmlInputType
	}{
		{"default empty", "", htmlInputTypeText},
		{"default unknown", "custom-widget", htmlInputTypeText},
		{"trim and case normalize", "  TeXt  ", htmlInputTypeText},
		{"search as text", "search", htmlInputTypeText},
		{"email", "email", htmlInputTypeEmail},
		{"url as text", "url", htmlInputTypeText},
		{"password", "password", htmlInputTypePassword},
		{"checkbox", "checkbox", htmlInputTypeCheckbox},
		{"slider alias", "slider", htmlInputTypeSlider},
		{"range alias", "range", htmlInputTypeSlider},
		{"number", "number", htmlInputTypeNumber},
		{"phone", "tel", htmlInputTypePhone},
		{"datetime", "datetime", htmlInputTypeDatetime},
		{"datetime-local", "datetime-local", htmlInputTypeDatetime},
		{"date", "date", htmlInputTypeDatetime},
		{"time", "time", htmlInputTypeDatetime},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := classifyHTMLInputType(tt.in)
			if got != tt.want {
				t.Fatalf("classifyHTMLInputType(%q) = %v, want %v", tt.in, got, tt.want)
			}
		})
	}
}

func TestParseTextAreaInnerTextInitialValue(t *testing.T) {
	t.Parallel()

	textarea := mustFindTextArea(t, `<textarea>hello</textarea>`)
	if !textarea.IsTextArea() {
		t.Fatal("textarea tag should be identified as a textarea element")
	}
	if got := textarea.textAreaInitialValue(); got != "hello" {
		t.Fatalf("textAreaInitialValue() = %q, want %q", got, "hello")
	}
}

func TestParseTextAreaPlaceholderAndRequired(t *testing.T) {
	t.Parallel()

	textarea := mustFindTextArea(t, `<textarea placeholder="Say something" required></textarea>`)
	if got := textarea.Attribute("placeholder"); got != "Say something" {
		t.Fatalf("placeholder attribute = %q, want %q", got, "Say something")
	}
	if !textarea.HasAttribute("required") {
		t.Fatal("required attribute presence should be detected")
	}
}

func TestParseBooleanDisabledAttribute(t *testing.T) {
	t.Parallel()

	input := validationElementByTag(t, `<input disabled>`, "input")
	if input.Attribute("disabled") != "" {
		t.Fatal("boolean disabled attribute should have an empty value")
	}
	if !input.HasAttribute("disabled") {
		t.Fatal("disabled attribute presence should be detected")
	}
}

func TestSetElementDisabledUpdatesAttribute(t *testing.T) {
	t.Parallel()

	elm := validationElementByTag(t, `<button></button>`, "button")
	doc := Document{}

	doc.SetElementDisabled(elm, true)
	if !elm.HasAttribute("disabled") {
		t.Fatal("SetElementDisabled(true) should add disabled attribute")
	}

	doc.SetElementDisabled(elm, false)
	if elm.HasAttribute("disabled") {
		t.Fatal("SetElementDisabled(false) should remove disabled attribute")
	}
}

func TestParseTextAreaValueOverridesInnerText(t *testing.T) {
	t.Parallel()

	textarea := mustFindTextArea(t, `<textarea value="from value">from body</textarea>`)
	if got := textarea.textAreaInitialValue(); got != "from value" {
		t.Fatalf("textAreaInitialValue() = %q, want %q", got, "from value")
	}
}

func TestParseTextAreaTagLookup(t *testing.T) {
	t.Parallel()

	textarea := mustFindTextArea(t, `<div><textarea id="message" class="field note">hello</textarea></div>`)
	doc := Document{
		Elements:      []*Element{textarea},
		ids:           map[string]*Element{},
		classElements: map[string][]*Element{},
		tagElements:   map[string][]*Element{},
		groups:        map[string][]*Element{},
	}
	doc.reloadElementCaches()

	if got, ok := doc.GetElementById("message"); !ok || got != textarea {
		t.Fatal("textarea should be cached by id")
	}
	if got := doc.GetElementsByClass("field"); len(got) != 1 || got[0] != textarea {
		t.Fatal("textarea should be cached by class")
	}
	if got := doc.GetElementsByTagName("textarea"); len(got) != 1 || got[0] != textarea {
		t.Fatal("textarea should be cached by tag name")
	}
}

func TestSetElementStylePropertyWithoutApplyAddsProperty(t *testing.T) {
	t.Parallel()

	doc := Document{}
	elm := &Element{}

	doc.SetElementStylePropertyWithoutApply(elm, "color", "red")

	if got := elm.Attribute("style"); got != "color: red;" {
		t.Fatalf("style = %q, want %q", got, "color: red;")
	}
}

func TestSetElementStylePropertyWithoutApplyOverwritesProperty(t *testing.T) {
	t.Parallel()

	doc := Document{}
	elm := &Element{}
	elm.SetAttribute("style", "width: 10px; color: red; color: blue; height: 20px;")

	doc.SetElementStylePropertyWithoutApply(elm, "color", "green")

	want := "width: 10px; color: green; height: 20px;"
	if got := elm.Attribute("style"); got != want {
		t.Fatalf("style = %q, want %q", got, want)
	}
}

func TestSetElementStylePropertyWithoutApplyPreservesComplexValues(t *testing.T) {
	t.Parallel()

	doc := Document{}
	elm := &Element{}
	elm.SetAttribute("style", `background-image: url("data:image/svg+xml;utf8,<svg></svg>"); transform: translate(calc(100% - 4px), 0);`)

	doc.SetElementStylePropertyWithoutApply(elm, "opacity", "0.5;")

	want := `background-image: url("data:image/svg+xml;utf8,<svg></svg>"); transform: translate(calc(100% - 4px), 0); opacity: 0.5;`
	if got := elm.Attribute("style"); got != want {
		t.Fatalf("style = %q, want %q", got, want)
	}
}

func mustFindTextArea(t *testing.T, html string) *Element {
	t.Helper()
	return validationElementByTag(t, html, "textarea")
}

func validationElementByTag(t *testing.T, html string, tag string) *Element {
	t.Helper()
	root := NewHTML(html)
	elm := root.FindElementByTag(tag)
	if elm == nil {
		t.Fatalf("failed to parse %s element", tag)
	}
	return elm
}

func TestParseScriptElement(t *testing.T) {
	t.Parallel()

	root := NewHTML(`<html><head><script>local x = 1</script></head><body><script src="foo.lua"></script><script>print("hi")</script></body></html>`)
	scripts := root.FindElementsByTag("script")
	if len(scripts) != 3 {
		t.Fatalf("expected 3 script elements, got %d", len(scripts))
	}
	for _, s := range scripts {
		if !s.IsScript() {
			t.Fatalf("element %q should be identified as a script element", s.Data)
		}
	}
	if got := scripts[0].textContent(); got != "local x = 1" {
		t.Fatalf("inline head script textContent() = %q, want %q", got, "local x = 1")
	}
	if got := scripts[1].Attribute("src"); got != "foo.lua" {
		t.Fatalf("src attribute = %q, want %q", got, "foo.lua")
	}
	if got := scripts[2].textContent(); got != `print("hi")` {
		t.Fatalf("inline body script textContent() = %q, want %q", got, `print("hi")`)
	}
}

func TestResolveScriptSrc(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		basePath string
		src      string
		want     string
	}{
		{"absolute rooted", "editor/ui/workspace/page.go.html", "/scripts/foo.lua", "scripts/foo.lua"},
		{"editor prefix", "editor/ui/workspace/page.go.html", "editor/scripts/foo.lua", "editor/scripts/foo.lua"},
		{"url stays url", "editor/ui/workspace/page.go.html", "https://example.com/a.lua", "https://example.com/a.lua"},
		{"relative joins base dir", "editor/ui/workspace/page.go.html", "scripts/foo.lua", "editor/ui/workspace/scripts/foo.lua"},
		{"relative empty base", "", "scripts/foo.lua", ""},
		{"dot slash normalized", "editor/ui/workspace/page.go.html", "./scripts/foo.lua", "editor/ui/workspace/scripts/foo.lua"},
	}
	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := resolveScriptSrc(tt.basePath, tt.src)
			if got != tt.want {
				t.Fatalf("resolveScriptSrc(%q, %q) = %q, want %q", tt.basePath, tt.src, got, tt.want)
			}
		})
	}
}
