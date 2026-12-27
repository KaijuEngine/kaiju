package automation

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
	"kaijuengine.com/tinybvh"
)

func TestTerrainSession(t *testing.T) {
	for _, mode := range []string{"editor", "headless"} {
		t.Run(mode, func(t *testing.T) {
			root, o := contentProject(t)
			h := Session(mode, o, Permissions{Save: true}).Handler()
			read := Session(mode, o, Permissions{}).Handler()
			reject := func(handler mcp.Handler, script, why string) {
				t.Helper()
				raw, _ := json.Marshal(Args{"script": script})
				if _, err := handler(t.Context(), "execute", raw); err == nil || !strings.Contains(err.Error(), why) {
					t.Fatalf("expected %q for %q, got %v", why, script, err)
				}
			}
			const start = `local t=kaiju.terrain
    assert(kaiju.supports("terrain"))
    assert(#t.tools()>=40 and t.tools()[1].id=="rectangle")
    local a=t.create{name="Hill",columns=8,rows=4}
    assert(a.vertices==45 and a.triangles==64 and a.active==2)
    local layers=t.inspect().layers
    assert(layers[1].name=="Base" and layers[1].operations[1].tool=="rectangle" and layers[2].name=="Sculpt")
    local b=t.patch{revision=a.revision,edits={
      {op="add",name="Grass"}, {op="nest"},
      {op="layer",opacity=.5},
      {op="tool",tool="attribute",channel="mask",value=1},
      {op="foliage",species={mesh="test-mesh",name="Plants",density=.2,mask="mask"}},
      {op="settings",collision=true}
    }}
    assert(t.inspect().layers[3].depth==1 and b.placements>0)
    local c=t.undo{revision=b.revision}
    assert(c.revision==a.revision and c.placements==0)
    local d=t.redo{revision=c.revision}
    assert(d.revision==b.revision)
    `
			const save = `t.save{revision=d.revision}`
			reject(read, start+save, "permission")
			reject(read, start+`t.compile{revision=d.revision}`, "permission")
			reject(h, start+`t.save{path="../bad.terrain.json",revision=d.revision}`, "terrain source")
			reject(h, start+`t.patch{revision=a.revision,edits={{op="delete"}}}`, "stale")
			reject(h, start+`t.patch{revision=d.revision,edits={{op="select",index=2},{op="lock"},{op="select",index=3},{op="layer",opacity=.4}}}`, "unlock")
			reject(h, start+`kaiju.stage.current():create("cube");`+save, "separately")
			reject(h, start+save+`;error("abort terrain")`, "abort terrain")
			if o.Current.Files.Exists("database/terrain/Hill.terrain.json") {
				t.Fatal("unexpected terrain write")
			}
			run(t, h, start+save)
			if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"terrain.inspect","params":{"path":"database/terrain/Hill.terrain.json"}}`)); err != nil {
				t.Fatal(err)
			}
			if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"terrain.save"}`)); err == nil {
				t.Fatal("terrain.save allowed through inspect")
			}
			doc, err := authoring.Open(root, "")
			if err != nil {
				t.Fatal(err)
			}
			defer doc.Close()
			run(t, Session("headless", &Offline{Current: doc}, Permissions{}).Handler(), `
    local t=kaiju.terrain
    local r=t.open{path="database/terrain/Hill.terrain.json"}
    assert(r.layers[3].name=="Grass" and r.layers[3].opacity==.5)
    assert(r.collision and r.placements>0 and r.channels[1]=="mask" and not r.dirty)
    local u=t.patch{revision=r.revision,edits={
       {op="removeFoliage",index=1},
       {op="replace",index=1,tool="heightSculpt",center={0,0,0},radius=10,strength=2},
       {op="operation",index=1,action="duplicate"},
       {op="remove",index=1}
    }}
    assert(t.inspect().layers[3].operations[1].strength==2 and u.placements==0)`)
		})
	}
}

