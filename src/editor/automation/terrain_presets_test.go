package automation

import "testing"

func TestSharedTerrainPalette(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local t=kaiju.terrain
 local s=t.create{name="Palette",empty=true}
 local d=t.patch{revision=s.revision,edits={
 {op="tool",tool="heightmap",size={8,2,8},raster={width=2,height=2,values={1,0,.5,1}}},
 {op="preset",action="add",index=1,name="Hill"},
 {op="preset",action="add",name="Smooth mound",tool="offset",settings={strength=2}},
 {op="preset",preset="Smooth mound",action="up"},
 {op="preset",preset="Smooth mound",action="apply",settings={strength=3}}
 }}
 assert(t.inspect().presets[1].name=="Smooth mound" and t.inspect().layers[1].operations[2].strength==3)
 assert(t.inspect{detail="operation",preset="Smooth mound"}.detail.operation.strength==2)
 assert(not pcall(t.patch,{revision=d.revision,edits={{op="preset",action="delete",preset="Hill"},{op="preset",action="add",name="SMOOTH MOUND",index=1}}}))
 assert(t.inspect().revision==d.revision and #t.inspect().presets==2)
 t.save{revision=d.revision}`)
	run(t, h, `local t=kaiju.terrain
 local d=t.open{path="database/terrain/Palette.terrain.json"}
 assert(t.inspect{detail="raster",preset="Hill"}.detail.values[3]==.5)
 local u=t.patch{revision=d.revision,edits={{op="preset",preset="Hill",action="update",name="High",settings={inputEdits={{kind="sample",index=3,value=.75}}}}}}
 assert(t.inspect{detail="raster",preset="High"}.detail.values[3]==.75)
 assert(t.inspect{detail="raster",index=1}.detail.values[3]==.5)
 assert(t.undo{revision=u.revision}.revision==d.revision)
 local a=t.patch{revision=d.revision,edits={
  {op="tool",tool="offset",radius=2,strength=.2,inputPreset="Hill"},
  {op="update",index=2,inputPreset="Hill",inputEdits={{kind="sample",index=3,value=.75}}}
 }}
 assert(t.inspect{detail="raster",index=2}.detail.values[3]==.75)
 assert(t.inspect{detail="raster",index=3}.detail.values[3]==.5)
 assert(not pcall(t.patch,{revision=a.revision,edits={{op="update",index=3,inputPreset="Smooth mound"}}}))`)
}
