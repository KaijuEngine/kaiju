package automation

import (
	"testing"

	mt "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/matrix"
)

func TestTerrainArtistRoundTrip(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `local t=kaiju.terrain
 local d=t.create{name="Shelf",empty=true}
 d=t.patch{revision=d.revision,edits={
  {op="layer",name="Land"},
  {op="tool",tool="heightmap",label="Relief",size={8,2,8},raster={width=2,height=2,values={0,1,0,1}}},
  {op="tool",tool="convert",label="Shelf",source={positions={{10,0,0},{10,0,4},{14,0,0}},indices={0,1,2}}},
  {op="add",name="Surface"},
  {op="tool",tool="heightSculpt",label="Crest",radius=6,strength=1,brush={profile="linear",planeOrigin={0,0,0}}},
  {op="foliage",species={name="Aspen",mesh="plant",density=0}},
  {op="editFoliage",name="Aspen",edit={action="single",center={-2,1,2}}}
 }}
 t.save{revision=d.revision}`)

	// Exercise the workspace session's edit path between separate scripts.
	root := o.Current.Files.Root
	path := mt.DefaultPath("Shelf")
	artist, err := mt.Open(root, path)
	if err != nil {
		t.Fatal(err)
	}
	op := artist.Layer(1).Operations[0]
	op.Label = "East crest"
	op.Center = matrix.Vec3{2, 1, 0}
	op.Brush.PlaneOrigin = &matrix.Vec3{3, 1, 0}
	if err := artist.OperationAction(0, "update", op); err != nil {
		t.Fatal(err)
	}
	if err := artist.Save(root, path); err != nil {
		t.Fatal(err)
	}

	run(t, h, `local t=kaiju.terrain
 local d=t.open{path=t.list()[1]}
 assert(d.id~="" and d.layers[1].sources[1].raster.samples==4 and d.layers[1].sources[2].source.vertices==3)
 local op=t.inspect{detail="operation",index=1}.detail.operation
 assert(op.label=="East crest" and op.center[1]==2)
 local image=t.inspect{detail="raster",layer=1,index=1,offset=1,limit=2}.detail
 assert(image.total==4 and #image.values==2 and image.values[1]==1 and image.values[2]==0)
 local mesh=t.inspect{detail="source",layer=1,index=2,limit=1}.detail
 assert(#mesh.vertices==1 and mesh.vertices[1].position[1]==10 and mesh.triangles[1].corners[3]==3)
 local plant=t.inspect{detail="placements",index=1}.detail.placements[1]
 local pin=t.inspect{detail="pins",index=1}.detail.pins[1]
 assert(plant.species==1 and pin.candidate==plant.candidate and pin.face>=1)
 assert(t.select_foliage{name="Aspen",center=plant.position,radius=.1}[1]==pin.candidate)
 local r=t.patch{revision=d.revision,edits={
  {op="select",name="Land"},
  {op="update",targetLabel="Relief",size={8,4,8}},
  {op="update",targetLabel="Shelf",delta={1,0,0}},
  {op="select",name="Surface"},
  {op="update",targetLabel="East crest",strength=2,brush={connected=true}},
  {op="foliage",name="Aspen",species={offset=.25}},
  {op="settings",name="Coast",collision=true}
 }}
 local a=t.inspect()
 local after=a.layers[2].operations[1]
 assert(a.id==d.id and a.name=="Coast" and a.collision and after.center[1]==2 and after.strength==2)
 assert(after.brush.connected and after.brush.planeOrigin[1]==3 and after.brush.profile=="linear")
 assert(a.foliageCounts[1].pins==1 and a.foliageCounts[1].placements==1)
 assert(t.inspect{detail="surface",limit=1,offset=4}.detail.vertices[1].position[1]==11)
 local u=t.undo{revision=r.revision}
 assert(u.revision==d.revision)
 assert(t.redo{revision=u.revision}.revision==r.revision)
 t.save{revision=r.revision}`)
	final, err := mt.Open(root, path)
	if err != nil {
		t.Fatal(err)
	}
	if final.Doc.ID != artist.Doc.ID || final.Layer(0).Operations[0].Raster.Values[1] != 1 ||
		final.Layer(0).Operations[1].Source.Positions[0].X() != 10 || final.Doc.Foliage[0].Pins[0] != artist.Doc.Foliage[0].Pins[0] {
		t.Fatal("a partial edit replaced an immutable input or an artist-authored pin")
	}
}

