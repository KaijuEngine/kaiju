package automation

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering"
)

func studioSDK(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("requires Vulkan SDK")
	}
	old := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = old })
	pfs.EngineFS.EngineFileSystemInterface = os.DirFS("../..").(pfs.EngineFileSystemInterface)
}

func studioMustFail(t *testing.T, h mcp.Handler, script string, want string) {
	t.Helper()
	raw, _ := json.Marshal(Args{"script": script})
	if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("expected %q from %s, got %v", want, script, err)
	}
}

func TestStudioSavePermissionsAndRollback(t *testing.T) {
	root, o := contentProject(t)
	const create = `local m=kaiju.material; m.create{preset="unlit"}; `
	const save = `m.save{path="Content/Test.material"}`
	for _, mode := range []string{"headless", "editor"} {
		denied := Session(mode, o, Permissions{}).Handler()
		studioMustFail(t, denied, create+save, "save permission")
		h := Session(mode, o, Permissions{Save: true}).Handler()
		studioMustFail(t, h, create+save+`;error("abort")`, "abort")
		studioMustFail(t, h, create+`m.save{path="Content/../Test.material"}`, "project-relative")
		studioMustFail(t, h, create+`m.save{path="Content/Test.html"}`, ".material")
		studioMustFail(t, h, create+`m.save{path="Content/Test.material",revision="stale"}`, "revision")
		studioMustFail(t, h, create+`kaiju.stage.current():create("cube"); `+save, "separately")
		studioMustFail(t, h, create+`m.patch{edits={{op="set",id="baseMap",asset="invalid"}}};`+save, "texture")
		if _, err := os.Stat(filepath.Join(root, "Content", "Test.material")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("failed save touched disk: %v", err)
		}
		if len(o.Current.Stage.Entities) != 0 || len(o.Current.Cache.List()) != 0 {
			t.Fatal("failed save mutated project")
		}
	}
}

func TestStudioSaveReopenApplyUndo(t *testing.T) {
	studioSDK(t)
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	const file = "Content/Looks/Glass.material"
	const open = `local m=kaiju.material;local d=m.open{path="Content/Looks/Glass.material"}; `
	result := run(t, h, `local m=kaiju.material
 local d=m.create{preset="toon-glass",name="Potion"}
 m.save{path="Content/Looks/Glass.material",revision=d.revision}`)
	action := result.Data.(Args)["action"].(Args)
	id := action["id"].(string)
	revision := action["revision"].(string)
	if id == "" || action["path"] != file || revision == "" {
		t.Fatal(action)
	}
	checkAsset := func() {
		raw, err := o.Current.Files.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var data rendering.MaterialData
		if err := json.Unmarshal(raw, &data); err != nil {
			t.Fatal(err)
		}
		if err := data.ValidateProgram(); err != nil {
			t.Fatal(err)
		}
		if data.Program.Picking == nil || !strings.HasPrefix(data.Program.Surface.Shader.Name, "material/"+id+"/") {
			t.Fatal("shader identity or picking pass lost")
		}
	}
	checkAsset()
	run(t, h, `local m=kaiju.material
 local matches=m.library{query="Looks/Glass"}.project
 assert(#matches==1 and matches[1].id=="`+id+`")
 local style=m.style{id=matches[1].id}
 assert(#style.layers==3 and #style.functions>=3 and #style.palette.tint==3)
 local draft=m.create{name="Painted Glaze"}
 m.patch{edits={{op="stack.import",asset=matches[1].path}}}
 assert(#m.inspect().layers==3 and m.validate().valid)
 assert(m.inspect{id=matches[1].id}.revision=="`+revision+`")
 m.create{}
 m.patch{edits={{op="function.import",asset=matches[1].id,id=style.functions[1].id}}}
 assert(#m.style().functions>=1)`)
	studioMustFail(t, h, `kaiju.material.create{};kaiju.material.save{path="Content/Looks/Glass.material"}`, "already exists")
	run(t, h, open+`m.variation{name="outdated"}`)
	result = run(t, h, open+`local patch=m.patch{edits={{op="settings",settings={name="Revised Potion"}}}}
 m.save{revision=patch.revision}`)
	updated := result.Data.(Args)["action"].(Args)
	if updated["updated"] != true || updated["id"] != id || updated["revision"] == revision {
		t.Fatal(updated)
	}
	checkAsset()
	studioMustFail(t, h, `kaiju.material.open{variation="outdated"};kaiju.material.save{}`, "changed on disk")
	fresh, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	h = Session("headless", &Offline{Current: fresh}, Permissions{}).Handler()
	run(t, h, open+`assert(d.source.document.name=="Revised Potion" and d.id=="`+id+`")
 local s=kaiju.stage.current()
 s:create("cube",{name="Box"})
 s:create("entity",{name="Empty"})
 s:create("sphere",{name="Fixed",locked=true})`)
	studioMustFail(t, h, `kaiju.material.apply{entity="Empty",id="`+id+`"}`, "mesh")
	studioMustFail(t, h, `kaiju.material.apply{entity="Fixed",id="`+id+`"}`, "locked")
	studioMustFail(t, h, `kaiju.material.apply{entity="Box",id="`+id+`",revision="`+revision+`"}`, "revision")
	run(t, h, open+`local e=kaiju.stage.current():get("Box")
 m.apply{entity=e.id,path=d.path,revision=d.revision}
 local info=e:describe()
 assert(info.material==d.id and #info.shaderProperties>0)`)
	run(t, h, `kaiju.history.undo()`)
	run(t, h, `assert(kaiju.stage.current():get("Box"):describe().material~="`+id+`")`)
	run(t, h, `kaiju.history.redo()`)
	run(t, h, `assert(kaiju.stage.current():get("Box"):describe().material=="`+id+`")`)
	run(t, h, `local r=kaiju.project.validate()
 assert(r.valid and r.materials==1 and r.editableMaterials==1 and #r.sourceRoundTrips==2)`)
}

