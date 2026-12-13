package authoring

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/ui/markup/document"
)

const hudFile = "Content/UI/Hud.html"

func uiCall(t *testing.T, d *Document, u *UILayout, name string, a args) any {
	t.Helper()
	result, err := u.Call(d, "ui."+name, a)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return result
}

func TestUILayoutPersistsAndUpdatesInPlace(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	var u UILayout
	if _, err := u.Save(d); err == nil {
		t.Fatal("saved unrequested UI")
	}
	uiCall(t, d, &u, "create", args{"path": hudFile})
	uiCall(t, d, &u, "append", args{"tag": "div", "id": "hud", "attrs": args{"class": "row"}})
	uiCall(t, d, &u, "append", args{"parent": "hud", "tag": "button", "id": "play", "attrs": args{"onclick": "playGame", "disabled": true}, "style": args{"width": "100px", "height": "20px"}})
	uiCall(t, d, &u, "append", args{"parent": "hud", "tag": "input", "id": "name"})
	uiCall(t, d, &u, "remove", args{"id": "name"})
	uiCall(t, d, &u, "set", args{"id": "play", "text": "Play <test> & play", "attrs": args{"disabled": false}, "style": args{"width": "160px"}})
	if raw := uiCall(t, d, &u, "source", nil).(string); !strings.Contains(raw, "Play &lt;test&gt; &amp; play") || !strings.Contains(raw, "width: 160px") || !strings.Contains(raw, "height: 20px") || strings.Contains(raw, "disabled") {
		t.Fatal(raw)
	}
	uiCall(t, d, &u, "validate", nil)
	uiCall(t, d, &u, "save", nil)
	if _, err := d.Files.Stat(hudFile); !os.IsNotExist(err) {
		t.Fatal("wrote before commit", err)
	}
	if _, err := u.Call(d, "ui.remove", args{"id": "play"}); err == nil {
		t.Fatal("modified a pending save")
	}
	id, err := u.Save(d)
	if err != nil || id == "" {
		t.Fatal(id, err)
	}
	other := open(t, root, "")
	var edit UILayout
	info := uiCall(t, other, &edit, "inspect", args{"path": hudFile, "id": "play"}).(args)
	if info["parent"] != "hud" || info["text"] != "Play <test> & play" || info["attrs"].(map[string]string)["onclick"] != "playGame" {
		t.Fatal(info)
	}
	uiCall(t, other, &edit, "open", args{"id": id})
	uiCall(t, other, &edit, "set", args{"id": "play", "text": "Replay"})
	uiCall(t, other, &edit, "save", nil)
	id2, err := edit.Save(other)
	if err != nil || id2 != id {
		t.Fatal(id2, id, err)
	}
	v := uiCall(t, d, &UILayout{}, "inspect", args{"path": hudFile, "id": "play"}).(args)
	if v["text"] != "Replay" {
		t.Fatal(v)
	}
}

func TestUILayoutTemplatesAndStylesheets(t *testing.T) {
	d := open(t, fixture(t), "")
	var style, layout UILayout
	uiCall(t, d, &style, "create", args{"path": "Content/UI/Hud.css", "css": "#hud { display: flex; width: 100%; }"})
	uiCall(t, d, &style, "save", nil)
	cssID, err := style.Save(d)
	if err != nil {
		t.Fatal(err)
	}
	source := "<!DOCTYPE html><html><head><link rel=\"stylesheet\" href=\"" + cssID + "\"><style>button { color: white; }</style></head><body><div id=\"hud\">{{if .Names}}{{range .Names}}<button>{{.}}</button>{{end}}{{end}}</div></body></html>"
	uiCall(t, d, &layout, "create", args{"path": hudFile, "html": source})
	uiCall(t, d, &layout, "set", args{"id": "hud", "attrs": args{"class": "menu"}})
	if !strings.Contains(layout.source, "{{range .Names}}<button>{{.}}</button>{{end}}") {
		t.Fatal("template changed", layout.source)
	}
	data := args{"Names": []any{"A&B", "<script>"}}
	uiCall(t, d, &layout, "preview", args{"data": data})
	html, err := layout.Preview()
	if err != nil {
		t.Fatal(err)
	}
	expected, err := document.TransformHTML(layout.source, data)
	if err != nil || expected != html || strings.Contains(html, "<script>") {
		t.Fatal(html, expected, err)
	}
	if _, err := layout.Save(d); err == nil {
		t.Fatal("preview should not authorize saving")
	}
}

