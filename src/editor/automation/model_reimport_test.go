package automation

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	db "kaijuengine.com/editor/project/project_database/content_database"
)

func TestModelReviewAndLinkedPlacement(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"database", "Content", "Imports"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("database/project.json", "{}")
	model := func(name, mesh string, x int) string {
		raw := make([]byte, 78)
		binary.LittleEndian.PutUint32(raw[12:], math.Float32bits(float32(x)))
		binary.LittleEndian.PutUint32(raw[28:], math.Float32bits(1))
		for i := range 3 {
			binary.LittleEndian.PutUint32(raw[44+12*i:], math.Float32bits(1))
		}
		raw[74] = 1
		raw[76] = 2
		return fmt.Sprintf(`{"asset":{"version":"2.0"},"scene":0,"scenes":[{"nodes":[0]}],
  "nodes":[{"name":"Crew","translation":[3,0,0],"children":[1,2,3]},
  {"name":"%s","mesh":0,"translation":[%d,0,0]},{"name":"Scout","mesh":0},{"name":"Pup","mesh":0}],
  "extensions":{"KHR_materials_variants":{"variants":[{"name":"Night"}]}},
  "materials":[{},{"name":"Dark"}],
  "meshes":[{"name":"%s","primitives":[{"attributes":{"POSITION":0,"NORMAL":2},"indices":1,"material":0,
    "extensions":{"KHR_materials_variants":{"mappings":[{"material":1,"variants":[0]}]}}}]}],
  "accessors":[{"bufferView":0,"componentType":5126,"type":"VEC3","count":3},{"bufferView":1,"componentType":5123,"type":"SCALAR","count":3},{"bufferView":2,"componentType":5126,"type":"VEC3","count":3}],
  "bufferViews":[{"buffer":0,"byteOffset":0,"byteLength":36},{"buffer":0,"byteOffset":72,"byteLength":6},{"buffer":0,"byteOffset":36,"byteLength":36}],
  "buffers":[{"byteLength":78,"uri":"data:application/octet-stream;base64,%s"}]}`, name, x, mesh, base64.StdEncoding.EncodeToString(raw))
	}
	first := model("Guard", "Hound", 1)
	write("Imports/Crew.gltf", first)
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	o := &Offline{Current: d}
	ro := Session("headless", o, Permissions{}).Handler()
	rw := Session("headless", o, Permissions{Save: true}).Handler()
	decline := func(h mcp.Handler, s, why string) {
		t.Helper()
		raw, _ := json.Marshal(Args{"script": s})
		if _, err := h(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), why) {
			t.Fatalf("%s got %v, want %s", s, err, why)
		}
	}
	action := run(t, rw, `kaiju.assets.import{source="Imports/Crew.gltf"}`).Data.(Args)["action"].(Args)
	id := action["id"].(string)
	preview, err := db.ReadSources(d.Files)
	if err != nil {
		t.Fatal(err)
	}
	if err := preview.UsePreviewMeshes(d.Files); err != nil {
		t.Fatal(err)
	}
	if entry, err := preview.Read(id); err != nil || !strings.HasSuffix(entry.Product, "/"+id+".glb") {
		t.Fatalf("preview did not resolve imported GLB for %s: %q, %v", id, entry.Product, err)
	}
	entry, _ := preview.Read(id)
	night := entry.Config.Mesh.Submeshes[0].MaterialVariants["Night"]
	if night == "" || night == entry.Config.Mesh.Submeshes[0].Material {
		t.Fatal("missing distinct Night variant")
	}
	decline(rw, `kaiju.assets.place_model{id="Content/Crew.gltf",variant="Dusk"}`, "unknown material variant")
	run(t, rw, fmt.Sprintf(`
 local m=kaiju.assets.place_model{id=%q,linked=true,variant="Night"}
 assert(#m.instances==3)
 local s=kaiju.stage.current()
 local a=s:get(m.instances[1].id)
 assert(a:describe().material==%q)
 assert(a:describe().mesh==s:get("Scout"):describe().mesh)
 assert(a:describe().mesh==s:get("Pup"):describe().mesh)
 a:set{name="Night watch",position=vec3(7,0,0),material="basic.material"}
 s:save("Main")`, id, night))
	revised := model("Chief", "Dog", 2)
	write("Imports/Crew.gltf", strings.Replace(first, `{"name":"Pup","mesh":0}`, `{"name":"Pup"}`, 1))
	decline(rw, `local p={id="Content/Crew.gltf",source="Imports/Crew.gltf"} local r=kaiju.assets.plan_reimport(p)
 assert(not r.canApply and #r.removed==1) p.revision=r.revision kaiju.assets.reimport(p)`, "missing parts")
	write("Imports/Crew.gltf", revised)
	const args = `{id="Content/Crew.gltf",source="Imports/Crew.gltf",remap={chief="guard"}}`
	review := run(t, ro, `local p=kaiju.assets.plan_reimport(`+args+`)
 assert(p.canApply and p.sourceChanged and #p.instances==3 and #p.moved==1)
 return p.revision`)
	revision := review.Data.(Args)["value"].(string)
	apply := fmt.Sprintf(`local p=%s p.revision=%q kaiju.assets.reimport(p)`, args, revision)
	decline(ro, apply, "permission")
	decline(rw, `kaiju.stage.current():create("cube") `+apply, "separately")
	decline(rw, `kaiju.assets.reimport{id="Content/Crew.gltf"}`, "revision")
	decline(ro, `kaiju.assets.plan_reimport{id="Content/Crew.gltf",source="../Other.gltf"}`, "relative")
	decline(ro, `kaiju.assets.plan_reimport{id="Content/Crew.gltf",remap={absent="guard"}}`, "unknown incoming")
	write("Imports/Crew.gltf", revised+" ")
	decline(rw, apply, "revision")
	if b, _ := d.Files.ReadFile("Content/Crew.gltf"); string(b) != first {
		t.Fatal("rejected reimport changed the model")
	}
	write("Imports/Crew.gltf", revised)
	run(t, rw, apply)
	check, err := authoring.Open(root, "Main")
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	inspect := Session("headless", &Offline{Current: check}, Permissions{}).Handler()
	run(t, inspect, fmt.Sprintf(`
 local p=kaiju.assets.plan_reimport{id=%q}
 assert(p.source=="Imports/Crew.gltf" and not p.sourceChanged and #p.instances==3)
 local s=kaiju.stage.current()
 local e=s:get("Night watch"):describe()
 assert(e.material=="basic.material" and e.position[1]==7)
 assert(s:get("Scout"):describe().material==%q)
 assert(e.mesh==s:get("Scout"):describe().mesh and e.mesh==s:get("Pup"):describe().mesh)`, id, night))
	reopened, err := check.Cache.Read(id)
	if err != nil || reopened.Config.Mesh.Submeshes[0].MaterialVariants["Night"] != night {
		t.Fatal("reimport changed variant IDs", err)
	}
	// The open import session uses the converted product. A newly opened
	// headless project only indexes source files until the next conversion.
	verts, _, err := o.Current.Geometry(id + "#mesh=guard")
	if err != nil || len(verts) < 3 || verts[1].Position[0] != 2 {
		t.Fatalf("geometry not updated %v %v", verts, err)
	}
}
