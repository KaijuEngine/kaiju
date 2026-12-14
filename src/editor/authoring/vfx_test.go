package authoring

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"

	"kaijuengine.com/vfx"
)

func vfxCall(t *testing.T, d *Document, draft *VFXDraft, name string, a args) any {
	t.Helper()
	value, err := draft.Call(t.Context(), d, "vfx."+name, a)
	if err != nil {
		t.Fatalf("vfx.%s: %v", name, err)
	}
	return value
}

func TestVFXPatchPreservesAuthoredSource(t *testing.T) {
	const src = `{"$schema":"schema.json","version":1,"seed":18446744073709551615,"name":"Spell",
		"markers":{"start":0.25,"release":0.5},
		"recipes":{"unused":{"capacity":1,"rate":1,"lifetime":[1,1],"appearance":{"shape":"glow","size":[1],"color":["#ffffff"]}}},
		"layers":[{"name":"Flare","recipe":"builtin/sparks","emission":{"at":"release"},"appearance":{"emission":2}}]}`
	var v VFXDraft
	vfxCall(t, nil, &v, "create", args{"source": src})
	old := v
	vfxCall(t, nil, &v, "patch", args{"set": args{"markers": args{"release": 1.5}}, "revision": old.Revision()})
	vfxCall(t, nil, &v, "patch", args{"layer": "Flare", "set": args{
		"motion": args{}, "appearance": args{"size": []any{0.2}},
		"emission": args{"loop": false, "delay": 0, "bursts": args{}},
	}})
	vfxCall(t, nil, &v, "add", args{"name": "Wave", "recipe": "builtin/shockwave"})
	info := vfxCall(t, nil, &v, "inspect", args{"layer": "Flare"}).(args)
	if info["capacity"] != 81 || info["revision"] == old.Revision() || string(old.Data) != src {
		t.Fatal(info)
	}
	raw, err := json.Marshal(info["layer"])
	if err != nil || !strings.Contains(string(raw), `"name":"Flare"`) {
		t.Fatalf("expanded layer must use schema names: %s, %v", raw, err)
	}
	vfxCall(t, nil, &v, "remove", args{"layer": "Wave"})
	expanded, err := vfx.Decode(v.Data)
	if err != nil {
		t.Fatal(err)
	}
	l := expanded.Layers[0]
	if len(expanded.Layers) != 1 || l.Emission.Loop || len(l.Motion) != 0 || len(l.Emission.Bursts) != 0 ||
		l.Appearance.Emission != 2 || len(l.Appearance.Size) != 1 || l.Appearance.Size[0] != 0.2 ||
		l.Emission.At != "release" || expanded.Markers["release"] != 1.5 || expanded.Markers["start"] != 0.25 {
		t.Fatal(expanded)
	}
	for _, preserved := range []string{`"$schema"`, `"unused"`, `"recipe": "builtin/sparks"`, `"delay": 0`, `"loop": false`, `18446744073709551615`} {
		if !bytes.Contains(v.Data, []byte(preserved)) {
			t.Fatalf("lost %s in %s", preserved, v.Data)
		}
	}
	if bytes.Contains(v.Data, []byte(`"velocity"`)) {
		t.Fatal("expanded recipe into source")
	}
}

func TestVFXPresetDraft(t *testing.T) {
	var v VFXDraft
	vfxCall(t, nil, &v, "create", args{"preset": "violet-ascension", "name": "Nightfall"})
	if v.ID != "" || v.Path != "" || !bytes.Contains(v.Data, []byte(`"recipes"`)) {
		t.Fatal("expected unsaved source with its local recipes")
	}
	before := v.Revision()
	for _, a := range []args{
		{"preset": "unknown"},
		{"preset": "campfire", "source": "{}"},
		{"preset": "campfire", "recipe": "builtin/campfire"},
		{"preset": "campfire", "layer": "Mist"},
	} {
		if _, err := v.Call(t.Context(), nil, "vfx.create", a); err == nil || v.Revision() != before {
			t.Fatalf("invalid preset request changed draft: %v", a)
		}
	}
}

