package automation

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
)

func TestAssetImportSession(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"database", "Content", "Imports"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(file, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, file), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("database/project.json", "{}")
	write("Imports/Panel.css", "div { color: #eef; }")
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	o := &Offline{Current: d}
	readonly := Session("headless", o, Permissions{}).Handler()
	granted := Session("headless", o, Permissions{Save: true}).Handler()
	const query = `{"query":"assets.plan_import","params":{"source":"Imports/Panel.css","path":"Content/UI/Panel.css"}}`
	res, err := readonly(t.Context(), "inspect", json.RawMessage(query))
	if err != nil {
		t.Fatal(err)
	}
	plan := res.Data.(Args)["result"].(Args)
	if plan["kind"] != "Css" || plan["path"] != "Content/UI/Panel.css" {
		t.Fatal(plan)
	}
	if _, err := granted(t.Context(), "inspect", json.RawMessage(strings.ReplaceAll(query, "plan_import", "import"))); err == nil {
		t.Fatal("inspection bypassed commit")
	}
	failure := func(h mcp.Handler, script, reason string) {
		t.Helper()
		raw, _ := json.Marshal(Args{"script": script})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), reason) {
			t.Fatalf("%s: %v (want %s)", script, err, reason)
		}
	}
	const queue = `kaiju.assets.import{source="Imports/Panel.css",path="Content/UI/Panel.css"}`
	failure(readonly, queue, "permission")
	failure(granted, queue+`; error("intentional")`, "intentional")
	failure(granted, `kaiju.stage.current():create('cube'); `+queue, "separately")
	failure(granted, `kaiju.history.preview('draft'); `+queue, "permission")
	failure(granted, queue+"; "+queue, "last")
	if d.Files.Exists("Content/UI") || d.Files.Exists(".kaiju") || len(d.Cache.List()) != 0 || len(o.Current.Stage.Entities) != 0 {
		t.Fatal("failed request wrote changes")
	}
	write("Imports/Panel.css", "div { color: #eee; }")
	failure(granted, fmt.Sprintf(`kaiju.assets.import{source="Imports/Panel.css",path="Content/UI/Panel.css",revision=%q}`, plan["revision"]), "changed")
	if d.Files.Exists("Content/UI") {
		t.Fatal("wrote stale plan")
	}
	result := run(t, granted, `local a={source="Imports/Panel.css",path="Content/UI/Panel.css"}
 a.revision=kaiju.assets.plan_import(a).revision
 return kaiju.assets.import(a)`)
	action := result.Data.(Args)["action"].(Args)
	if action["kind"] != "Css" || action["path"] != "Content/UI/Panel.css" {
		t.Fatal(action)
	}
	run(t, readonly, fmt.Sprintf(`assert(kaiju.assets.get(%q).name=="Panel")`, action["id"]))
	write("Imports/Panel.css", "body{}")
	failure(granted, queue, "conflict")
	raw, err := d.Files.ReadFile("Content/UI/Panel.css")
	if err != nil || string(raw) != "div { color: #eee; }" {
		t.Fatal("source changed after conflict", err)
	}

	write("Imports/Logo.svg", `<svg width="25%" viewBox="-2 0 48 32"/>`)
	run(t, granted, `local a={source="Imports/Logo.svg"}
 local plan=kaiju.assets.plan_import(a)
 assert(plan.kind=="SVG")
 a.revision=plan.revision
 return kaiju.assets.import(a)`)
	run(t, readonly, `local a=kaiju.assets.get("Logo.svg")
 assert(a.kind=="SVG" and a.svg.width==25 and a.svg.widthUnit=="%")
 assert(a.svg.height==nil and a.svg.viewBox[1]==-2 and a.svg.viewBox[4]==32)`)
}
