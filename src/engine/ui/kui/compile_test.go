package kui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func TestSourceSpans(t *testing.T) {
	const source = `<kui version="1">
    <!-- card: Æ -->
    <style>div { gap: 10px; }</style>
    <body key='root'><div key="group">A<br key="br"></div></body>
</kui>`
	d, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Nodes) != 3 || len(d.Styles) != 1 {
		t.Fatal(d)
	}
	group, br, style := d.Nodes[1], d.Nodes[2], d.Styles[0]
	if source[group.Start:group.Inner] != `<div key="group">` || source[group.Inner:group.Close] != `A<br key="br">` || source[group.Close:group.End] != "</div>" || source[style.Inner:style.Close] != "div { gap: 10px; }" || br.Parent != "group" || group.Parent != "root" || br.End != br.Inner {
		t.Fatal(group, br, style)
	}
}

func TestValidateHiddenComponent(t *testing.T) {
	const screen = `<kui version="1"><prop name="visible" type="bool"/><body key="root">
	<use key="card" src="card.kui" if="visible" title="Pilot"/></body></kui>`
	resolver := func(id, ext string) (string, error) {
		switch id + ext {
		case "card.kui.kui":
			return `<kui version="1"><prop name="title" type="string"/><style src="theme.css"></style><body key="inner">{title}</body></kui>`, nil
		case "theme.css.css":
			return `div{background-image:url(icon.png)}`, nil
		default:
			return "", fmt.Errorf("wrong dependency %q %q", id, ext)
		}
	}
	if err := Validate(screen, resolver); err != nil {
		t.Fatal(err)
	}
	if err := Validate(strings.Replace(screen, `title="Pilot"`, "", 1), resolver); err == nil || !strings.Contains(err.Error(), "title") {
		t.Fatal(err)
	}
}

func TestComponentExpansion(t *testing.T) {
	const source = `<kui version="1">
<prop name="rows" type="list"/>
<prop name="suffix" type="string" default="cr"/>
<style src="theme"></style>
<body key="root">
  <use key="card" src="card" repeat="rows" by="id" if="item.active" title="{item.name}" variant="{item.kind}">
    <span slot="footer" key="cost">{item.price} {suffix}</span>
  </use>
</body></kui>`
	const component = `<kui version="1">
<prop name="title" type="string"/>
<action name="selectCard"/>
<style src="theme"></style>
<style> [data-variant="rare"] .label { color: var(--rare); } </style>
<body key="main">
  <button key="label" class="label" onclick="selectCard">{title}</button>
  <slot key="slot" name="footer">none</slot>
</body></kui>`
	const sheet = `:root { --rare:#ccc } .label { background-image: url("art-1"); }`
	rows := []map[string]any{
		{"id": "a/b", "name": "Cobalt", "price": 5, "active": true, "kind": "rare"},
		{"id": "b", "active": false},
		{"id": int64(9007199254740993), "name": "Iron", "price": 1, "active": true, "kind": "common"},
	}
	var previous []string
	for range 2 {
		reads := 0
		r, err := Compile(source, map[string]any{"rows": rows}, func(id string) (string, error) {
			reads++
			switch id {
			case "card":
				return component, nil
			case "theme":
				return sheet, nil
			}
			return "", fmt.Errorf("unknown asset %q", id)
		})
		if err != nil {
			t.Fatal(err)
		}
		if reads != 2 || strings.Count(r.HTML, sheet) != 1 || strings.Contains(r.HTML, "none") || !slices.Equal(r.Assets, []string{"art-1"}) || !slices.Equal(r.Actions, []string{"selectCard"}) {
			t.Fatal(reads, r)
		}
		for _, fragment := range []string{`data-variant="rare"`, `>Cobalt</button>`, `>5 cr</span>`, `data-kui-path="root/card[a%2Fb]/main/slot/cost"`, `data-kui-path="root/card[9007199254740993]/main/label"`} {
			if !strings.Contains(r.HTML, fragment) {
				t.Fatalf("missing %s in %s", fragment, r.HTML)
			}
		}
		var paths []string
		for _, n := range r.Nodes {
			paths = append(paths, n.Path)
			if n.Key == "label" && n.Source != "card" || n.Key == "cost" && n.Source != "" {
				t.Fatal(n)
			}
		}
		slices.Sort(paths)
		if previous != nil && !slices.Equal(previous, paths) {
			t.Fatal("reordering changed paths", previous, paths)
		}
		previous = paths
		slices.Reverse(rows)
	}
}

