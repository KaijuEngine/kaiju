local p=kaiju.params()
local map="Content/Terrain.sprite"
if p.op=="sheet" then
    return kaiju.sprite.save{texture="Content/Terrain.png",path=map,pixelsPerUnit=16,
        regions={{id="block",name="Block",source={0,0,16,16},size={16,16},pivot={8,8},trim={0,0}}},
        tiles={{id="stone",name="Stone",region="block",pivot={8,8},collision="solid"}}}
elseif p.op=="input" then
    local m=kaiju.input.current()
    assert(#m.actions==0)
    return kaiju.input.save{revision=m.revision,actions={
        {name="right",bindings={{key="Right"}}},{name="jump",bindings={{key="Space"}}}}}
end
local m=kaiju.stage
local s=m.current()
s:create("camera",{name="Frame",position=vec3(0,0,12),fields={Type=1,IsMainCamera=true,Width=16,Height=9}})
local platform=p.scene=="Platformer"
local sky=s:create("sprite",{name="Harbor",position=vec3(0,0,-2),fields={
    Texture=kaiju.assets.get("Content/Harbor.png").id,Size={16,9},SortingLayer=-3}})
local person=kaiju.assets.get("Content/Traveler.png").id
if platform then
    local grid=s:create("grid",{name="Map",fields={CellSize={1,1},Origin={-.5,-.5}}})
    s:create("tileLayer",{name="Ground",parent=grid.id,fields={Tileset=map,SortingLayer=-2},components={tileCollider={}}})
    assert(m.paint_tiles{id="Ground",tool="rectangle",from={x=-10,y=-4},to={x=10,y=-3},tile="stone"}.changed==42)
    s:create("shape2d",{name="Sensor",position=vec3(1.25,-1.75,0),fields={Size={1,1}},
        components={body2d={Trigger=true,Layer=2,Mask=1}}})
    s:create("sprite",{name="Hero",position=vec3(-1.5,-1.75,0),fields={Texture=person,Size={1,1.5}},
        components={shape2d={Size={.8,1.5}},body2d={Kind="dynamic",Friction=0},["test-runner"]={jump=6,speed=4}}})
else
    sky.components={shape2d={Kind="circle",Radius=3}}
    local hero=s:create("sprite",{name="Hero",rotation=vec3(0,0,8),scale=vec3(1.1,.95,1),
        fields={Texture=person,Size={4,6},FlipX=true}})
    local trace=m.trace_shape{id="Hero",tolerance=2}
    assert(trace.islands>=1 and #trace.fields.Points>4)
    trace.fields.Priority=7
    hero.components={shape2d=trace.fields,["test-hotspot"]={shift=4}}
    local hit=m.query2d{point={0,0}}
    assert(hit.count==2 and hit.hits[1].id==hero.id)
    assert(m.query2d{from={-5,0},to={5,0}}.count==2)
end
s:save(p.scene)
