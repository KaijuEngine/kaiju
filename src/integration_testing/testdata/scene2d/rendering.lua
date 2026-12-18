local p=kaiju.params()
local pixel=p.scene=="PixelHarbor"
local material="Content/Harbor.material"
local fx="Content/Beacon.vfx"
local terrain="Content/Quay.sprite"
local m=kaiju.material
if p.op=="material" then
    m.create{preset=pixel and "sprite-pixel" or "sprite-lit",name="Harbor"}
    assert(m.validate().valid)
    return m.save{path=material}
elseif p.op=="edit" or p.op=="restore" then
    local draft=m.open{path=material}
    local name=pixel and "blocks" or "lightMix"
    local setting=pixel and 24 or 1
    if p.op=="edit" then setting=pixel and 8 or 0 end
    m.patch{revision=draft.revision,edits={{op="set",id=name,value=setting}}}
    assert(m.validate().valid)
    return m.save{}
elseif p.op=="effect" then
    local f=kaiju.vfx
    f.create{source={version=1,name="Beacon",seed=53,layers={
        {name="Lantern",capacity=1,lifetime={60,60},emission={bursts={{count=1}}},
            appearance={shape="sprite",texture="builtin/vfx/shockwave",size={.8,.8},color={"#ffffff","#ffffff"}}},
        {name="Spark trail",capacity=4,rate=1,lifetime={1.5,1.5},velocity={.55,.6,0},
            emission={bursts={{count=1}}},appearance={shape="ribbon",segments=20,
            size={.06,.03},color={"#ffdb71","#ffeeb5"},opacity={.8,0}}}
    }}}
    return f.save{path=fx}
elseif p.op=="sheet" then
    return kaiju.sprite.save{texture="Content/Quay.png",path=terrain,pixelsPerUnit=16,
        regions={{id="block",name="Block",source={0,0,16,16},size={16,16},pivot={8,8},trim={0,0}}},
        tiles={{id="stone",name="Stone",region="block",pivot={8,8}}}}
elseif p.op=="camera" then
    local r=kaiju.render
    local passes=r.settings().effective.post.passes or {}
    assert(#passes==0)
    local function append(id,effect,params)
        table.insert(passes,{id=id,effect=effect,params=params})
    end
    append("art","grade",{saturation=1.08,warmth=.1})
    append("glow","bloom",{amount=.22,threshold=.7,radius=6})
    append("film","filmGrain",{amount=.015,rate=0,seed=23})
    append("edges","vignette",{amount=.24})
    append("blocks","pixelate",{size=pixel and 2 or 1})
    append("fade","transition",{progress=0})
    r.configure{post={enabled=true,bypassPasses=false,passes=passes}}
    return r.save{}
end

local function asset(path) return kaiju.assets.get(path).id end
local s=kaiju.stage.current()
local mat=asset(material)
local cam=s:create("camera",{name="Frame",position=vec3(0,0,12),
    fields={Type=1,IsMainCamera=true,Width=16,Height=9,FitMode=2,ReferenceWidth=320,ReferenceHeight=180,
        PixelsPerUnit=20,PixelPerfect=pixel,IntegerScale=pixel,SnapCamera=pixel,SnapSprites=pixel}})
s:create("sprite",{name="Sea",position=vec3(0,0,-3),fields={Texture=asset("Content/Harbor.png"),
    Size={16,9},SortingLayer=-3,Material=mat,MaterialParameters=pixel and {blocks=160} or nil}})
s:create("sprite",{name="Traveler",position=vec3(-2,-.25,0),fields={Texture=asset("Content/Traveler.png"),
    Size={3,4.5},Material=mat,MaterialParameters={tint={1,.91,.85}},MaterialResponses={fade=.05}}})
local g=s:create("grid",{name="Quay",fields={Origin={-.5,-.5},CellSize={1,1}}})
s:create("tileLayer",{name="Walkway",parent=g.id,fields={Tileset=terrain,SortingLayer=-1,
    Material=mat,MaterialParameters={tint={.7,.85,.97}},MaterialResponses={fade=.12}}})
kaiju.stage.paint_tiles{id="Walkway",tile="stone",tool="rectangle",from={x=-10,y=-4},to={x=10,y=-3}}
local lamp=kaiju.sprite.open{id="Content/Lights.sprite"}
s:create("effect",{name="Beacon",position=vec3(1.6,1.45,0),fields={Id=asset(fx),Ordered2D=true,
    Sprite=lamp.id,Region=lamp.document.regions[2].id,SortingLayer=3,Order=4}})
if not pixel then
    s:create("light2d",{name="Dusk",fields={Kind="global",Color={.37,.46,.68,1},Intensity=.95}})
    s:create("light2d",{name="Lantern",position=vec3(1.6,1.45,0),fields={
        Kind="point",Color={1,.72,.35,1},Intensity=2,Height=3,Radius=9,Shadows=true,Softness=.18}})
    s:create("shape2d",{name="Caster",position=vec3(-2,-.25,0),fields={Kind="capsule",Radius=.69,Height=3.3},
        components={occluder2d={Layers="-3,-1",Opacity=.75}}})
end
s:save(p.scene)
