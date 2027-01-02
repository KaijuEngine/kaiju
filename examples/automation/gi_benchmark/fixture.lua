-- Use setup.ps1 to build an isolated project. Each write is one authoring operation.
local p, m = kaiju.params(), kaiju.material
local stone = "Content/Plaster.material"
local cutout = "Content/Canopy.material"
local hills = "Content/Terrains/Banks.terrain"
if p.step=="terrain" then
    local t=kaiju.terrain
    local d=t.create{name="Banks",width=28,depth=24,columns=28,rows=24}
    local edits={{op="settings",material=m.open{path=stone}.id},
        {op="tool",tool="vertexPaint",label="Moss",mode="fill",strength=1,color={.26,.43,.18,1}}}
    for _,side in ipairs({-1,1}) do
        for i=1,3 do
            edits[#edits+1]={op="tool",tool="heightSculpt",label="Slope "..side.." "..i,
                center={side*9,0,i*6-12},radius=6,strength=.7+i*.6,falloff=1,brush={profile="linear"}}
        end
    end
    d=t.patch{revision=d.revision,edits=edits}
    return t.save{path=hills,revision=d.revision}
end
if p.step=="compile" then
    local t=kaiju.terrain
    return t.compile{revision=t.open{path=hills}.revision}
end
if p.step=="import" then
    local a={source="Imports/Slats.png",path="Content/Slats.png"}
    a.revision=kaiju.assets.plan_import(a).revision
    return kaiju.assets.import(a)
