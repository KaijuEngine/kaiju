--[[
Cinder Fold is a visual study. It uses a new project and a blank Stage.
Run from the checkout root in PowerShell after setting $project to the
fresh project directory. Without a step, this script previews the basin
source in memory. Each asset save and compilation is a separate command.

function Invoke-ValleyStep($step, $part) {
    $params = @{step=$step;part=$part} | ConvertTo-Json -Compress
    .\kaijuengine.com.exe run docs/examples/automation/mesh_terrain_valley.lua --project $project --allow-save --params $params
    if ($LASTEXITCODE) { throw "Cinder Fold failed during $step $part" }
}
foreach ($name in 'stone','stream','cloud','ember') { Invoke-ValleyStep $name }
foreach ($part in 'Basin','Shale','Heath','Cirrus') {
    Invoke-ValleyStep save $part
    Invoke-ValleyStep compile $part
}
Invoke-ValleyStep place
Invoke-ValleyStep light
.\kaijuengine.com.exe validate --project $project
.\kaijuengine.com.exe render --project $project --target production --camera "Main Camera" --width 1280 --height 720 --out CinderFold.png

Use camera Ground for the riverbank. Open Basin in Mesh Terrain to edit
the river path. Open Content/CinderFold materials in Material Studio.
The rock and heath placements are individual Stage meshes. They retain
their original transforms when editing the terrain after generation.
]]
local p = kaiju.params()
local t, m = kaiju.terrain, kaiju.material
local cos, sin, abs, min, max = math.cos, math.sin, math.abs, math.min, math.max
local function materialPath(id) return "Content/CinderFold/"..id..".material" end
local function material(id) return m.open{path=materialPath(id),compact=true}.id end

