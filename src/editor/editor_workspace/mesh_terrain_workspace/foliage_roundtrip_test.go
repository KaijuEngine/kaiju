package mesh_terrain_workspace

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kaijuengine.com/editor/automation"
	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
)

func TestTerrainFoliagePlacementReadout(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	inspectorRun(t, h, `local d=t.current()
 local fields=t.tools{tool="foliage"}.fields
 assert(fields.radius.type=="number" and fields.radius.default==5 and fields.strength.default==1)
 local r=t.patch{revision=d.revision,edits={
  {op="tool",tool="rectangle",size={8,1,8},segments=4},
  {op="foliage",species={name="Tall",mesh="tree",density=.5}},
  {op="foliage",species={name="Low",mesh="shrub",density=.5,seed=9,offset=.25,randomYaw=true,minScale=.8,maxScale=1.4}}
 }}
 t.apply{revision=r.revision}`)
	click("tabFoliage")
	w.el("species").UI.ToSelect().PickOption(1)
	submit("placementIndex", "5")
	click("placementNext")
	if w.el("placementIndex").UI.ToInput().Text() != "6" {
		t.Fatal("next did not change the placement index")
	}
	click("placementPrev")
	click("placementSelect")
	rows := w.speciesPlacements(1)
	p := rows[4]
	info := w.el("placementInfo").InnerLabel().Text()
	for _, field := range []string{"Species 2", strconv.FormatUint(p.Candidate, 10), fieldText(reflect.ValueOf(p.Position)), fieldText(reflect.ValueOf(p.Rotation)), fieldText(reflect.ValueOf(p.Scale))} {
		if !strings.Contains(info, field) {
			t.Fatalf("missing %s in %s", field, info)
		}
	}
	inspectorRun(t, h, `local s=t.inspector()
 local page=t.current{detail="placements",index=s.species,offset=s.placement-1,limit=1}.detail
 assert(s.species==2 and s.placement==5 and page.total==32)
 assert(page.placements[1].candidate==s.candidates[1] and page.placements[1].position[2]==.25)
 t.set_tool{revision=s.revision,tool="foliage",species=2,placement=7,foliageMode="move"}`)
	id := rows[6].Candidate
	if w.el("placementIndex").UI.ToInput().Text() != "7" || !w.plants.selected[id] {
		t.Fatal("script selected the wrong species or plant")
	}
	state := w.TerrainInspector()
	missing := 33
	if w.SetTerrainTool(automation.TerrainToolInput{Revision: state["revision"].(string), Placement: &missing}) == nil || !w.plants.selected[id] {
		t.Fatal("invalid placement changed the selection")
	}
	w.view.foliageInput(terrainHit{point: matrix.Vec3{1, 0, 1}, normal: matrix.Vec3Up()}, true, false, false)
	if w.el("placementIndex").UI.ToInput().Text() != "1" || w.speciesPlacements(1)[0].Candidate != id {
		t.Fatal("readout lost the selected candidate when the moved plant became a pin")
	}
	inspectorRun(t, h, `local s=t.inspector()
 local p=t.current{detail="placements",index=2,limit=1}.detail.placements[1]
 assert(s.placement==1 and s.candidates[1]==p.candidate)
 assert(math.abs(p.position[1]-1)<.00001 and math.abs(p.position[3]-1)<.00001)`)
}

