local p,m=kaiju.params(),kaiju.material
local paint="Content/NocturnePaint.material"
local function cook(d,edits,path)
    local patch=m.patch{revision=d.revision,edits=edits}
    assert(m.validate{}.valid)
    m.save{revision=patch.revision,path=path}
end
if p.action=="paint" then
    cook(m.open{preset="pbr"},{
        {op="settings",settings={name="Nocturne paint",shadows=true}},
        {op="set",id="ormMap",asset="square.png"},
        {op="set",id="roughness",value=.76},
        {op="set",id="metallic",value=0}
    },paint)
    return
end
if p.action=="convert" then
    local d=m.open{path=p.path}
    assert(d.id==p.id)
    cook(d,{{op="settings",settings={name="Nocturne props"}}})
    return
end
local s=kaiju.stage.current()
local changed=p.changed
local stroke,roughness,offset,key=1.25,.76,-2.5,"Space"
if changed then stroke,roughness,offset,key=.35,.38,-2.25,"M" end
if p.action=="material" then
    cook(m.open{path=paint},{{op="set",id="roughness",value=roughness}})
    return
elseif p.action=="input" then
    local map=kaiju.input.current()
    assert(map.actions[1].name=="manual")
    map.actions[1].bindings[1].key=key
    assert(kaiju.input.validate{actions=map.actions}.valid)
    kaiju.input.save{actions=map.actions,revision=map.revision}
    return
elseif p.action=="stage" then
    s:get("Track lamp").components={["gallery-lamp"]={stroke=stroke}}
    s:get("03 Plinth").position={offset,0,-1.4}
    s:save()
    return
end

local kit=kaiju.assets.get("Nocturne.glb")
local function finish(path)
    local d=m.open{path=path}
    assert(d.source.shadows and d.source.pbr)
    local painted=false
    for _,node in ipairs(d.source.document.nodes) do
        if node.op=="vertex_color" then painted=true end
    end
    assert(painted,"missing vertex paint")
    return d
end
local room,props=finish(paint),finish(p.path)
assert(room.id~=props.id)
assert(#p.parts==14)
for i,part in ipairs(p.parts) do
    local address=kit.id.."#mesh="..part.key
    local id=i<=2 and room.id or props.id
    if p.action=="create" then
        s:create("mesh",{name=part.name,mesh=address,material=id,position=part.position})
    end
    local e=s:get(part.name):describe()
    assert(e.material==id and e.mesh==address,part.name)
    for axis,value in ipairs(part.position) do
        if i==3 and axis==1 then value=offset end
        assert(math.abs(e.position[axis]-value)<.0001,part.name)
    end
end
if p.action=="create" then
    local lamp=s:create("light",{name="Track lamp",position={-.8,2.3,1.1},
        fields={Type=1,Intensity=16,Constant=1,Linear=.05,Quadratic=.45,
            Ambient={0,0,0},Diffuse={1,.875,.75},Specular={1,.875,.75},CastsShadows=true}})
    lamp.components={["gallery-lamp"]={stroke=stroke,period=360}}
    local camera=s:create("camera",{name="Visitor",position={0,1.65,4.9},rotation={p.pitch,0,0},
        fields={IsMainCamera=true,FOV=55,NearPlane=.05,FarPlane=40}})
    camera.components={["gallery-camera"]={travel=.8,turn=155,period=360,walkSpeed=2.5}}
    s:save("Nocturne")
    return s:summary()
end
assert(p.action=="check")
local lamp=s:get("Track lamp"):describe().components["gallery-lamp"]
assert(math.abs(lamp.stroke-stroke)<.0001 and lamp.period==360)
local found=false
for _,param in ipairs(room.source.document.parameters) do
    if param.id=="roughness" then found=math.abs(param.default[1]-roughness)<.0001 end
end
assert(found and kaiju.input.current().actions[1].bindings[1].key==key)
local check=kaiju.project.validate()
assert(check.valid and check.entities==16 and check.materials==2 and check.editableMaterials==2)
return {placements=#p.parts,stroke=stroke,offset=offset,roughness=roughness,key=key,validation=check}