local function makeMaterial(id)
    local presets={stone="pbr",stream="terrain-water",ember="unlit",cloud="unlit"}
    local d=m.open{preset=presets[id],compact=true}
    local edits={{op="settings",settings={name="Cinder Fold "..id}}}
    local function append(e) edits[#edits+1]=e end
    local function set(name,value) append{op="set",id=name,value=value} end
    local function node(name,op,...)
        local args={...}
        append{op="node.add", node={id=name,op=op,args=#args>0 and args or nil}}
    end
    local function scalar(name,label,value)
        append{op="parameter.add",parameter={id=name,label=label,type="float",default={value},group="Surface"}}
        append{op="node.add",node={op="param",id=name,ref=name}}
    end
    if id=="stone" then
        append{op="settings",settings={shadows=true}}
        -- This solid surface can use the renderer's per-tap shadow correction.
        append{op="disconnect",target="@output",pin="opacity"}
        set("roughness",.79)
        local function constant(name,value)
            append{op="node.add",node={id=name,op="const",type="float",value={value}}}
        end
        scalar("beds","Large outcrops",.24)
        scalar("grain","Fracture scale",3.4)
        scalar("flake","Flake scale",12)
        scalar("grit","Fine grain scale",44)
        scalar("floor","Diffuse floor",.22)
        scalar("relief","Surface roughening",.047)
        constant("one",1)
        constant("half",.5)
        constant("turn",.74)
        constant("bedding",.38)
        constant("vein",.13)
        constant("low",.28)
        constant("high",.73)
        -- Squared components of the unit normal sum to one. Project in
        -- metres across all rock instances, regardless of their UVs or size.
        node("world","world_position")
        node("surfaceNormal","normal")
        local axes={"x","y","z"}
        for _,a in ipairs(axes) do
            node("pos"..a,a,"world")
            node("n"..a,a,"surfaceNormal")
            node("weight"..a,"mul","n"..a,"n"..a)
        end
        node("planeX","make_uv","posz","posy")
        node("planeY","make_uv","posx","posz")
        node("planeZ","make_uv","posx","posy")
        node("skewX","rotate_uv","planeX","turn")
        node("skewY","rotate_uv","planeY","turn")
        node("skewZ","rotate_uv","planeZ","turn")
        local function projected(id,plane,scale)
            for i,a in ipairs({"X","Y","Z"}) do
                node(id..a,"mul",plane..a,scale)
                node(id..a.."Sample","noise",id..a)
                node(id..a.."Blend","mul",id..a.."Sample","weight"..axes[i])
            end
            node(id.."XY","add",id.."XBlend",id.."YBlend")
            node(id,"add",id.."XY",id.."ZBlend")
        end
        projected("strata","skew","beds")
        projected("joint","plane","grain")
        projected("chips","skew","flake")
        projected("sand","plane","grit")
        node("exposed","smoothstep","low","high","strata")
        node("weather","mix","joint","exposed","bedding")
        node("specks","mix","chips","sand","bedding")
        node("fleck","mix","weather","specks","half")
        node("variation","mul","fleck","fleck")
        node("fracture","mul","variation","half")
        node("albedo","add","floor","fracture")
        node("diffuse","add","albedo","variation")
        node("shading","mul","baseColor","diffuse")
        node("bumpU","sub","chips","half")
        node("bumpV","sub","sand","half")
        node("bumpX","mul","bumpU","relief")
        node("bumpY","mul","bumpV","relief")
        node("u","add","bumpX","half")
        node("v","add","bumpY","half")
        node("erosion","vec4","u","v","one","one")
        node("dry","mul","weather","vein")
        node("finish","add","dry","perceptualRoughness")
        append{op="connect",source="finish",target="@output",pin="roughness"}
        append{op="connect",source="shading",target="@output",pin="color"}
        append{op="connect",source="erosion",target="@output",pin="normal_map"}
        append{op="arrange"}
    elseif id=="stream" then
        set("shallow",{.14,.21,.19})
        set("deep",{.024,.044,.05})
        set("sky",{.62,.54,.43})
        set("swell",.1)
        set("opacity",.96)
        set("deepOpacity",.995)
        set("roughness",.16)
    elseif id=="cloud" then
        append{op="settings",settings={blend="transparent",twoSided=true,shadows=false}}
        set("tint",{1.09,1,.91})
        set("opacity",.67)
        scalar("cover","Cloud threshold",.69)
        scalar("contrast","Density",2.1)
        scalar("gain","Detail",.36)
        scalar("frequency","Cloud frequency",8.4)
        scalar("fine","Fine frequency",35)
        node("shape","noise","uv")
        node("middle","mul","uv","frequency")
        node("small","mul","uv","fine")
        node("drift","noise","middle")
        node("wisp","noise","small")
        node("wispy","mul","wisp","gain")
        node("edges","add","drift","wispy")
        node("detail","mul","edges","gain")
        node("layered","add","shape","detail")
        node("cut","sub","layered","cover")
        node("body","mul","cut","contrast")
        node("mask","saturate","body")
        node("cloud","mul","mask","coverage")
        append{op="connect",source="cloud",target="@output",pin="opacity"}
    elseif id=="ember" then
        set("tint",{5,.63,.04})
    end
    local changed=m.patch{revision=d.revision,edits=edits}
    local check=m.validate{}
    if not check.valid then return check.diagnostics end
    local profile=m.profile{}
    if kaiju.supports("save") then m.save{path=materialPath(id),revision=changed.revision} end
    return {id=id, instructions=profile.instructions}
end

if p.step=="stone" or p.step=="stream" or p.step=="ember" or p.step=="cloud" then return makeMaterial(p.step) end
if p.step=="light" then
    local spec=kaiju.render.configure{
        stage=true,
        shadows={enabled=true,overrideSun=true,azimuth=51,elevation=22,distance=305,near=64,contact=.65},
        atmosphere={enabled=true,air=1,haze=1.15,strength=1,clock=false,stageSun=true,
            fogDensity=.0039,fogStart=32,fogHeight=8,fogFalloff=.018,
            fogColor={.31,.3,.29},shafts=.32,samples=16},
        reflections={enabled=true,intensity=.65},
        post={enabled=true,toneMap="aces",exposure=.88,autoExposure=false,contrast=1.22,
            saturation=.89,bloom=.15,threshold=1.25,tint={1,.94,.89},vignette=.16}}
    if kaiju.supports("save") then kaiju.render.save{} end
    return {elevation=spec.elevation}
end

local function terrainSource(name) return "database/terrain/"..name..".terrain.json" end
local parts={Basin="stone",Shale="stone",Heath="stone",Cirrus="cloud"}
if p.step=="compile" then
    local d=t.open{path=terrainSource(p.part)}
    return t.compile{revision=d.revision}
end

-- A river bends toward the pass. Closer cross-sections have finer samples.
local function river(z)
    return 10 + 9*sin(.076*z+.9)+.45*sin(.28*z)-min(0,z)*.15, 2.9+1.1*sin(.16*z-.9)
end
local function land(x,z)
    local center,width=river(z)
    local bank=abs(x-center)-width
    local west=-x-21+4*sin(.12*z)
    local east=x-center-12-6*cos(.14*z)
    local folds=max(0,west,east)
    local f=sin(.31*x+.17*z)+.55*sin(.46*z-.35*x)+.32*cos(.79*x+.24*z)
    local tooth=abs(sin(.14*x+.075*z+.25*f))+.5*abs(cos(.29*x+.21*z))
    local y=folds*(.36+.14*sin(x*.076-z*.046)-.055*tooth)+min(4,folds*.22)*f
    local back=max(0,min(1,(-z-53)/36))
    local ridge=max(0, 66-.34*abs(z+132)-.59*abs(x+55),
                       78-.35*abs(z+210)-.81*abs(x-129),
                       63-.46*abs(z+152)-.66*abs(x-20),
                       90-.45*abs(z+204)-.72*abs(x+157))
    y=max(y,back*(ridge+2*f-4*tooth))
    local rough=sin(4.2*x+.95*z)*cos(3.6*z-.7*x)+.48*sin(11*x+7*z)
    local hill=1.6+1.25*sin(.1*x+.08*z)+.85*cos(.09*x-.14*z)
    local base=max(.3,hill+.34*f)+y+.076*rough+.27*tooth
    if z< -160 then return base,bank,rough,f end
    return min(base,bank*.62+.17*rough+.1*f),bank,rough,f
end

local function mesh()
    return {positions={},colors={},indices={},uvs={}}
end
local function vertex(g,x,y,z,red,green,blue,u,v)
    local i=#g.positions+1
    g.positions[i]={x,y,z}
    g.colors[i]={red,green,blue,1}
    g.uvs[i]={u,v}
end
local function quad(g,a,b,c,d)
    local idx=g.indices
    local n=#idx
    idx[n+1],idx[n+2],idx[n+3]=a,b,c
    idx[n+4],idx[n+5],idx[n+6]=a,c,d
end

local function basin(part)
    local g=mesh()
    local cols,rows=152,132
    local start=part*22
    for j=start,start+22 do
        local z=53-85*(j/rows)-228*(j/rows)^3
        for i=0,cols do
            local f=i/cols*2-1
            local x=f*(58+65*f*f+max(0,-z-18)*.52)
            local y,dist,r,h=land(x,z)
            local tone=.82+.17*r+.08*h
            local moss=max(0,min(1,(5-y)*.39+.25*r))*max(0,min(1,(dist-.6)*.65))
            local sand=max(0,min(1,2.25-dist))
            local red=.27-.145*moss+.09*sand
            local green=.236-.087*moss+.048*sand
            local blue=.211-.15*moss+.015*sand
            vertex(g,x,y,z,tone*red,tone*green,tone*blue,x+.18*y,z+.64*y)
            if i>0 and j>start then
                local v=#g.positions-1
                quad(g,v-cols-2,v-cols-1,v,v-1)
            end
        end
    end
    return g
end

local function cirrus()
    local g=mesh()
    vertex(g,-350,78,50,.57,.61,.68,0,0)
    vertex(g,350,78,50,1.4,1.1,1,8,0)
    vertex(g,350,78,-430,1.4,1.1,1,8,7)
    vertex(g,-350,78,-430,.57,.61,.68,0,7)
    quad(g,0,3,2,1)
    return g
end

local function water()
    local op={op="tool",tool="water",mode="river",label="Cinder Run",waterBank=.46,
        waterWidth=6,waterDepth=1.25,waterSpeed=-.6,waterMaterial=material("stream"),
        points={},waterKnots={},segments=3}
    for j=0,70 do
        local z=54-j*3
        local x,width=river(z)
        op.points[j+1]={x,0,z}
        op.waterKnots[j+1]={width*1.95, .44+width*.32, -1.9/width}
    end
    return op
end

-- A block with sheared ends, chipped edges and uneven bedding planes.
local function shale()
    local g=mesh()
    local n=30
    local rings={-.5,-.42,-.31,-.24,-.21,-.17,-.08,.045,.11,.125,.135,.22,.32,.41,.5}
    for j,y in ipairs(rings) do
        for i=0,n-1 do
            local a=i/n*math.pi*2
            local x,z=cos(a),sin(a)
            local radius=.498/(x^8+z^8)^.125
            local ripple=sin(a*7.0+.47*y)+sin(a*13-y*4.5)*.65+.35*sin(a*31-y*11)
            local crease=j==5 or j==10
            radius=radius*(1+.048*ripple-.81*max(0,abs(y)-.34)-(crease and .038 or 0))
            x,z=x*radius+.085*y,z*radius-.04*y
            local h=y+.025*sin(a*3+y)+.026*ripple+.035*x
            local v=(crease and .135 or .29)+.038*ripple+.04*sin(28*x+54*h-12*z)
            vertex(g,x,h,z,v,v*.89,v*.77,11*x+8*z,8*h+4*z-2*x)
            local b=(j-1)*n
            if j>1 then
                local q=(i+1)%n
                quad(g,b-n+i,b+i,b+q,b-n+q)
            end
        end
    end
    for i=1,n-2 do
        local tri=g.indices
        local k=#tri
        local a=(#rings-1)*n
        tri[k+1],tri[k+2],tri[k+3]=0,i,i+1
        tri[k+4],tri[k+5],tri[k+6]=a,a+i+1,a+i
    end
    return g
end

-- Several wind-swept branches, shaded at the base.
local function heath()
    local g=mesh()
    for k=1,21 do
        local a=k*2.39996
        local h=(1-(k/25)^.81)*(.8+.34*sin(87*k))
        local x,z=cos(a),sin(a)
        local offset=#g.positions
        for j=0,4 do
            local u=j/4
            local d=(1-.54*h)*(.16+.52*u)+.117*sin(61*k)
            local y=h*u
            for i=0,5 do
                local b=i*math.pi/3
                local r=.095*({.45,.83,1,.81,.3})[j+1]
                local col=(.38+.55*u)*(.87+.24*sin(12*k+b))
                vertex(g,x*d+r*cos(b),y,z*d+r*sin(b),.12*col,.189*col,.05*col,k+cos(b),u)
                if j>0 then
                    local l=offset+6*j
                    local q=(i+1)%6
                    quad(g,l-6+i,l+i,l+q,l-6+q)
                end
            end
        end
    end
    return g
end
if not p.step or p.step=="save" then
    local part=p.part or "Basin"
    local d=t.create{name=part,empty=true}
    local generator=({Basin=basin,Cirrus=cirrus,Shale=shale,Heath=heath})[part]
    for i=0,(part=="Basin" and 5 or 0) do
        local source=generator(i)
        d=t.patch{revision=d.revision,edits={{op="tool",tool="convert",source=source,label=part.." geometry "..(i+1)}}}
    end
    if p.step=="save" then
        if part=="Basin" then d=t.patch{revision=d.revision,edits={water()}} end
        d=t.patch{revision=d.revision,edits={{op="settings",material=material(parts[part]),collision=false}}}
        return t.save{revision=d.revision}
    end
    return {vertices=d.vertices,triangles=d.triangles}
end

if p.step=="place" then
    local s=kaiju.stage.current()
    assert(s:summary().count==0, "Use an empty Stage for Cinder Fold.")
    local stone,ember=material("stone"),material("ember")
    local function place(name)
        local d=t.open{path=terrainSource(name)}
        return t.place{revision=d.revision}
    end
    place("Basin")
    place("Cirrus")
    local shale=place("Shale")
    local heath=place("Heath")
    s:get(shale.root):set{position={-1,5,-16},scale={10,6,11},rotation={3,14,34}}
    s:get(heath.root):set{position={7,land(7,20),20},scale={2,1,2}}
    local ridge=s:create("entity",{name="Faulted strata"})
    local talus=s:create("entity",{name="Scree and erratics"})
    local scrub=s:create("entity",{name="Mountain heath"})
    local seed=871
    local function rand()
        seed=(seed*16807)%2147483647
        return seed/2147483647
    end
    local index=0
    local sit,origins={},{}
    local function piece(parent,mesh,mat,x,y,z,w,h,d,ax,ay,az)
        index=index+1
        local obj={name=parent.name.." "..index,parent=parent,mesh=mesh,material=mat,
            position={x,y,z},scale={w,h,d},rotation={ax,ay,az}}
        if parent==ridge then
            s:create("mesh",obj)
        else
            sit[#sit+1]=obj
            origins[#origins+1]={x,180,z}
        end
    end
    -- Separate beds rake up from the left bank. Break each into offset
    -- slabs so that the skyline and joints change at different scales.
    for band=0,9 do
        local x=-32+band*1.35
        local z=-25+band*1.13
        local pitch=math.rad(35+rand()*5)
        local length=42+14*sin(band*.45)
        local at=0
        while at<length do
            local span=min(length-at,6+rand()*12)
            local mid=at+.5*span
            local y=-2+sin(pitch)*mid
            if band>=5 and mid<23 then y=y-3 end
            piece(ridge,shale.asset,stone,x+cos(pitch)*mid,y,z+rand()*.9,
                span+1.7,2+rand()*2.4,3.6+rand()*3,rand()*12-6,rand()*5,math.deg(pitch))
            at=at+span
        end
    end
    for i=0,16 do
        local z=-11-12*rand()
        local len=5+rand()*10
        piece(ridge,shale.asset,stone,-2+rand()*5,2+i*1.13,z,len,4,5,9*rand(),rand()*9,45+12*rand())
    end
    for i=1,5 do
        piece(ridge,shale.asset,ember,-13+i*1.1,3+i*1.45,-15+rand()*2,3.5,.65+rand(),3,0,4,38)
    end
    for i=1,140 do
        local z=34-rand()*131
        local c=river(z)
        local x=i%2==0 and c+16+rand()*27 or -24-rand()*39
        local y=land(x,z)
        local size=1.7+rand()*9
        piece(talus,shale.asset,stone,x,y-.24*size,z,size,size*(.4+.25*rand()),size*.67,
            70*rand(),-90+rand()*180,-30+rand()*60)
    end
    for i=1,360 do
        local z=36-rand()*101
        local center,bank=river(z)
        local x=i%3==1 and (center+(bank-.7+4*rand())*(i%2==0 and 1 or -1)) or (rand()-.55)*65
        local y=land(x,z)
        local a=.15+rand()^3*(i%3==1 and 1.1 or 3.8)
        piece(talus,shale.asset,stone,x,y,z,a,a*(.32+.47*rand()),a*(.4+.45*rand()),
            -20+rand()*40,180*rand(),-20+rand()*60)
    end
    for i=1,300 do
        local x,z=rand()*70-36,36-69*rand()
        local y,b=land(x,z)
        if b>.38 and y<8 then
            local a=.45+rand()^2*1.95
            piece(scrub,heath.asset,stone,x,y-.19,z,a,a*(.41+.37*rand()),a,0,180*rand(),0)
        end
    end
    for i=1,138 do
        local z=32-rand()*46
        local center,bank=river(z)
        local x=center+(bank-.5+2*rand())*(i%2==0 and 1 or -1)
        local size=.18+.62*rand()
        piece(talus,shale.asset,stone,x,land(x,z),z,size,size*.55,size*.81,50*rand(),180*rand(),23*rand())
    end
    local hits=t.trace{path=terrainSource("Basin"),origins=origins,direction={0,-1,0}}.hits
    for i,obj in ipairs(sit) do
        local hit=hits[i]
        if hit.hit then
            local pos=obj.position
            pos[2]=hit.position[2]+pos[2]-land(pos[1],pos[3])
            s:create("mesh",obj)
        end
    end
    piece(ridge,shale.asset,stone,-11,3,26,11,4.1,6.3,8,-7,25)
    piece(ridge,shale.asset,stone,-15,3,23,7,7,10,26,-61,11)
    piece(ridge,shale.asset,stone,-12,5,27,3.8,1.7,4,5,28,2)
    s:create("camera",{name="Main Camera",position={0,13,47},rotation={-1.7,0,0},
        fields={IsMainCamera=true,NearPlane=.12,FarPlane=650,FOV=52}})
    s:create("camera",{name="Ground",position={21,4.9,26},rotation={11,20,0},
        fields={IsMainCamera=false,NearPlane=.12,FarPlane=650,FOV=66}})
    s:create("light",{name="Evening sun",rotation={-22,-51,0},fields={Type=0,Intensity=5,
        Ambient={.135,.155,.19},Diffuse={1,.765,.514},Specular={1,.86,.68},CastsShadows=true}})
    s:create("light",{name="Fissure",position={-9,7,-11},fields={Type=1,Intensity=17,
        Diffuse={1,.155,.018},Specular={1,.46,.19},Range=10,CastsShadows=false}})
    if kaiju.supports("save") then s:save("Cinder Fold") end
    return s:summary()
end