func TestTerrainExample(t *testing.T) {
	root, o := contentProject(t)
	script, err := os.ReadFile("../../../docs/examples/automation/mesh_terrain.lua")
	if err != nil {
		t.Fatal(err)
	}
	run(t, Session("headless", o, Permissions{}).Handler(), string(script))
	for _, step := range []string{"save", "compile", "place"} {
		d, err := authoring.Open(root, "")
		if err != nil {
			t.Fatal(err)
		}
		h := Session("headless", &Offline{Current: d}, Permissions{Save: true}).Handler()
		req, _ := json.Marshal(Args{"script": string(script), "params": Args{"step": step, "stage": "Foothills"}})
		_, err = h(t.Context(), "execute", req)
		d.Close()
		if err != nil {
			t.Fatalf("terrain %s: %v", step, err)
		}
	}
	d, err := authoring.Open(root, "Foothills")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if len(d.Stage.Entities) != 1 || len(d.Stage.Entities[0].Children) == 0 {
		t.Fatalf("missing terrain sections")
	}
	followup, err := os.ReadFile("../../../docs/examples/automation/mesh_terrain_followup.lua")
	if err != nil {
		t.Fatal(err)
	}
	h := Session("headless", &Offline{Current: d}, Permissions{}).Handler()
	run(t, h, string(followup))
	// Convert a real compiled Stage section. The imported mesh must remain
	// available after resizing its editable Base operation.
	req, _ := json.Marshal(Args{"params": Args{"mesh": d.Stage.Entities[0].Children[0].Mesh}, "script": `
 local t=kaiju.terrain
 local base=t.create{mesh=kaiju.params().mesh}
 assert(base.active==2 and t.inspect().layers[1].operations[1].tool=="convert")
 local src=t.inspect{detail="source",layer=1,index=1,limit=1}.detail
 local resized=t.patch{revision=base.revision,edits={
   {op="select",name="Base"},{op="update",index=1,scale={2,1,1}}
 }}
 assert(resized.triangles==src.mesh.triangles and t.inspect().layers[1].sources[1].source.vertices==base.vertices)
 assert(t.sample{vertex=1}.position[1]==src.vertices[1].position[1]*2)`})
	if _, err := h(t.Context(), "execute", req); err != nil {
		t.Fatal(err)
	}
}

func TestTerrainCaveExample(t *testing.T) {
	_, o := contentProject(t)
	script, err := os.ReadFile("../../../docs/examples/automation/mesh_terrain_cave.lua")
	if err != nil {
		t.Fatal(err)
	}
	// Save the private result in this test only, then replay the cutter from disk.
	run(t, Session("headless", o, Permissions{Save: true}).Handler(), "local d=(function()\n"+string(script)+"\nend)() kaiju.terrain.save{revision=d.revision}")
	s, err := mt.Open(o.Current.Files.Root, mt.DefaultPath("Sandstone"))
	if err != nil {
		t.Fatal(err)
	}
	// A 16 by 16 grid has 512 triangles. Refining all of it twice would give 8192.
	if faces := len(s.Mesh.Indices) / 3; faces <= 512 || faces >= 8192 {
		t.Fatalf("expected local refinement, got %d triangles", faces)
	}
	// The only open edges should be on the outer grid, never at the arch.
	edges := map[[2]uint32]int{}
	for i, a := range s.Mesh.Indices {
		b := s.Mesh.Indices[i-i%3+(i+1)%3]
		edges[[2]uint32{min(a, b), max(a, b)}]++
	}
	for edge, count := range edges {
		a, b := s.Mesh.Positions[edge[0]], s.Mesh.Positions[edge[1]]
		rim := a.X() == b.X() && matrix.Abs(a.X()) == 13 || a.Z() == b.Z() && matrix.Abs(a.Z()) == 10
		if count != 2 && !(rim && count == 1) {
			t.Errorf("cave seam from %v to %v shared by %d faces", a, b, count)
		}
	}
	tree, err := tinybvh.New(s.Mesh.Positions, s.Mesh.Indices, tinybvh.Options{})
	if err != nil {
		t.Fatal(err)
	}
	hit := func(x, y matrix.Float) bool {
		_, ok := tree.Intersect(tinybvh.Ray{Origin: matrix.Vec3{x, y, 10}, Direction: matrix.Vec3{0, 0, -1}, Limit: 20})
		return ok
	}
	if hit(0, 2) || !hit(-4, 2) || !hit(4, 2) || !hit(0, 5) {
		t.Fatal("expected an open passage beneath the ridge between two solid walls")
	}
}