func TestEnumOptions(t *testing.T) {
	const source = `<kui version="1">
	<prop name="difficulty" type="enum" values=" Easy,Medium , Hard,  Hell on Earth " default="Hell on Earth"/>
	<body key="root">{difficulty}</body></kui>`
	doc, err := Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.Props[0].Values; !slices.Equal(got, []string{"Easy", "Medium", "Hard", "Hell on Earth"}) {
		t.Fatal(got)
	}
	for _, value := range []string{"Hell on Earth", "Medium"} {
		data := map[string]any{}
		if value == "Medium" {
			data["difficulty"] = value
		}
		result, err := Compile(source, data, nil)
		if err != nil || !strings.Contains(result.HTML, ">"+value+"</body>") {
			t.Fatal(result, err)
		}
	}
	if _, err := Compile(source, map[string]any{"difficulty": "Hell"}, nil); err == nil {
		t.Fatal("accepted part of an enum option")
	}
	if _, err := Parse(strings.Replace(source, `default="Hell on Earth"`, `default="hell on earth"`, 1)); err == nil {
		t.Fatal("accepted an undeclared default")
	}
	for _, raw := range []string{"", "  ", ",Easy", "Easy, ", "Easy, ,Hard", "Easy, Easy ", "Easy Easy"} {
		if _, err := ParseEnumValues(raw); err == nil {
			t.Errorf("accepted invalid options %q", raw)
		}
	}
	for raw, want := range map[string][]string{
		" Easy\tMedium  Hard ": {"Easy", "Medium", "Hard"},
		"Easy, Very  Hard":     {"Easy", "Very  Hard"},
	} {
		if got, err := ParseEnumValues(raw); err != nil || !slices.Equal(got, want) {
			t.Errorf("options %q: got %q, %v", raw, got, err)
		}
	}
}

func TestBindingsEscapingAndValidation(t *testing.T) {
	source := `<kui version="1">
    <prop name="flag" type="bool" default="false"/>
    <prop name="picture" type="texture"/>
    <prop name="text" type="string"/>
    <prop name="size" type="enum" values="large small" default="small"/>
    <prop name="amount" type="integer" default="4"/>
    <body key="root"><img key="icon" src="{picture}">
    <button key="label" disabled="{flag}" title="{text}" variant="{size}">{text} ({amount})</button></body></kui>`
	payload := `"><script>echo()</script>{{count 10}}`
	data := map[string]any{"text": payload, "picture": "image-123"}
	r, err := Compile(source, data, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.HTML, "<script") || strings.Contains(r.HTML, "{{") || strings.Contains(r.HTML, "disabled") || !slices.Equal(r.Assets, []string{"image-123"}) {
		t.Fatal(r.HTML)
	}
	button := document.NewHTML(r.HTML).FindElementByTag("button")
	if button.Attribute("title") != payload || button.Children[0].Data != payload+" (4)" {
		t.Fatal(button)
	}
	for k, v := range map[string]any{"size": "medium", "amount": 1.5, "text": 2, "picture": "../bad", "flag": "true"} {
		bad := map[string]any{"picture": "p", "text": "hello"}
		bad[k] = v
		if _, err := Compile(source, bad, nil); err == nil {
			t.Errorf("accepted %s=%v", k, v)
		}
	}
}

func TestRejectedSources(t *testing.T) {
	for _, s := range []string{
		"", `<kui version="2"><body key="root"></body></kui>`,
		`<kui version="1"><body key="root"></body></kui><`,
		`<kui version="1"><style>@import 'external';</style><body key="root"></body></kui>`,
		`<kui version="1"><style>.foo{color:red</style><body key="root"></body></kui>`,
	} {
		if _, err := Compile(s, nil, nil); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
	for _, s := range []string{
		`<style></style>`, `<script key="s"></script>`, `<div key="root"></div>`, `<div></div>`, `<img key="a" src="../x">`,
		`<use key="x" src="cycle"/>`, `<input key="a" onchange="unbound">`, `<a key="s" href="https://example.com"></a>`,
		`<div key="x" style="background:url(../secret)"></div>`, `<div key="x" style="background:u\72l('path/file')"></div>`,
		`<span key="x">{missing}</span>`, `<span key="x" repeat="items"></span>`, `<input key="x" key="y">`,
	} {
		source := strings.Replace(Blank, "</body>", s+"</body>", 1)
		if _, err := Compile(source, nil, func(string) (string, error) { return source, nil }); err == nil {
			t.Errorf("accepted %s", source)
		}
	}
}

func TestBoundedRepeats(t *testing.T) {
	source := `<kui version="1"><prop name="rows" type="list"/><body key="root"><div key="row" repeat="rows" by="id"></div></body></kui>`
	rows := make([]map[string]int, maxNodes+1)
	for i := range rows {
		rows[i] = map[string]int{"id": i}
	}
	if _, err := Compile(source, map[string]any{"rows": rows}, nil); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Fatal(err)
	}
	rows[1] = rows[0]
	if _, err := Compile(source, map[string]any{"rows": rows[:2]}, nil); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatal(err)
	}
}

func TestLoadAndDispatch(t *testing.T) {
	db := assets.NewMockDB(map[string][]byte{"screen": []byte(`<kui version="1"><action name="confirm"/><body key="root"><button key="ok" id="confirm" onclick="confirm">OK</button></body></kui>`)})
	h := engine.NewHost("kui", nil, db)
	h.Window = &windowing.Window{}
	m := &ui.Manager{Host: h}
	if _, err := Load(m, "screen", nil, nil); err == nil {
		t.Fatal("missing callback")
	}
	var path string
	doc, err := Load(m, "screen", nil, map[string]func(*document.Element){"confirm": func(e *document.Element) { path = e.Attribute("data-kui-path") }})
	if err != nil {
		t.Fatal(err)
	}
	defer doc.Destroy()
	button, ok := doc.GetElementById("confirm")
	if !doc.StandardsMode || !ok {
		t.Fatal("missing button or standards mode")
	}
	button.UI.ExecuteEvent(ui.EventTypeClick)
	if path != "root/ok" {
		t.Fatal(path)
	}
}