func TestUILayoutConflict(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	var layout UILayout
	uiCall(t, d, &layout, "create", args{"path": hudFile})
	uiCall(t, d, &layout, "save", nil)
	if _, err := layout.Save(open(t, fixture(t), "")); err == nil {
		t.Fatal("committed draft to the wrong project")
	}
	release, err := AcquireEditorLock(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := layout.Save(d); err == nil {
		t.Error("write to busy project")
	}
	release()
	if _, err := layout.Save(d); err != nil {
		t.Fatal(err)
	}
	uiCall(t, d, &layout, "replace", args{"html": "<body>New</body>"})
	uiCall(t, d, &layout, "save", nil)
	write(t, root, hudFile, "<body>User edit</body>")
	if _, err := layout.Save(d); err == nil {
		t.Fatal("lost concurrent edit")
	}
	raw, err := os.ReadFile(filepath.Join(root, hudFile))
	if err != nil || string(raw) != "<body>User edit</body>" {
		t.Fatal(string(raw), err)
	}
}

func TestUILayoutSafety(t *testing.T) {
	d := open(t, fixture(t), "")
	var layout UILayout
	for _, name := range []string{"Content/../outside.html", "/Content/abs.html", "database/config.html", "Content/UI/file.go", "Content/.hidden.html", "Content/UI/Hud.html:stream.html"} {
		if _, err := layout.Call(d, "ui.create", args{"path": name}); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	for _, source := range []string{
		"<div><span></div>", "<div id='a'></div><label id='a'></label>",
		"<div onclick='a();b()'></div>", "<body><script>print(1)</script></body>",
		"<img src='../../private.png'>", "<link rel='stylesheet' href='https://example.org/s.css'>",
		"<img src='{{.Texture}}'>", "<a href='{{.External}}'>go</a>", "<input onclick='{{.Callback}}'>",
		"<a href='#valid' target='_blank'>go</a>", "<button onclick='a&#40;&#41;'>a</button>",
		"<style>button {background:u\\72l('file.png')}</style>", "<style>@import 'untrusted';</style>",
		"<style>button{color:red</style>", "<style>a{background-image:url(test)}</style>",
		"<div style='width:calc(1px'></div>", "<kaiju-include src='secret.html'/>",
		"<div>{{range 1000000}}x{{end}}</div>", "<div>{{printf \"%999999s\" \"hello\"}}</div>",
		"<div>{{with 100000000}}{{range .}}{{end}}{{end}}</div>",
		"<div>{{range .A}}{{range .B}}{{end}}{{end}}</div>", "<div>{{if .X}}</div>",
	} {
		if _, err := layout.Call(d, "ui.create", args{"path": hudFile, "html": source}); err == nil {
			t.Errorf("accepted %s", source)
		}
	}
	uiCall(t, d, &layout, "create", args{"path": hudFile, "html": "<div>{{.Text}}</div>"})
	if _, err := layout.Call(d, "ui.preview", args{"data": args{"Text": "{{.SecondPass}}"}}); err == nil {
		t.Fatal("second template pass")
	}
	if _, err := layout.Preview(); err == nil {
		t.Fatal("preview available after failed expansion")
	}
	if _, err := layout.Call(d, "ui.validate", args{"data": args{}}); err == nil {
		t.Fatal("missing binding accepted")
	}
	source := "<body>{{range .Items}}" + strings.Repeat("x", 1024) + "{{end}}</body>"
	if _, err := expandUILayout(source, args{"Items": make([]int, 300)}); err == nil {
		t.Fatal("expected an expansion limit")
	}
}

func TestUILayoutRevalidatesLoadedAndExpandedSources(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"content","files":{"Hud.html":{"id":"ui-hud"}}}`)
	write(t, root, "Content/Hud.html", `<body><button onclick="run();">Go</button></body>`)
	d := open(t, root, "")
	var layout UILayout
	uiCall(t, d, &layout, "open", args{"id": "ui-hud"})
	for _, op := range []string{"ui.preview", "ui.save"} {
		if _, err := layout.Call(d, op, nil); err == nil {
			t.Fatal("accepted untrusted project callback", op)
		}
	}
	uiCall(t, d, &layout, "replace", args{"html": `<body>{{range .Items}}<div id="item">{{.}}</div>{{end}}</body>`})
	for _, op := range []string{"ui.preview", "ui.save"} {
		if _, err := layout.Call(d, op, args{"data": args{"Items": []any{"A", "B"}}}); err == nil {
			t.Fatal("duplicate IDs after expansion", op)
		}
	}
	if _, err := layout.Save(d); err == nil {
		t.Fatal("failed validation queued a save")
	}
}
