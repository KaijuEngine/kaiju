package mesh_terrain_workspace

import (
	terrain "kaijuengine.com/editor/mesh_terrain"
	"testing"
)

func TestInspectorRasterRGBA(t *testing.T) {
	w, click, submit := inspectorControls(t)
	h := inspectorMCP(w)
	inspectorRun(t, h, `local d=t.current()
 local image={width=1,height=1,values={.5},colors={{0,.25,1,.5}}}
 local r=t.patch{revision=d.revision,edits={
 {op="tool",tool="rectangle",size={2,1,2},segments=1},
 {op="tool",tool="texture",radius=4,strength=1,raster=image,textureComponent="green",alphaCoverage=true,outputs={{channel="Grass",source="blue"}}},
 {op="tool",tool="texture",radius=4,strength=1,raster=image,textureComponent="green",alphaCoverage=true,outputs={{channel="Snow",source="red"}}}
 }}
 assert(t.sample{vertex=1}.position[2]==.25 and t.sample{vertex=1}.weights.Grass==.5)
 t.apply{revision=r.revision}`)
	click("loadOperation")
	w.selectRaster(1)
	if got := w.el("rasterColor").UI.ToInput().Text(); got != "0 0.25 1 0.5" {
		t.Fatal(got)
	}
	click("tryUpdate")
	submit("rasterColor", "0.25 0.5 0.75 1")
	w.el("opTextureComponent").UI.ToSelect().PickOptionByLabel("blue")
	inspectorRun(t, h, `local i=t.inspector{detail="raster"}
 assert(i.detail.values[1]==.5 and i.detail.colors[1][1]==.25)
 assert(t.current{detail="raster",index=3}.detail.colors[1][1]==0)`)
	click("updateOperation")
	if w.session.Mesh.Positions[0].Y() != .875 || w.session.Mesh.Weights["Snow"][0] != .25 {
		t.Fatal(w.session.Mesh)
	}
	inspectorRun(t, h, `local d=t.current()
 local r=t.patch{revision=d.revision,edits={{op="update",index=3,inputEdits={{kind="sample",index=1,color={.75,.25,.5,.5}}}}}}
 assert(t.sample{vertex=1}.position[2]==.375)
 t.apply{revision=r.revision}`)
	click("save")
	s, err := terrain.Open(w.ed.ProjectFileSystem().Root, w.session.Path)
	if err != nil {
		t.Fatal(err)
	}
	ops := s.Layer(0).Operations
	if ops[1].Raster.Colors[0][0] != 0 || ops[2].Raster.Colors[0][0] != .75 || ops[2].TextureComponent != "blue" {
		t.Fatal("color ownership lost")
	}
}