func TestVFXBakeMeshPart(t *testing.T) {
	root := fixture(t)
	write(t, root, "Content/.kaiju.json", `{"id":"root","files":{"Triangle.obj":{"id":"triangle"}}}`)
	write(t, root, "Content/Triangle.obj", `o Tri
usemtl Mat
v 0 0 0
v 1 0 0
v 0 1 0
vt 0 0
vt 1 0
vt 0 1
vn 0 0 1
vn 0 0 1
vn 0 0 1
f 1/1/1 2/2/2 3/3/3`)
	d := open(t, root, "")
	var v VFXDraft
	vfxCall(t, d, &v, "create", args{"source": `{"version":1,"name":"Baked","layers":[
		{"name":"Dust","recipe":"builtin/sparks","emission":{"delay":0.2,"shape":"path","path":[[0,0,0],[1,0,0]]}}]}`})
	for _, mesh := range []string{"triangle", "Content/Triangle.obj", "triangle#mesh=tri"} {
		result := vfxCall(t, d, &v, "bake_surface", args{"layer": "Dust", "mesh": mesh}).(args)
		if result["triangleCount"] != 1 || bytes.Contains(v.Data, []byte("Triangle.obj")) {
			t.Fatal("missing face or retained dependency", result)
		}
		e, err := vfx.Decode(v.Data)
		if err != nil {
			t.Fatal(err)
		}
		m := e.Layers[0].Emission
		if m.Shape != "surface" || m.Delay != .2 || len(m.Triangles) != 3 || len(m.Path) != 0 {
			t.Fatalf("bad surface override %+v", m)
		}
	}
	original := v.Revision()
	for _, opts := range []args{
		{"mesh": "cube"}, {"layer": "Dust"}, {"layer": "unknown", "mesh": "cube"},
		{"layer": "Dust", "mesh": "triangle#mesh=missing"},
		{"layer": "Dust", "mesh": "plane", "revision": "old"},
	} {
		if _, err := v.Call(t.Context(), d, "vfx.bake_surface", opts); err == nil || v.Revision() != original {
			t.Fatalf("invalid bake changed draft %v", opts)
		}
	}
}

func TestVFXFailedEditsKeepDraft(t *testing.T) {
	var v VFXDraft
	vfxCall(t, nil, &v, "create", args{"recipe": "builtin/campfire"})
	if !bytes.Equal(v.Data, vfx.CampfireSource()) {
		t.Fatal("expected original campfire source")
	}
	vfxCall(t, nil, &v, "replace", args{"source": args{"version": 1, "name": "Fog",
		"layers": []any{args{"name": "Clouds", "recipe": "builtin/smoke"}}}})
	before := v.Revision()
	for _, tc := range []struct {
		name string
		a    args
	}{
		{"create", args{"recpie": "builtin/smoke"}},
		{"create", args{"source": "{}"}},
		{"create", args{"recipe": "builtin/unknown"}},
		{"replace", args{"source": `{"version":1,"version":2}`}},
		{"replace", args{"source": strings.Repeat(" ", maxVFXSource+1)}},
		{"patch", args{"set": args{"name": "New"}, "revision": "stale"}},
		{"patch", args{"set": args{"Layer": 1}}},
		{"patch", args{"layer": "Missing", "set": args{"rate": 2}}},
		{"patch", args{"layer": "Clouds", "set": args{"rate": -1}}},
		{"add", args{"name": "Clouds", "recipe": "builtin/smoke"}},
		{"remove", args{"layer": "Clouds"}},
		{"inspect", args{"layer": "Missing"}},
	} {
		if _, err := v.Call(t.Context(), nil, "vfx."+tc.name, tc.a); err == nil || v.Revision() != before {
			t.Fatalf("vfx.%s unexpectedly succeeded or changed the draft: %v", tc.name, err)
		}
	}
	info := vfxCall(t, nil, &v, "validate", args{"source": string(vfx.CampfireSource())}).(args)
	if info["name"] != "Windblown campfire" || before != v.Revision() {
		t.Fatal(info)
	}
}

