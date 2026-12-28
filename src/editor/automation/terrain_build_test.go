package automation

import "testing"

func TestTerrainBuildStackHeadless(t *testing.T) {
	_, h := testSession()
	run(t, h, `local t=kaiju.terrain
	local d=t.create{name="Ridge",width=8,depth=8,columns=4,rows=4}
	d=t.patch{revision=d.revision,edits={
		{op="tool",tool="heightSculpt",label="Hill",radius=10,strength=3},
		{op="tool",tool="heightSculpt",label="Valley",radius=10,strength=-1},
		{op="settings",sectionTriangleLimit=12},
		{op="add",name="Extra"},{op="layer",locked=true},{op="select",index=2}
	}}
	local p=t.inspect{detail="build",index=1}.detail
	assert(p.build.changedFaces>0 and p.vertices[13].position[2]==3)
	assert(t.inspect{detail="without",index=1}.detail.vertices[13].position[2]==-1)
	local rows=t.inspect{detail="profile",min={0,2.8,0},max={0,3,0},limit=1,offset=1}.detail
	assert(rows.total==2 and #rows.rows==1 and rows.rows[1].operation==2 and rows.rows[1].layer==2)
	assert(t.inspect{detail="profile",min={20,0,0},max={21,1,2}}.detail.total==0)
	assert(not pcall(t.inspect,{detail="profile",min={0,0},max={1,1,1}}))
	assert(t.inspect().revision==d.revision and t.inspect().sectionTriangleLimit==12)
	local move={op="operation",action="move",targetLabel="Hill",destination=3,rank=1}
	assert(not pcall(t.patch,{revision=d.revision,edits={move}}))
	d=t.patch{revision=d.revision,edits={{op="select",index=3},{op="lock"},{op="select",index=2},move}}
	local state=t.inspect()
	assert(state.active==3 and state.layers[3].operations[1].label=="Hill" and state.layers[2].operations[1].label=="Valley")
	t.undo{revision=d.revision}
	assert(t.inspect().active==2 and #t.inspect().layers[2].operations==2)`)
}