func TestTerrainResetPins(t *testing.T) {
	_, h := testSession()
	run(t, h, `local t=kaiju.terrain
 local d=t.create{name="Grove",width=8,depth=8,columns=4,rows=4}
 local function patch(edits) d=t.patch{revision=d.revision,edits=edits} end
 local function pins() return t.inspect{detail="pins",index=1}.detail.pins end
 local function reset(ids)
   return {op="editFoliage",name="Aspen",edit={action="reset",candidates=ids}}
 end
 local modes=t.tools{tool="foliage"}.modes
 local available=false
 for _,mode in ipairs(modes) do if mode=="reset" then available=true end end
 assert(available)
 patch{{op="foliage",species={name="Aspen",mesh="tree",density=1}}}
 local count=d.placements
 local candidate=t.inspect{detail="placements",index=1,limit=1}.detail.placements[1].candidate
 patch{{op="editFoliage",index=1,edit={action="erase",candidates={candidate}}},
       {op="editFoliage",index=1,edit={action="single",center={1,0,1}}},
       {op="foliage",index=1,species={hidden=true}}}
 local excluded, manual = pins()[1],pins()[2]
 assert(d.placements==0 and excluded.hidden and not excluded.manual)
 assert(manual.manual and manual.attached and manual.position[1]==1)
 patch{{op="select",name="Base"},{op="hide"}}
 assert(not pins()[2].attached and pins()[2].position==nil)
 local prior=d.revision
 for _,edit in ipairs({reset(nil),reset({candidate,candidate}),reset({candidate,manual.candidate+1})}) do
    assert(not pcall(t.patch,{revision=prior,edits={edit}}))
    assert(#pins()==2 and t.inspect().revision==prior)
 end
 patch{reset({manual.candidate})}
 assert(#pins()==1 and pins()[1].candidate==candidate)
 d=t.undo{revision=d.revision}
 assert(d.revision==prior and #pins()==2)
 d=t.redo{revision=d.revision}
 patch{reset({candidate}),{op="hide"},{op="foliage",index=1,species={hidden=false}}}
 assert(#pins()==0 and d.placements==count)`)
}

func TestTerrainPatchGuards(t *testing.T) {
	_, h := testSession()
	run(t, h, `local t=kaiju.terrain
 local d=t.create{name="Guard",columns=4,rows=4}
 d=t.patch{revision=d.revision,edits={
  {op="tool",tool="heightSculpt",label="Peak",radius=5,strength=2},
  {op="group"},{op="layer",name="Parent",hidden=true,locked=true},
  {op="select",name="Sculpt"}
 }}
 local l=t.inspect().layers[3]
 assert(l.index==3 and l.parent==2 and not l.locked and l.effectiveLocked and l.effectiveHidden)
 local function reject(edits)
   assert(not pcall(t.patch,{revision=d.revision,edits=edits}))
   assert(t.inspect().revision==d.revision)
 end
 reject{{op="update",index=1,strength=9}}
 reject{{op="layer",locked=false}}
 reject{{op="operation",action="delete",targetLabel="Peak"}}
 reject{{op="select",name="Parent"},{op="delete"}}
 d=t.patch{revision=d.revision,edits={
   {op="select",name="Parent"},{op="lock"},{op="hide"},{op="select",name="Sculpt"}
 }}
 reject{{op="add",name="Sculpt"},{op="select",name="Sculpt"}}
 reject{{op="operation",index=1,action="duplicate"},{op="update",targetLabel="Peak",strength=9}}
 reject{{op="update",index=1,targetLabel="Peak",strength=0}}
 reject{{op="update",index=1,tool="offset",strength=1}}
 reject{{op="update",index=1,center={0,2}}}
 reject{{op="update",index=1,brush={planeOrigin={1,2,3,4}}}}
 reject{{op="update",index=1,clear={"bad"}}}
 reject{{op="foliage",species={name="F",mesh="pine",pins={{candidate=1}}}}}
 assert(not pcall(t.inspect,{detail="raster",index=1}))
 assert(not pcall(t.inspect,{detail="surface",limit=1025}))
 d=t.patch{revision=d.revision,edits={
   {op="update",index=1,strength=0,brush={planeOrigin={1,2,3},profile="linear"}},
   {op="update",index=1,clear={"brush.planeOrigin"}},
   {op="select",name="Base"},{op="update",index=1,segmentsX=8}
 }}
 assert(d.vertices==45)
 local b=t.inspect().layers[3].operations[1].brush
 assert(not b.planeOrigin and b.profile=="linear")`)
}