end
if p.step=="plaster" or p.step=="canopy" then
    local canopy = p.step=="canopy"
    local d = m.open{preset="pbr"}
    local edits = {
        {op="settings",settings={name=canopy and "Canopy" or "Plaster",blend=canopy and "masked" or "opaque",shadows=true}},
        {op="set",id="roughness",value=.82},
        {op="set",id="metallic",value=0}
    }
    if canopy then
        local a=kaiju.assets.get("Slats.png")
        edits[#edits+1]={op="parameter.replace",parameter={id="baseMap",type="texture2d",label="Slat mask",asset=a.id}}
    end
    local patch=m.patch{revision=d.revision,edits=edits}
    assert(m.validate{}.valid)
    return m.save{path=canopy and cutout or stone,revision=patch.revision}
end
if p.step=="roundtrip" then
    local d=m.open{path=stone}
    local patch=m.patch{revision=d.revision,edits={{op="set",id="roughness",value=p.value}}}
    assert(m.validate{}.valid)
    return m.save{revision=patch.revision}
end
if p.step=="verify" then
    local d=m.open{path=stone}
    for _,param in ipairs(d.source.document.parameters) do
        if param.id=="roughness" then
            assert(math.abs(param.default[1]-p.value)<.0001)
            return {roughness=param.default[1],material=d.id}
        end
    end
    error("missing roughness")
end
local s = kaiju.stage.current()
if p.step=="lighting" then
    kaiju.render.configure{stage=true,preset="performance",skylight={mode="off"},
        atmosphere={enabled=true,clock=false,fogDensity=.002},rayTracing={enabled=false},
        post={enabled=true,autoExposure=false,exposure=.4,bloom=0}}
    return kaiju.render.save{}
end
if p.step=="bake" then
    local platform=p.platform or ""
    kaiju.render.configure{stage=true,platform=platform,bakedGI={enabled=true,samples=p.samples or 32,
        bounces=1,memoryMiB=platform=="android" and 8 or 32,seed=42,spacing=1,backend=p.backend or "cpu",strength=1}}
    local job=kaiju.render.gi_bake{platform=platform}
    kaiju.render.save{}
    return job
end
if p.step=="change" then
    local item=s:get(p.entity)
    if p.repeats then
        item.components={["bench.Route"]={repeats=p.repeats}}
    else
        item.position=p.position
    end
    s:save()
    return item:describe()
end
if p.step=="check" then return s:get(p.entity):describe() end
assert(p.step=="stage" and s:summary().count==0,"use a blank test project")
local plaster=m.open{path=stone}.id
local canopy=m.open{path=cutout}.id
local function mesh(name,position,scale,tint,kind,material)
    local e=s:create(kind or "cube",{name=name,position=position,scale=scale,material=material or plaster})
    e.shader={tint=tint}
    return e
end
local warm={.76,.72,.61}
local cool={.47,.56,.68}
local white={.90,.90,.90}
local function light(name,position,kind,diffuse,power,range,mode,rot,shadows)
    local fields={Type=kind,Diffuse=diffuse,Ambient={0,0,0},Intensity=power,
        Range=range,CastsShadows=shadows,Constant=1,Linear=.24,Quadratic=.32}
    if not p.baseline then fields.BakeMode=mode end
    return s:create("light",{name=name,position=position,rotation=rot or {0,0,0},fields=fields})
end
local function volume(name,mode,position,size,spacing)
    if p.baseline then return end
    local e=s:create("entity",{name=name,position=position})
    e.components={giVolume={Mode=mode,Size=size,Spacing=spacing or 1,Enabled=true}}
end
local function move(e,to)
    local stop=s:create("entity",{name=e.name.." end",position=to})
    e.components={["bench.Move"]={endPoint=stop.id}}
    if not p.baseline then e.components={giContribution={Mode="dynamic"}} end
end
local isHall=p.scene=="hall"
local isRoom=p.scene=="room"
local camera=s:create("camera",{name="Route",position={-1.75,2.5,8},rotation={-9,0,0},
    fields={IsMainCamera=true,NearPlane=.1,FarPlane=65,FOV=58}})
local stop=s:create("entity",{name="Route end",position={1.75,1.9,3}})
camera.components={["bench.Route"]={endPoint=stop.id,repeats=p.repeats or 1}}
volume("West wing","include",{-3,2,0},{9,6,14})
volume("East wing","include",{3,2,0},{9,6,14})
if isHall then
    -- Pin refinement over every lamp so the one and 100 lamp cases use
    -- identical probe grids, independent of automatic light clustering.
    volume("Hall density","density",{0,2,0},{16,6,16},1)
else
    volume("Doorway detail","density",{0,1.5,0},{3,3,3},.5)
end
volume("Below floor","exclude",{0,-2,0},{16,3,16})
mesh("Floor",{0,-.1,0},{(isHall or isRoom) and 16 or 7,.2,16},warm)
mesh("Red bounce wall",{-3,1.8,-2.6},{.25,3.6,5},{.9,.035,.015})
mesh("Far wall",{0,2,-5},{16,4,.25},cool)
mesh("Pillar west",{-2.4,1.65,.5},{.36,3.3,.36},white)
mesh("Pillar east",{2.4,1.65,.5},{.36,3.3,.36},white)
local receiver=mesh("White receiver",{-1.8,.65,-1.5},{.58,.58,.58},white,"sphere")
move(receiver,{isRoom and 11 or 3,.65,1})
light("Mixed spotlight",{0,3.2,0},2,{1,.91,.75},11,8,"mixed",nil,true)
if isHall then
    mesh("Ceiling",{0,4,0},{16,.2,16},warm)
    mesh("East wall",{7.5,2,0},{.25,4,16},cool)
    receiver.shader={metallic=1,roughness=.2}
    for i=0,(p.lamps or 100)-1 do
        light("Fixture "..(i+1),{(i%10-4.5)*1.3,3,(math.floor(i/10)-4.5)*1.25},
            1,{1,.67,.32},.8,3.5,"baked",nil,false)
    end
elseif isRoom then
    mesh("Side wall",{2.4,1.75,-2.5},{.15,3.5,5},white)
    mesh("Ceiling",{0,3.5,-2.5},{6,.15,5},white)
    mesh("Door frame",{-1.95,1.75,0},{2.1,3.5,.15},white)
    mesh("Door jamb",{1.65,1.75,0},{1.5,3.5,.15},white)
    local door=mesh("Sliding door",{0,1.7,0},{1.78,3.4,.15},warm)
    move(door,{2,1.7,0})
    -- A second enclosure shares the red panel's side of the room. Keep this
    -- test cell sealed while the separate sliding-door passage moves.
    mesh("Thin partition",{-3.3,1.75,-2.5},{.15,3.5,5},white)
    mesh("Sealed west wall",{-6,1.75,-2.5},{.15,3.5,5},white)
    mesh("Sealed front wall",{-4.65,1.75,0},{2.85,3.5,.15},white)
    mesh("Sealed roof",{-4.65,3.5,-2.5},{2.85,.15,5},white)
    light("Red panel key",{-1.5,2,-2},1,{1,1,1},p.panelOff and 0 or 5,4,"mixed",nil,true)
else
    mesh("Canopy",{0,3.4,-1.5},{5.5,.12,5.5},{.21,.43,.15},"cube",canopy)
    local t=kaiju.terrain
    t.place{revision=t.open{path=hills}.revision,position={0,-.1,0}}
    light("Sun",{0,6,0},0,{1,.95,.84},1,0,"mixed",{19,0,-36},true)
    light("Baked lantern",{1,2,-2},1,{1,.5,.15},5,6,"baked",nil,false)
end
s:save("Route")
return s:summary()
