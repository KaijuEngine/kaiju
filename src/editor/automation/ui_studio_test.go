package automation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/authoring"
)

const studioCreate = `local ui=kaiju.ui
  local d=ui.create{path="Content/UI/Test.kui",source=[[
  <kui version="1"><prop name="label" type="string"/>
  <style>.heading {color: #ffffff}</style>
  <body key="root"><div key="title" class="heading">{label}</div></body></kui>]]}
`

func TestUIStudioLayerSession(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, studioCreate+`local updated=ui.patch{revision=d.revision,edits={
        {op="duplicate",keys={"title"}},
        {op="group",keys={"title","title2"},value="Row"}
    }}
    assert(ui.validate{data={label="Item"}}.count==4)
    assert(ui.inspect{key="title2"}.nodes[1].parent=="group")
    assert(ui.undo{revision=updated.revision}.revision==d.revision)`)
}

func TestUIStudioPreviewSamples(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, studioCreate+`ui.preview{}`)
	run(t, h, `local u=kaiju.ui; u.resume(); assert(u.validate().valid)`)
	for _, call := range []string{`ui.validate{}`, `ui.preview{data={other="explicit"}}`} {
		raw, _ := json.Marshal(Args{"script": studioCreate + call})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), "missing property") {
			t.Fatalf("%s should require the missing input, got %v", call, err)
		}
	}
}

func TestUIStudioSession(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, studioCreate+`assert(ui.inspect{key="title"}.nodes[1].tag=="div")
        assert(ui.validate{data={label="Inventory"}}.count==2)
        ui.preview{revision=d.revision}`)
	checkFailure := func(script, part string) {
		t.Helper()
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), part) {
			t.Fatalf("wanted %q from %q, got %v", part, script, err)
		}
	}
	const update = `local ui=kaiju.ui
        local d=ui.resume()
        local next=ui.patch{revision=d.revision,edits={
            {op="css",selector=".heading",name="color",value="#e3ff00"},
            {op="text",key="title",value="Changed"}}}
        assert(next.revision~=d.revision)
    `
	checkFailure(update+`ui.save{}`, "permission")
	checkFailure(update+`ui.preview{}; error("abort")`, "abort")
	checkFailure(update+`ui.patch{revision=d.revision,edits={{op="remove",key="title"}}}`, "revision")
	checkFailure(update+`ui.validate{data={label=123}}`, "string")
	checkFailure(update+`kaiju.stage.current():create("cube");ui.preview{}`, "separately")
	checkFailure(update+`ui.preview{}; return function() end`, "serialize")
	run(t, h, `local u=kaiju.ui;assert(u.context().revision==u.resume().revision)
        assert(u.source():find("{label}"))`)
	run(t, h, update+`ui.preview{}`)
	run(t, h, `local u=kaiju.ui;local n=u.resume()
        local before=u.undo{revision=n.revision}
        assert(u.source():find("{label}"))
        assert(u.redo{revision=before.revision}.revision==n.revision)
        assert(u.source():find("#e3ff00"))
        assert(u.validate().valid)`)
	if _, err := h(t.Context(), "capture", json.RawMessage(`{"target":"ui","revision":"old"}`)); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "Content", "UI", "Test.kui")); !os.IsNotExist(err) {
		t.Fatal("unexpected persistent write")
	}
	for _, query := range []string{"ui.capabilities", "ui.context", "ui.library"} {
		if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"`+query+`"}`)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestUIStudioMCPPersistence(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, studioCreate+`ui.save{revision=d.revision,data={label="Test"}}`)
	fresh, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	reader := Session("headless", &Offline{Current: fresh}, Permissions{}).Handler()
	run(t, reader, `local u=kaiju.ui
        local id=u.library{query="Test.kui"}[1].id
        local d=u.open{id=id}
        assert(d.path=="Content/UI/Test.kui" and not d.dirty)
        assert(u.inspect().props[1].name=="label")
        assert(u.validate{data={label="Loaded"}}.valid)`)
	file := filepath.Join(root, "Content", "UI", "Test.kui")
	if err := os.WriteFile(file, []byte("external"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := h(t.Context(), "execute", json.RawMessage(`{"script":"kaiju.ui.resume();kaiju.ui.save{}"}`)); err == nil {
		t.Fatal("stale source overwritten")
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "external" {
		t.Fatal(err, string(data))
	}
}