func TestTerrainImageAndReplay(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	f := o.Current.Files
	if err := f.MkdirAll("Imports", 0755); err != nil {
		t.Fatal(err)
	}
	if err := f.WriteFile("Imports/hill.r16", []byte{0, 0, 255, 255, 0, 128, 0, 0}, 0600); err != nil {
		t.Fatal(err)
	}
	run(t, h, `local t=kaiju.terrain
 local d=t.create{name="Relief",empty=true}
 local edit={op="tool",tool="heightmap",image="Imports/hill.r16",r16Width=2,r16Height=2,size={32,8,32}}
 local r=t.patch{revision=d.revision,edits={edit}}
 assert(r.vertices==4 and r.triangles==2 and t.sample{vertex=2}.position[2]==8)
 assert(t.inspect().layers[1].operations[1].raster==nil)
 t.save{revision=r.revision}`)
	if err := f.WriteFile("Imports/hill.r16", make([]byte, 8), 0600); err != nil {
		t.Fatal(err)
	}
	run(t, h, `local t=kaiju.terrain
 local path=t.list()[1]
 assert(path=="database/terrain/Relief.terrain.json")
 local sample=t.sample{path=path,vertex=2}
 assert(sample.position[2]==8)
 local d=t.open{path=path}
 local a=t.patch{revision=d.revision,edits={{op="add",name="Raise"},{op="tool",tool="heightSculpt",radius=2,center=sample.position,strength=2}}}
 assert(t.sample{vertex=2}.position[2]==10)
 t.save{revision=a.revision}`)
	run(t, h, `local t=kaiju.terrain
 assert(t.sample{path=t.list()[1],vertex=2}.position[2]==10)`)
	for _, bad := range []string{`image="Imports/../Imports/hill.r16",r16Width=2,r16Height=2`, `image="Imports/hill.r16",r16Width=1,r16Height=2`, `image="Imports/hill.r16"`, `image="Imports/hill.r16",texture="bad"`, `image="database/project.json"`} {
		raw, _ := json.Marshal(Args{"script": `local t=kaiju.terrain
   local d=t.create{empty=true}
   t.patch{revision=d.revision,edits={{op="tool",tool="heightmap",` + bad + `}}}`})
		if _, err := h(t.Context(), "execute", raw); err == nil {
			t.Errorf("accepted invalid image %s", bad)
		}
	}
}

func TestTerrainFoliageAndLayers(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local t=kaiju.terrain
 local d=t.create{name="Grove",width=10,depth=10,rows=4,columns=4}
 d=t.patch{revision=d.revision,edits={
  {op="tool",tool="attribute",channel="slope",value=.25},
  {op="add",name="Lower"},
  {op="tool",tool="heightSculpt",radius=1,strength=-4},
  {op="layer",mask="slope",invertMask=true,blend="lower"},
  {op="merge"},
  {op="foliage",species={mesh="pine",density=0}},
  {op="editFoliage",index=1,edit={action="single",center={-3,0,3}}},
  {op="editFoliage",index=1,edit={action="single",center={3,0,3}}}
 }}
 assert(t.sample{vertex=13}.position[2]==-3)
 assert(t.inspect().layers[4].blend=="lower" and t.inspect().layers[4].invertMask)
 local ids=t.select_foliage{index=1,center={-3,0,3},radius=1}
 assert(#ids==1 and ids[1]==2^44)
 local moved=t.patch{revision=d.revision,edits={
  {op="ungroup"},{op="group"},
  {op="editFoliage",index=1,edit={action="move",center={-4,0,-4},candidates=ids}},
  {op="foliage",index=1,species={randomYaw=true}}
 }}
 assert(moved.placements==2)
 t.save{revision=moved.revision}`)
	run(t, h, `local t=kaiju.terrain
 local d=t.open{path=t.list()[1]}
 local ids=t.select_foliage{index=1,center={-4,0,-4},radius=.1}
 assert(#ids==1 and ids[1]==2^44)
 local pins=t.select_foliage{index=1,center={0,0,0},radius=10,lasso=true}
 assert(#pins==2)
 local r=t.patch{revision=d.revision,edits={
  {op="editFoliage",index=1,edit={action="erase",candidates=pins}}
 }}
 assert(r.placements==0)
 local filled=t.patch{revision=r.revision,edits={{op="editFoliage",index=1,edit={action="fill"}}}}
 assert(filled.placements>0)`)
}