func TestTerrainFoliageInspectorSelection(t *testing.T) {
	w, _, submit := inspectorControls(t)
	h := inspectorMCP(w)
	inspectorRun(t, h, `local d=t.current()
 local r=t.patch{revision=d.revision,edits={
  {op="tool",tool="rectangle",size={12,1,12},segments=6},
  {op="foliage",species={name="Fir",mesh="fir",hidden=true}},
  {op="foliage",species={name="Oak",mesh="oak",seed=17}},
  {op="editFoliage",index=2,edit={action="single",center={-2,0,1}}},
  {op="editFoliage",index=2,edit={action="single",center={3,0,-1}}}
 }}
 t.apply{revision=r.revision}`)
	state := w.TerrainInspector()
	initial := state["documentRevision"]
	two := 2
	for _, mode := range terrain.FoliageModes() {
		in := automation.TerrainToolInput{Revision: state["revision"].(string), Tool: "foliage", Species: &two, Pin: &two, FoliageMode: mode, Settings: automation.Args{"radius": 2.5, "strength": .75}}
		if err := w.SetTerrainTool(in); err != nil {
			t.Fatalf("select %s: %v", mode, err)
		}
		state = w.TerrainInspector()
		if state["species"] != 2 || state["pin"] != 2 || state["foliageMode"] != mode || state["documentRevision"] != initial ||
			w.el("foliageMode").UI.ToSelect().Value() != mode || w.el("plantName").UI.ToInput().Text() != "Oak" ||
			w.el("pinIndex").UI.ToInput().Text() != "2" || w.el("pin0").UI.ToInput().Text() != "3" ||
			w.el("opRadius").UI.ToInput().Text() != "2.5" || w.el("opStrength").UI.ToInput().Text() != "0.75" {
			t.Fatalf("foliage inspector selection disagrees with %s controls: %v", mode, state)
		}
		settings := state["speciesSettings"].(automation.Args)
		if len(settings) != len(terrain.SpeciesFields())+2 || settings["seed"] != 17 || settings["hidden"] != false || settings["mesh"] != "oak" || settings["density"] != matrix.Float(0) {
			t.Fatalf("missing species settings %v", settings)
		}
	}
	plants := w.session.Placements
	first, last := plants[0].Candidate, plants[1].Candidate
	set := func(revision any, ids ...uint64) error {
		return w.SetTerrainTool(automation.TerrainToolInput{Revision: revision.(string), Tool: "foliage", FoliageMode: "move", Species: &two, Pin: &two, Candidates: ids})
	}
	if err := set(state["revision"], last, first); err != nil {
		t.Fatal(err)
	}
	selected := w.TerrainInspector()
	if !reflect.DeepEqual(selected["candidates"], []uint64{first, last}) || selected["foliageMode"] != "move" {
		t.Fatal(selected)
	}
	if set(state["revision"], first) == nil || set(selected["revision"], last+1) == nil || set(selected["revision"], first, first) == nil {
		t.Fatal("accepted stale revision, unknown or duplicate candidate")
	}
	if w.TerrainInspector()["revision"] != selected["revision"] {
		t.Fatal("invalid selection mutated the inspector")
	}
	submit("plantSeed", "37")
	updated := w.TerrainInspector()
	if len(updated["candidates"].([]uint64)) != 0 || updated["speciesSettings"].(automation.Args)["seed"] != 37 {
		t.Fatal("editing the seed left a stale selection")
	}
	inspectorRun(t, h, `local s=t.inspector()
 local pins=t.current{detail="pins",index=2}.detail.pins
 assert(s.speciesSettings.seed==37 and s.speciesSettings.hidden==false and s.speciesSettings.density==0)
 t.set_tool{revision=s.revision,tool="foliage",species=2,pin=1,foliageMode="move",
            candidates={pins[1].candidate},settings={radius=3,strength=.25}}`)
	if w.el("pin0").UI.ToInput().Text() != "-2" || !w.plants.selected[first] || len(w.plants.selected) != 1 {
		t.Fatal("Lua selection did not reach the pin inspector")
	}
	w.el("foliageMode").UI.ToSelect().PickOptionByLabel("Select")
	inspectorRun(t, h, `local s=t.inspector()
 assert(s.species==2 and s.pin==1 and s.foliageMode=="select" and s.settings.radius==3)
 assert(#s.candidates==1 and s.candidates[1]==2^44)`)
}

