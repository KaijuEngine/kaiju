package mesh_terrain_workspace

import "testing"

func TestTerrainFoliageRepairHandoff(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	inspectorRun(t, h, `local d=t.current()
	local r=t.patch{revision=d.revision,edits={
		{op="tool",tool="rectangle",size={8,1,8},segments=4},
		{op="foliage",species={name="Pine",mesh="tree",density=0,eraseDensity=.5,reapplyDensity=true,densityAdjustmentFactor=1.5}},
		{op="editFoliage",index=1,edit={action="single",center={1,0,1}}}
	}}
	local ids=t.select_foliage{index=1,all=true}
	local function edit(action)
		r=t.patch{revision=r.revision,edits={{op="editFoliage",index=1,edit=action}}}
	end
	edit{action="transform",offset={0,2,0},candidates=ids}
	local invalid=t.select_foliage{index=1,invalid=true}
	assert(#invalid==1 and invalid[1]==ids[1])
	assert(not pcall(t.select_foliage,{index=1,invalid=true,all=true}))
	edit{action="snap",candidates=invalid}
	assert(#t.select_foliage{index=1,invalid=true}==0)
	edit{action="transform",offset={0,2,0},candidates=ids}
	t.apply{revision=r.revision}`)
	click("tabFoliage")
	submit("plantEraseDensity", ".25")
	if w.session.Doc.Foliage[0].EraseDensity != .25 || w.session.Doc.Foliage[0].DensityAdjustmentFactor != 1.5 {
		t.Fatal("density controls failed")
	}
	click("pinInvalid")
	if len(w.plants.selected) != 1 {
		t.Fatal("invalid selection failed")
	}
	click("pinSnap")
	if len(w.session.InvalidFoliageCandidates(0)) != 0 || w.session.Placements[0].Position.Y() != 0 {
		t.Fatal("snap failed")
	}
	w.Undo()
	if w.session.Placements[0].Position.Y() != 2 {
		t.Fatal("snap undo failed")
	}
}