func TestStudioSaveCanceled(t *testing.T) {
	_, o := contentProject(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	s, _ := ms.FromPreset("unlit")
	if _, err := cookMaterial(ctx, o.Current, s); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled cook: %v", err)
	}
	if err := o.Current.WriteStudio(ctx, "Content/Cancelled.material", "discard", "", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled save: %v", err)
	}
}

func TestVertexToonExample(t *testing.T) {
	studioSDK(t)
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	example, err := os.ReadFile("../../../docs/examples/automation/vertex_toon.lua")
	if err != nil {
		t.Fatal(err)
	}
	execute := func(mode, id string) mcp.Result {
		t.Helper()
		raw, _ := json.Marshal(Args{"script": string(example), "params": Args{"mode": mode, "id": id, "entity": "Actor"}})
		r, err := h(t.Context(), "execute", raw)
		if err != nil {
			t.Fatal(mode, err)
		}
		return r
	}
	execute("inspect", "")
	execute("preview", "")
	action := execute("save", "").Data.(Args)["action"].(Args)
	id := action["id"].(string)
	run(t, h, `local s=kaiju.stage.current()
 s:create("cube",{name="Actor"})
 s:save("Painted")`)
	execute("apply", id)
	fresh, err := authoring.Open(root, "Painted")
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	h = Session("headless", &Offline{Current: fresh}, Permissions{}).Handler()
	execute("verify", id)

	raw, err := fresh.Files.ReadFile(action["path"].(string))
	if err != nil {
		t.Fatal(err)
	}
	var mat rendering.MaterialData
	if err := json.Unmarshal(raw, &mat); err != nil {
		t.Fatal(err)
	}
	shader := rendering.NewShader(mat.Program.Surface.Shader.Compile())
	a, b := shader.NewPropertyDrawInstance(), shader.NewPropertyDrawInstance()
	const rim = "layer.rim.intensity"
	if err := a.SetFloat(rim, .42); err != nil {
		t.Fatal(err)
	}
	alert, err := a.Response("alert")
	if err != nil {
		t.Fatal(err)
	}
	if err := alert.Set(1); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.Property(rim); got != float32(1.2) {
		t.Fatalf("alert rim = %v", got)
	}
	if got, _ := b.Property(rim); got != float32(.18) {
		t.Fatalf("alert changed another instance's rim to %v", got)
	}
	if err := alert.Reset(); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.Property(rim); got != float32(.42) {
		t.Fatalf("artist override lost after alert, got %v", got)
	}
}

