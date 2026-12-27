-- Mossbank. Run each step once in a blank project with --allow-save.
-- kaiju run docs/examples/automation/mesh_terrain_vt.lua --project DIR --allow-save --params '{"step":"meadow"}'
-- Repeat for rock, save, compile, place, light. Use off and on for matched Play captures.
-- For a Content-linked RVT pass linked=true throughout. Run rvt first,
-- then meadow, rock, save, rockSave, compile, rockCompile, place, light.
local p,t,m=kaiju.params(),kaiju.terrain,kaiju.material
local path="database/terrain/Mossbank.terrain.json"
local grass="Content/Meadow.material"
local stone="Content/Granite.material"
local rockPath="database/terrain/Granite.terrain.json"
local rvtPath="Content/Mossbank.rvt"
local names={"Crown","Shoulder","Outcrop","Fragment","Chip"}
if p.step=="rvt" then
    local a=kaiju.rvt.open()
    a.path=rvtPath
    a.settings.layout="surface"
    return kaiju.rvt.save(a)
end
-- Optional. Run once after rock. Supply an imported sRGB texture ID to
-- exercise a streaming texture and an RVT lookup on the same receiver.
if p.step=="grain" then
    local asset=assert(p.grain,"Set grain to the Content ID of a streaming sRGB texture")
    assert(kaiju.assets.get(asset).virtualTexture=="srgb","Enable sRGB streaming first")
    local d=m.open{path=stone,compact=true}
    local edits={
        {op="parameter.add",parameter={id="grain",label="Stone grain",type="texture2d.srgb",asset=asset}},
        {op="parameter.add",parameter={id="grainAmount",label="Grain amount",type="float",default={.28}}}
    }
    local function add(id,op,...)
        local node={id=id,op=op}
        if op=="param" then node.ref=... else node.args={...} end
        edits[#edits+1]={op="node.add",node=node}
    end
    add("noiseTexture","param","grain")
    add("amount","param","grainAmount")
    add("worldX","x","rvtPosition")
    add("worldY","y","rvtPosition")
    add("mapped","make_uv","worldX","worldY")
    add("grainColor","sample","noiseTexture","rvtLinear","mapped")
    add("tint","mul","grainColor","base")
    add("textured","mix","base","tint","amount")
    edits[#edits+1]={op="connect",target="albedo",pin="a",source="textured"}
    local q=m.patch{revision=d.revision,edits=edits}
    assert(m.validate().valid)
    return m.save{revision=q.revision}
end
if p.step=="light" then
    kaiju.render.configure{
        stage=true,
        shadows={enabled=true,overrideSun=true,azimuth=131,elevation=36,distance=38,near=12,contact=.08},
        skylight={resolution=48,screenStrength=.86},
        atmosphere={enabled=true,clock=false,stageSun=true,fogDensity=.017,fogStart=6,
                    fogHeight=2,fogFalloff=.08,fogColor={.24,.34,.42},shafts=.14,samples=16},
        post={enabled=true,toneMap="aces",exposure=.67,autoExposure=false,contrast=1.13,
              saturation=.82,bloom=.07,threshold=1.45,vignette=.22}}
    if kaiju.supports("save") then kaiju.render.save{} end
    return true
end
if p.step=="meadow" or p.step=="rock" then
    local ground=p.step=="meadow"
    local preset=ground and "pbr" or "terrain-vt-receiver"
    if p.linked then preset=ground and "rvt-writer" or "rvt-receiver" end
    local d=m.open{preset=preset,compact=true}
    local edits={{op="settings",settings={name=ground and "Mossbank turf" or "Mossbank granite",shadows=true}}}
    local function set(key,value) edits[#edits+1]={op="set",id=key,value=value} end
    if ground then
        set("roughness",.91)
        if p.linked then set("base",{.12,.35,.045}) end
    else
        set(p.linked and "base" or "rock",{.44,.34,.265})
        set("vtDistance",1.05)
        set(p.linked and "roughness" or "rockRoughness",.78)
    end
    local revision=m.patch{revision=d.revision,edits=edits}.revision
    assert(m.validate().valid)
    local stats=m.profile()
    m.save{path=ground and grass or stone,revision=revision}
    return {instructions=stats.instructions}
end

if p.step=="on" or p.step=="off" then
    local stage=kaiju.stage.current()
    for _,name in ipairs(names) do
        local e=assert(stage:find(name)[1])
        e:set{components={terrainVT={Enabled=p.step=="on"}}}
    end
    stage:save()
    return {enabled=p.step=="on"}
end

if p.step=="compile" or p.step=="rockCompile" or p.step=="place" then
    local d=t.open{path=p.step=="rockCompile" and rockPath or path}
    if p.step~="place" then return t.compile{revision=d.revision} end
    local stage=kaiju.stage.current()
    assert(stage:summary().count==0,"Use a blank Stage")
    local product=t.place{revision=d.revision}
    assert(product.sections==(p.linked and 1 or 2),"Unexpected terrain section count")
    local writer=stage:get(product.root.."/section/0")
    writer:set{name="Mossbank",components={terrainVT={Writer=true,Receiver=false}}}
    local boulderRoot,boulderSection,boulderAsset=product.root,1,product.assets[2]
    local receiver={Writer=false,Receiver=true}
    if p.linked then
        local id=kaiju.rvt.open{path=rvtPath}.id
        assert(writer:describe().components.terrainVT.Asset==id)
        kaiju.rvt.fit{id="rvt-"..id,terrain=product.root,padding=2}
        receiver.Asset=id
        local source=t.open{path=rockPath}
        local granite=t.place{revision=source.revision}
        boulderRoot,boulderSection,boulderAsset=granite.root,0,granite.assets[1]
    end
    local material=m.open{path=stone,compact=true}.id
    local function boulder(i,x,y,z,sx,sy,sz,angle)
        local e
        if i==1 then e=stage:get(boulderRoot.."/section/"..boulderSection)
        else e=stage:create("mesh",{mesh=boulderAsset}) end
        e:set{name=names[i],position={x,y,z},scale={sx,sy,sz},rotation={0,angle,0},
              material=material,components={terrainVT=receiver}}
    end
    boulder(1,-.72,-.18,-.12,1.65,1.28,1.26,13)
    boulder(2,1.37,-.23,-.72,1.13,.83,1.06,61)
    boulder(3,1.91,-.20,.52,.63,.52,.64,-19)
    boulder(4,-2.45,-.16,.43,.53,.36,.60,35)
    boulder(5,-2.58,-.18,1.12,.27,.29,.31,53)
    stage:create("camera",{name="Contact camera",position={0,3.5,8.8},rotation={-18.5,0,0},
                 fields={FOV=37,NearPlane=.07,FarPlane=100,IsMainCamera=true}})
    stage:create("light",{name="Afternoon",rotation={-42,-37,0},
                 fields={Type=0,Intensity=3.85,Ambient={.13,.155,.19},Diffuse={1,.84,.68},Specular={1,.92,.83},CastsShadows=true}})
    stage:save("Mossbank")
    return stage:summary()
end

local sin,cos=math.sin,math.cos
local function source() return {positions={},indices={},colors={}} end
local function vertex(mesh,point,color)
    local i=#mesh.positions
    mesh.positions[i+1],mesh.colors[i+1]=point,color
    return i
end
local function tri(mesh,a,b,c)
    local idx=mesh.indices
    local n=#idx
    idx[n+1],idx[n+2],idx[n+3]=a,b,c
end
local turf,rock=source(),source()
local n=80
for j=0,n do
    for i=0,n do
        local x,z=(i/n-.5)*28,(j/n-.72)*32
        local y=.17*sin(1.05*x+.4*z)+.14*cos(.7*z)+.055*sin(2.6*x-z)+math.max(0,-z-4)*.24
        local v=.5+.20*sin(x*2.2+z*1.33)+.15*cos(x*4.1-z*2.9)+.09*sin(13*z+5*x)
        local a=vertex(turf,{x,y,z},{.059+.12*v,.19+.22*v,.022+.037*v,1})
        if i>0 and j>0 then
            tri(turf,a-n-2,a-1,a)
            tri(turf,a-n-2,a,a-n-1)
        end
    end
end
-- Broken, tilted facets stay sharp when the receiver picks up the turf.
local rings={}
for j,spec in ipairs({{.81,-.38,0},{1.15,.19,-.03},{1.03,.98,.08},{.84,1.57,.2},{.55,1.83,.25}}) do
    local ring={}
    for k=1,10 do
        local a=k*.6283185+.075*sin(k*5+j)
        local r=spec[1]*(1+.12*cos(k*4.1)+.065*sin(7*k-2*j))
        local x,z=r*cos(a),r*sin(a)
        ring[k]={x+spec[3],spec[2]+.12*x+.06*z+.085*sin(k*8-j*4),z}
    end
    rings[j]=ring
end
local function facet(a,b,c)
    local first=#rock.positions
    for _,v in ipairs({a,b,c}) do vertex(rock,v,{1,1,1,1}) end
    tri(rock,first,first+1,first+2)
end
for k=1,10 do
    local l=k%10+1
    for j=1,4 do
        local lower,upper=rings[j],rings[j+1]
        facet(lower[k],upper[k],upper[l])
        facet(lower[k],upper[l],lower[l])
    end
    facet({.25,1.97,0},rings[5][l],rings[5][k])
    facet({0,-.4,0},rings[1][k],rings[1][l])
end
local rockOnly=p.step=="rockSave"
local d=t.create{name=rockOnly and "Granite" or "Mossbank",empty=true}
local edits={{op="tool",tool="convert",label="Meadow",source=turf},{op="tool",tool="convert",label="Boulder",source=rock}}
if p.linked then edits={edits[rockOnly and 2 or 1]} end
if p.step=="save" or rockOnly then
    local settings={op="settings",material=m.open{path=rockOnly and stone or grass,compact=true}.id,collision=false}
    if p.linked and not rockOnly then settings.runtimeVirtualTexture=kaiju.rvt.open{path=rvtPath}.id end
    edits[#edits+1]=settings
end
d=t.patch{revision=d.revision,edits=edits}
if p.step=="save" or rockOnly then return t.save{revision=d.revision,path=rockOnly and rockPath or path} end
return d