// Populate all the artist controls from Lua, then send the changed controls,
// duplicate and individual overrides back through the real script binding.
func TestTerrainFoliageSpeciesHandoff(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	inspectorRun(t, h, `local d=t.current()
 local f=t.tools{tool="foliage"}
 assert(f.duplicateTemplate.op=="duplicateFoliage")
 local r=t.patch{revision=d.revision,edits={
  {op="tool",tool="rectangle",size={8,1,8},segments=8},
  {op="tool",tool="attribute",channel="Forest",value=1},
  {op="tool",tool="attribute",channel="Valley",value=.75},
  {op="foliage",species={name="Oak",mesh="tree",material="bark",density=.75,spacing=.5,
   mask="Forest",minSlope=0,maxSlope=60,minHeight=-1,maxHeight=2,minScale=.75,maxScale=1.5,
   offset=.125,seed=-49,randomYaw=true,alignNormal=true}},
  {op="editFoliage",name="Oak",edit={action="single",center={2,0,1}}}
 }}
 assert(r.placements>1)
 t.apply{revision=r.revision}`)
	click("tabFoliage")
	check := func() {
		t.Helper()
		f := &w.session.Doc.Foliage[w.species]
		for _, field := range terrain.SpeciesFields() {
			control := w.el(field.ID).UI
			want := fieldText(fieldValue(f, field.ID))
			var got string
			if field.Kind == "check" {
				got = strconv.FormatBool(control.ToCheckbox().IsChecked())
			} else {
				got = control.ToInput().Text()
			}
			if got != want {
				t.Fatalf("%s shows %q, expected %q", field.ID, got, want)
			}
		}
		if w.el("plantMesh").InnerLabel().Text() != f.Mesh || w.el("plantMaterial").InnerLabel().Text() != f.Material {
			t.Fatal("foliage asset IDs missing from inspector")
		}
	}
	check()
	click("speciesCopy")
	if len(w.session.Doc.Foliage) != 2 || w.species != 1 {
		t.Fatal("copy did not select a second species")
	}
	check()
	click("plantMaterialClear")
	click("pinReset")
	submit("plantName", "Pine")
	submit("plantMask", "Valley")
	submit("plantDensity", "0.5")
	submit("plantSpacing", "0.75")
	distributed := w.session.Placements
	if distributed[len(distributed)-1].Species != 1 {
		t.Fatal("copy did not scatter on the masked terrain")
	}
	submit("plantMinHeight", "1")
	if p := w.session.Placements; p[len(p)-1].Species == 1 {
		t.Fatal("min height did not exclude ground level")
	}
	submit("plantMinHeight", "-2")
	if p := w.session.Placements; !reflect.DeepEqual(p, distributed) {
		t.Fatal("restoring height limits changed the seeded scatter")
	}
	submit("plantMinSlope", "5")
	if p := w.session.Placements; p[len(p)-1].Species == 1 {
		t.Fatal("min slope did not exclude the flat surface")
	}
	submit("plantMaxSlope", "55")
	submit("plantMaxHeight", "3")
	submit("plantMinScale", "0.5")
	submit("plantMaxScale", "1.25")
	submit("plantOffset", "-0.25")
	submit("plantSeed", "213")
	for _, id := range []string{"plantRandomYaw", "plantAlignNormal", "plantHidden"} {
		c := w.el(id).UI
		c.ToCheckbox().SetCheckedWithoutEvent(!c.ToCheckbox().IsChecked())
		c.ExecuteEvent(ui.EventTypeChange)
	}
	inspectorRun(t, h, `local d=t.current()
 local a,b=d.foliage[1],d.foliage[2]
 assert(a.name=="Oak" and a.seed==-49 and a.material=="bark" and a.mask=="Forest")
 assert(d.foliageCounts[1].pins==1 and d.foliageCounts[2].pins==0)
 assert(b.name=="Pine" and b.mesh=="tree" and not b.material and b.mask=="Valley")
 assert(b.density==.5 and b.spacing==.75 and b.minSlope==5 and b.maxSlope==55)
 assert(b.minHeight==-2 and b.maxHeight==3 and b.minScale==.5 and b.maxScale==1.25)
 assert(b.offset==-.25 and b.seed==213 and not b.randomYaw and not b.alignNormal and b.hidden)
 local r=t.patch{revision=d.revision,edits={
  {op="duplicateFoliage",name="Oak"},
  {op="removeFoliage",name="Pine"},
  {op="foliage",name="Oak copy",species={mesh="tree2",material="leaves",hidden=true}},
 }}
 local c=t.inspect()
 assert(c.foliage[2].seed==-48 and c.foliageCounts[2].pins==1)
 assert(c.foliageCounts[2].placements==0)
 t.apply{revision=r.revision}`)
	click("tabFoliage")
	w.el("species").UI.ToSelect().PickOption(1)
	check()
	if err := w.Save(); err != nil {
		t.Fatal(err)
	}
	saved, err := terrain.Open(w.ed.ProjectFileSystem().Root, w.session.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(saved.Doc.Foliage, w.session.Doc.Foliage) {
		t.Fatal("saved foliage lost controls or pins")
	}
	w.replace(saved)
	click("tabFoliage")
	w.el("species").UI.ToSelect().PickOption(1)
	click("speciesDelete")
	inspectorRun(t, h, `local d=t.current()
 assert(#d.foliage==1 and d.foliage[1].name=="Oak" and d.foliageCounts[1].pins==1)`)
}

func TestTerrainFoliageBrushHandoff(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	inspectorRun(t, h, `local d=t.current()
 local r=t.patch{revision=d.revision,edits={
   {op="tool",tool="rectangle",size={8,1,8},segments=8},
   {op="foliage",species={name="Shrub",mesh="shrub",density=0}},
   {op="editFoliage",index=1,edit={action="paint",center={0,0,0},radius=2,strength=1}}
 }}
 assert(t.sample{vertex=41}.weights.Foliage1==1)
 t.apply{revision=r.revision}`)
	click("tabFoliage")
	submit("opRadius", "2")
	submit("opStrength", "1")
	if w.el("plantMask").UI.ToInput().Text() != "Foliage1" {
		t.Fatal("paint mask did not reach the inspector")
	}
	mode := func(label string) {
		t.Helper()
		w.el("foliageMode").UI.ToSelect().PickOptionByLabel(label)
	}
	dab := func(label string, at matrix.Vec3, ctrl bool) {
		t.Helper()
		mode(label)
		w.view.foliageInput(terrainHit{point: at, normal: matrix.Vec3Up()}, true, false, ctrl)
		w.view.endFoliageStroke(false)
	}
	center := matrix.Vec3Zero()
	dab("Paint", center, true)
	inspectorRun(t, h, `local d=t.current()
 assert(t.sample{vertex=41}.weights.Foliage1==0 and d.foliage[1].density==1)`)
	dab("Fill", center, false)
	n := len(w.session.Placements)
	if n < 2 {
		t.Fatal("fill did not scatter plants")
	}
	point := w.session.Placements[0]
	dab("Lasso", point.Position, false)
	if len(w.plants.selected) < 2 {
		t.Fatal("lasso missed neighboring plants")
	}
	mode("Deselect")
	if len(w.plants.selected) != 0 {
		t.Fatal("selection not cleared")
	}
	dab("Select", point.Position, false)
	if len(w.plants.selected) != 1 || !w.plants.selected[point.Candidate] {
		t.Fatal("single selection missed plant")
	}
	dab("Move", center, false)
	inspectorRun(t, h, `local d=t.current()
 local pin=t.inspect{detail="pins",index=1}.detail.pins[1]
 assert(pin.attached and not pin.hidden and not pin.manual and pin.position[1]==0)
 assert(t.select_foliage{index=1,center={0,0,0},radius=.01}[1]==pin.candidate)`)
	dab("Erase", center, false)
	if len(w.session.Placements) != n-1 {
		t.Fatal("selected plant was not excluded")
	}
	dab("Reapply", center, false)
	if len(w.session.Placements) != n || len(w.session.Doc.Foliage[0].Pins) != 0 {
		t.Fatal("reapply did not restore scatter")
	}
	dab("Single", center, false)
	inspectorRun(t, h, `local d=t.current()
 local pin=t.inspect{detail="pins",index=1}.detail.pins[1]
 assert(pin.manual and pin.position[1]==0)
 local r=t.patch{revision=d.revision,edits={
  {op="editFoliage",index=1,edit={action="move",candidates={pin.candidate},center={2,0,2}}},
  {op="editFoliage",index=1,edit={action="paint",center={0,0,0},radius=2,strength=-1}}
 }}
 t.apply{revision=r.revision}`)
	click("tabFoliage")
	if w.el("pin0").UI.ToInput().Text() != "2" || w.session.Mesh.Weights["Foliage1"][40] != 0 {
		t.Fatal("scripted pin or inverse paint missed the workspace")
	}
	click("undo")
	if len(w.session.Placements) != n+1 || w.session.Mesh.Weights["Foliage1"][40] != 1 {
		t.Fatal("undo did not restore both foliage changes")
	}
}
