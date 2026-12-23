package automation

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
)

func contentProject(t *testing.T) (string, *Offline) {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"database", "Content"} {
		if err := os.Mkdir(filepath.Join(root, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "database", "project.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return root, &Offline{Current: d}
}

func TestContentAcrossTransports(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	// Drive the same session over legacy stdio and authenticated HTTP.
	var in, out bytes.Buffer
	enc := json.NewEncoder(&in)
	in.WriteString(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
`)
	script, err := os.ReadFile("../../../docs/examples/automation/moving_platform.lua")
	if err != nil {
		t.Fatal(err)
	}
	for i, src := range []string{string(script), `
 local ui=kaiju.ui
 ui.create{path="Content/UI/Menu.html"}
 ui.append{parent="root",id="title",tag="div",text="Stage"}
 ui.set{id="title",text="Launch"}
 assert(ui.validate().valid)
 ui.save()`} {
		if err := enc.Encode(Args{"jsonrpc": "2.0", "method": "tools/call", "id": i + 2, "params": Args{"name": "execute", "arguments": Args{"script": src}}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := mcp.ServeStdio(t.Context(), &in, &out, h); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), `"structuredContent"`) != 2 || strings.Contains(out.String(), `"isError":true`) {
		t.Fatal(out.String())
	}
	srv := httptest.NewServer(mcp.HTTPHandler("test-key", h))
	defer srv.Close()
	client := mcp.Client(srv.URL+"/mcp", "test-key")
	for _, tc := range []struct{ query, params, expected string }{
		{"animation.sample", `{"id":"Lift","time":0.5}`, `"position":[-1,0.5,0]`},
		{"ui.inspect", `{"path":"Content/UI/Menu.html","id":"title"}`, `"text":"Launch"`},
		{"stage.list", `{"query":"Dock","limit":1}`, `"name":"Dock -2"`},
	} {
		raw, _ := json.Marshal(Args{"query": tc.query, "params": json.RawMessage(tc.params)})
		r, err := client(t.Context(), "inspect", raw)
		data, _ := json.Marshal(r.Data)
		if err != nil || !bytes.Contains(data, []byte(tc.expected)) {
			t.Fatal(tc.query, string(data), err)
		}
	}
	for _, name := range []string{"animation.delete", "ui.set", "ui.save", "assets.import", "history.undo"} {
		raw, _ := json.Marshal(Args{"query": name})
		if _, err := client(t.Context(), "inspect", raw); err == nil || !strings.Contains(err.Error(), "unknown inspection") {
			t.Fatal(name, err)
		}
	}
	run(t, client, `kaiju.history.preview("Shift")
    kaiju.animation.keyframe{id="Lift",time=1,position=vec3(0,5,0)}`)
	run(t, client, `assert(kaiju.animation.sample{id="Lift",time=1}.position[2]==1)
   local v=kaiju.history.list()[1]
   assert(#v.changes.modified==1)`)
	run(t, client, `kaiju.history.accept("Shift")`)
	run(t, client, `assert(kaiju.animation.sample{id="Lift",time=1}.position[2]==5)`)
	run(t, client, `kaiju.history.undo()`)
	run(t, client, `assert(kaiju.animation.sample{id="Lift",time=1}.position[2]==1)`)
	reopened, err := authoring.Open(root, "Lift")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	run(t, Session("headless", &Offline{Current: reopened}, Permissions{}).Handler(), `
 assert(kaiju.ui.inspect{path="Content/UI/Menu.html",id="title"}.text=="Launch")
 assert(kaiju.animation.get{id="Lift"}.count==3)`)
}

func TestLayoutPermissionAndCommit(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	readonly := Session("headless", o, Permissions{}).Handler()
	const create = `kaiju.ui.create{path="Content/Menu.html"}; `
	run(t, readonly, create+`return kaiju.ui.source()`)
	for _, tc := range []struct {
		call        mcp.Handler
		source, err string
	}{
		{readonly, create + `kaiju.ui.save()`, "permission"},
		{h, create + `kaiju.ui.save();error("abort")`, "abort"},
		{h, create + `kaiju.stage.current():create("cube");kaiju.ui.save()`, "separately"},
		{h, create + `kaiju.ui.save();kaiju.stage.current():create("cube")`, "queue"},
		{h, create + `kaiju.ui.save();return function()end`, "serialize"},
	} {
		raw, _ := json.Marshal(Args{"script": tc.source})
		if _, err := tc.call(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), tc.err) {
			t.Fatal(tc.source, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "Content", "Menu.html")); !os.IsNotExist(err) || len(o.Current.Stage.Entities) != 0 {
		t.Fatal("failed script committed edits")
	}
	run(t, h, create+`kaiju.ui.save()`)
	run(t, h, `kaiju.ui.open{path="Content/Menu.html"}
 kaiju.ui.append{parent="root",tag="div",id="test",text="ok"}
 kaiju.ui.save()`)
	run(t, h, `assert(kaiju.ui.inspect{path="Content/Menu.html",id="test"}.text=="ok")`)
}

func TestAlwaysPackageSession(t *testing.T) {
	root, o := contentProject(t)
	d := o.Current
	if err := d.Files.WriteFile("Content/icon.png", []byte("pixels"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.Files.WriteFile("Content/.kaiju.json", []byte(`{"id":"root","files":{"icon.png":{"id":"icon"}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.Cache.Build(d.Files); err != nil {
		t.Fatal(err)
	}
	read := Session("headless", o, Permissions{}).Handler()
	save := Session("headless", o, Permissions{Save: true}).Handler()
	const pin = `kaiju.assets.set_always_package{id="icon",enabled=true}`
	for _, tc := range []struct {
		call         mcp.Handler
		script, want string
	}{
		{read, pin, "permission"}, {save, pin + `;error("abort")`, "abort"},
		{save, `kaiju.assets.set_always_package{folder="Content/../database",enabled=true}`, "Content folder"},
		{save, `kaiju.assets.set_always_package{id="icon"}`, "enabled"},
	} {
		raw, _ := json.Marshal(Args{"script": tc.script})
		if _, err := tc.call(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatal(tc.script, err)
		}
	}
	run(t, read, `assert(#kaiju.assets.always_package().assets==0)`)
	run(t, save, pin)
	run(t, save, `kaiju.assets.set_always_package{folder="Content",enabled=true}`)
	reopened, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	h := Session("headless", &Offline{Current: reopened}, Permissions{Save: true}).Handler()
	run(t, h, `local a=kaiju.assets.always_package().assets[1]; assert(a.asset and a.id=="icon" and a.folders[1]=="Content")`)
	run(t, h, `kaiju.assets.set_always_package{id="icon",enabled=false}`)
	run(t, h, `local a=kaiju.assets.always_package().assets[1]; assert(not a.asset and a.folders[1]=="Content")`)
}

func TestTextureFilterSession(t *testing.T) {
	root, o := contentProject(t)
	d := o.Current
	if err := d.Files.WriteFile("Content/icon.png", []byte("pixels"), 0600); err != nil {
		t.Fatal(err)
	}
	const manifest = `{"id":"root","defaults":{"filter":"Nearest"},"files":{"icon.png":{"id":"icon","tags":["ui"]}}}`
	if err := d.Files.WriteFile("Content/.kaiju.json", []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.Cache.Build(d.Files); err != nil {
		t.Fatal(err)
	}
	readonly := Session("headless", o, Permissions{}).Handler()
	h := Session("headless", o, Permissions{Save: true}).Handler()
	const save = `kaiju.assets.set_texture_filter{id="icon",mode="Linear"}`
	for _, tc := range []struct {
		call         mcp.Handler
		script, want string
	}{
		{readonly, save, "permission"},
		{h, save + `; error("abort")`, "abort"},
		{h, `kaiju.assets.set_texture_filter{id="icon",mode="Auto"}`, "invalid texture filter"},
	} {
		raw, _ := json.Marshal(Args{"script": tc.script})
		if _, err := tc.call(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatal(tc.script, err)
		}
	}
	const inherited = `local a=kaiju.assets.get("icon")
 assert(a.filterMode=="Inherit" and a.filter=="Nearest")`
	run(t, readonly, inherited)
	run(t, h, save)
	reopened, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	h = Session("headless", &Offline{Current: reopened}, Permissions{Save: true}).Handler()
	run(t, h, `local a=kaiju.assets.get("icon")
 assert(a.filterMode=="Linear" and a.filter=="Linear" and a.inheritedFilter=="Nearest" and a.tags[1]=="ui")
 kaiju.assets.set_texture_filter{id=a.id,mode="Inherit"}`)
	run(t, h, inherited)
}

func TestMaterialAndTimelinePreview(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") != "1" {
		t.Skip("set KAIJU_TEST_VULKAN=1")
	}
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			img.SetNRGBA(x, y, color.NRGBA{0, 255, 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Paint.png"), buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	run(t, h, `kaiju.assets.import{source="Paint.png"}`)
	run(t, h, `local asset=kaiju.assets.get('Content/Paint.png')
 local e=kaiju.stage.current():create("cube",{name="Mover",textures={asset.id}})
 kaiju.animation.create{id=e.id,keyframes={{time=0,position=vec3()},{time=1,position=vec3(3,0,0)}}}
 e.locked=true`)
	capture := func(target string, time int) (image.Image, []int) {
		raw, _ := json.Marshal(Args{"target": target, "width": 400, "height": 200, "eye": []int{0, 0, 5}, "lookAt": []int{0, 0, 0}, "time": time})
		r, err := h(t.Context(), "capture", raw)
		if err != nil {
			t.Fatal(err)
		}
		im, err := png.Decode(bytes.NewReader(r.PNG))
		if err != nil {
			t.Fatal(err)
		}
		objects := r.Data.(Args)["objects"].([]Args)
		if len(objects) != 1 {
			t.Fatal(objects)
		}
		return im, objects[0]["bounds"].([]int)
	}
	im, before := capture("material", 0)
	lighting, _ := capture("lighting", 0)
	light, _, _, _ := lighting.At(200, 100).RGBA()
	r, g, b, _ := im.At(200, 100).RGBA()
	if r != 0 || g != light || light == 0 || light == 65535 || b != 0 {
		t.Fatal("expected the green texture modulated by preview lighting", r, g, b, light)
	}
	_, after := capture("material", 1)
	if after[0] <= before[2] {
		t.Fatal(before, after)
	}
	run(t, h, `assert(kaiju.stage.current():get("Mover").position.x==0)`)
}
