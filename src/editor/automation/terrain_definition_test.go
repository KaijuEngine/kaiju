package automation

import "testing"

func TestTerrainDefinitionAutomation(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local t=kaiju.terrain
	local d=t.create{name="Hill",columns=4,rows=4}
	d=t.patch{revision=d.revision,edits={
		{op="layer",priority=2},
		{op="tool",tool="heightSculpt",radius=4,strength=1,subpriority=-1},
		{op="settings",gridSize=3},
		{op="profile",name="Low",action="add"},
		{op="variant",action="map",name="Low",buildTarget="mobile"}
	}}
	assert(t.inspect().layers[2].operations[1].subpriority==-1)
	t.save_definition{revision=d.revision,name="Hills"}`)
	run(t, h, `local t=kaiju.terrain
	local d=t.create{name="Vale",columns=4,rows=4}
	t.patch{revision=d.revision,edits={
		{op="definition",action="bind",name="Hills"},
		{op="settings",gridSize=5},
		{op="variant",action="resolve",buildTarget="mobile"}
	}}
	local v=t.inspect()
	assert(v.definition=="Hills" and v.gridSize==3 and v.layers[2].priority==2)
	assert(v.variants[1].profile=="Low" and v.layers[2].operationCount==0)`)
}
