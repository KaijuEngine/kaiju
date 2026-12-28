package automation

import (
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func TestTerrainPatchSettingsIsolation(t *testing.T) {
	slope := matrix.Float(22)
	original := mt.Operation{Tool: "heightSculpt", Label: "Crest", Hidden: true, Radius: 2,
		Points: []matrix.Vec3{{1, 2, 3}}, Brush: mt.BrushOptions{
			Profile: "linear", Slope: &slope, PlaneOrigin: &matrix.Vec3{2, 3, 4}, SphereCenter: &matrix.Vec3{4, 5, 6},
		}}
	fields := Args{"clear": []any{"brush.slope"}, "brush": Args{"planeOrigin": []any{4, 3, 2}}, "strength": -3}
	next, err := PatchTerrainOperation(nil, original, fields)
	if err != nil {
		t.Fatal(err)
	}
	if next.Label != "Crest" || !next.Hidden || next.Strength != -3 || next.Radius != 2 || next.Brush.Slope != nil ||
		*next.Brush.PlaneOrigin != (matrix.Vec3{4, 3, 2}) || next.Brush.Profile != "linear" {
		t.Fatalf("partial settings: %+v", next)
	}
	next.Points[0][0] = 20
	next.Brush.SphereCenter[0] = 20
	if fields["clear"] == nil || original.Points[0][0] != 1 || *original.Brush.PlaneOrigin != (matrix.Vec3{2, 3, 4}) || original.Brush.SphereCenter[0] != 4 || original.Brush.Slope == nil {
		t.Fatal("partial update mutated the input operation or request")
	}
}

func TestTerrainStackAutomation(t *testing.T) {
	_, h := testSession()
	run(t, h, `local t=kaiju.terrain
 local d=t.create{name="Ridge",width=8,depth=8,columns=4,rows=4}
 local function patch(edits) d=t.patch{revision=d.revision,edits=edits} end
 local function reject(edits)
    assert(not pcall(t.patch,{revision=d.revision,edits=edits}))
    assert(t.inspect().revision==d.revision)
 end
 patch{
    {op="tool",tool="heightSculpt",radius=8,strength=4,label="Hill"},
    {op="operation",targetLabel="Hill",action="duplicate"},
    {op="update",index=2,label="Valley",strength=-2},
    {op="operation",targetLabel="Valley",action="up"},
    {op="layer",blend="raise",opacity=.5},
    {op="settings",material="artist",collision=true}
 }
 local r=t.inspect()
 assert(r.layers[1].blend=="normal" and r.layers[2].operations[1].label=="Valley")
 assert(t.sample{vertex=13}.position[2]==1)
 reject{{op="remove",targetLabel="Hill",action="hide"}}
 reject{{op="layer"}}
 reject{{op="settings"}}
 reject{{op="layer",blend="invalid"}}
 reject{{op="settings",name=" "}}
 patch{
    {op="operation",targetLabel="Valley",action="down"},
    {op="operation",targetLabel="Hill",action="hide"},
    {op="layer",blend="lower"},
    {op="group"},{op="layer",name="Mountains",opacity=0,locked=true},
    {op="select",name="Sculpt"}
 }
 local path=t.inspect{detail="operation",index=2}.detail
 assert(path.layer==3 and path.effectiveLocked and path.effectiveHidden)
 assert(not path.operation.hidden and t.sample{vertex=13}.position[2]==0)
 reject{{op="select",name="Base"},{op="down"}}
 local locked=d
 patch{
    {op="select",index=2},{op="layer",locked=false},{op="layer",opacity=1},
    {op="ungroup"},{op="update",targetLabel="Valley",strength=-4},
    {op="settings",name="Hillscape"}
 }
 assert(d.active==2 and t.sample{vertex=13}.position[2]==-2)
 assert(t.inspect().collision and t.inspect().material=="artist")
 local after=d
 d=t.undo{revision=d.revision}
 assert(d.active==3 and d.revision==locked.revision and t.inspect().name=="Ridge")
 assert(not pcall(t.redo,{revision=after.revision}))
 d=t.redo{revision=d.revision}
 assert(d.revision==after.revision and d.active==2)
 patch{{op="remove",targetLabel="Hill"},{op="replace",targetLabel="Valley",tool="heightSculpt",radius=1,strength=-6}}
 assert(t.inspect().layers[2].operationCount==1 and t.sample{vertex=13}.position[2]==-3)`)
}