func TestStudioPersistentArtistProtections(t *testing.T) {
	studioSDK(t)
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	const open = `local m=kaiju.material; local d=m.open{path="Content/Hero.material"}; `
	const edit = `m.patch{edits={{op="set",id="opacity",value=.22}}}; `
	run(t, h, `local m=kaiju.material; m.create{preset="toon-glass"}; m.save{path="Content/Hero.material"}`)
	run(t, h, open+edit+`m.variation{name="Earlier"}`)
	run(t, h, open+edit+`m.fork{name="Old gallery"}`)
	doc := o.Current
	s, id, path, err := doc.OpenStudio("Content/Hero.material")
	if err != nil {
		t.Fatal(err)
	}
	base := ms.Revision(s)
	var history ms.History
	if _, err = history.SetProtection(&s, ms.Lock{Kind: "parameter", ID: "opacity"}, true); err != nil {
		t.Fatal(err)
	}
	raw, err := cookStudioAsset(t.Context(), doc, s, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.WriteStudio(t.Context(), path, id, base, raw); err != nil {
		t.Fatal(err)
	}
	for _, script := range []string{
		`m.preview{variation="Earlier"}`,
		`m.open{variation="Earlier"}; m.save{}`,
		`m.share{variation="Earlier"}`,
	} {
		studioMustFail(t, h, open+script, "artist protections")
	}
	studioMustFail(t, h, open+`m.accept{variation="Earlier"}`, "locked")
	run(t, h, open+`m.lock{locks={{kind="parameter",id="tint"}}}`)
	run(t, h, open+`assert(#d.locks==1 and #d.protections==1); m.unlock{all=true}`)
	run(t, h, open+`assert(#d.locks==0 and d.protections[1].id=="opacity")
 assert(m.graph{}.protections[1].id=="opacity")
 m.patch{edits={{op="set",id="tint",value={.3,.6,.9}}}}
 m.save{}`)
	fresh, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	h = Session("headless", &Offline{Current: fresh}, Permissions{}).Handler()
	run(t, h, open+`assert(#d.locks==0 and #d.protections==1 and d.source.protections[1].kind=="parameter")`)
	studioMustFail(t, h, open+edit, "locked")
	studioMustFail(t, h, open+`m.checkout{branch="Old gallery"}`, "locked")
}

func TestStudioSaveCurrentKeepsIdentityAndProtections(t *testing.T) {
	studioSDK(t)
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local m=kaiju.material; m.create{preset="unlit"};m.preview{}`)
	run(t, h, `local m=kaiju.material; m.current();m.lock{locks={{kind="parameter",id="tint"}}}`)
	const current = `local m=kaiju.material;local d=m.current(); `
	run(t, h, current+`m.variation{name="Earlier"}`)
	next := run(t, h, current+`m.patch{edits={{op="settings",settings={name="Edited"}}}}
	m.save{path="Content/Edited.material"}`).Data.(Args)["action"].(Args)
	id := next["id"].(string)
	run(t, h, current+`assert(d.id=="`+id+`" and d.source.document.name=="Edited" and #d.locks==1)
	assert(not pcall(m.patch,{edits={{op="set",id="tint",value={1,0,0}}}}))
	m.save{}`)
	// Saving an earlier detached proposal never moves the current document.
	run(t, h, `local m=kaiju.material; m.open{variation="Earlier"};m.save{path="Content/Earlier.material"}`)
	run(t, h, current+`assert(d.id=="`+id+`" and #d.locks==1 and d.revision=="`+next["revision"].(string)+`")`)
}