func TestVFXCommitReopenAndConflicts(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	const file = "Content/FX/Fog.vfx"
	var v VFXDraft
	vfxCall(t, d, &v, "create", args{"path": file, "recipe": "builtin/smoke"})
	if _, err := v.Save(t.Context(), d); err == nil {
		t.Fatal("saved without request")
	}
	vfxCall(t, d, &v, "save", nil)
	if _, err := d.Files.Stat(file); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("wrote before commit", err)
	}
	if _, err := v.Call(t.Context(), d, "vfx.add", args{"name": "New", "recipe": "builtin/sparks"}); err == nil {
		t.Fatal("modified pending save")
	}
	if _, err := v.Save(t.Context(), open(t, fixture(t), "")); err == nil {
		t.Fatal("wrote to another project")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := v.Save(ctx, d); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	release, err := AcquireEditorLock(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Save(t.Context(), d); err == nil {
		t.Error("wrote to locked project")
	}
	release()
	first, err := v.Save(t.Context(), d)
	if err != nil || v.ID == "" || first["id"] != v.ID {
		t.Fatal(first, err)
	}
	project := open(t, root, "")
	var draft VFXDraft
	vfxCall(t, project, &draft, "open", args{"id": v.ID})
	vfxCall(t, project, &draft, "patch", args{"layer": "Smoke", "set": args{"rate": 10}})
	original := vfxCall(t, project, &draft, "source", args{"path": file}).(string)
	if original != string(v.Data) || original == string(draft.Data) {
		t.Fatal("path-qualified read replaced unsaved changes")
	}
	// The editor seeds an unsaved draft with the source it last read.
	live := VFXDraft{Data: draft.Data, Baseline: []byte(original), ID: v.ID, Path: file}
	vfxCall(t, project, &live, "save", nil)
	second, err := live.Save(t.Context(), project)
	if err != nil || second["updated"] != true || second["id"] != first["id"] {
		t.Fatal(second, err)
	}
	vfxCall(t, d, &v, "save", nil)
	if _, err := v.Save(t.Context(), d); err == nil {
		t.Fatal("overwrote another user's change")
	}
	fresh := open(t, root, "")
	if got := vfxCall(t, fresh, &VFXDraft{}, "source", args{"id": v.ID}); got != string(draft.Data) {
		t.Fatal(got)
	}
	vfxCall(t, project, &draft, "save", args{"path": "Content/Copy.vfx"})
	if _, err := draft.Save(t.Context(), project); err != nil || draft.ID == v.ID {
		t.Fatal("save copy", err)
	}
}

func TestVFXPathsAndConcurrentCreate(t *testing.T) {
	root := fixture(t)
	d := open(t, root, "")
	var v VFXDraft
	vfxCall(t, d, &v, "create", nil)
	for _, file := range []any{"../Content/Foo.vfx", "Content/../Other.vfx", "Content/.hidden.vfx", "database/Fog.vfx", "Content/No.txt", "Content/A.vfx:stream.vfx", true, ""} {
		if _, err := v.Call(t.Context(), d, "vfx.save", args{"path": file}); err == nil {
			t.Fatalf("accepted invalid file %v", file)
		}
	}
	const file = "Content/Race.vfx"
	vfxCall(t, d, &v, "save", args{"path": file})
	write(t, root, file, "external change")
	if _, err := v.Save(t.Context(), d); err == nil {
		t.Fatal("overwrote concurrent create")
	}
	if got, err := d.Files.ReadFile(file); err != nil || string(got) != "external change" {
		t.Fatal(string(got), err)
	}
}
