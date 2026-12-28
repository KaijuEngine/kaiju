-- Lantern Pass. Run in a fresh project. With no step only the terrain draft is evaluated.
-- kaiju run docs/examples/automation/mesh_terrain_islands.lua --project DIR --allow-save --params '{"step":"material"}'
-- Repeat with step="save", then "compile", then "place" on a blank Stage.
-- For mapped cliff relief run mesh_terrain_island_rock.lua after the material step.
-- To regenerate this example's named sections in an existing Lantern Pass use
-- step="resculpt". Both save and resculpt accept height, a 64x64 row-major
-- linear grayscale mip (bytes) of the repeating 8 m rock displacement texture.
-- Set elevate=true for both save and place to lift the two high meadows
-- and add the portrait camera. Optionally run step="mist" on this Stage.
-- kaiju render --project DIR --target production --camera "Lantern portrait" --width 960 --height 1080 --out Pass.png
-- For matched views and a short camera move, see mesh_terrain_compare.lua.
local p,t,m = kaiju.params(),kaiju.terrain,kaiju.material
local look = "Content/Looks/LanternPass.material"
local path = "Content/Terrains/LanternPass.terrain"
if p.step=="material" then
    local d=m.open{preset="vertex-toon",compact=true}
    local patch=m.patch{revision=d.revision,edits={
        {op="settings",settings={name="Lantern Pass gouache"}},
        {op="set",id="layer.cel.shadow",value={.68,.77,.94}},
        {op="set",id="layer.cel.edge",value=.21},
        {op="layer.set",id="layer.cel",layer={amount=.42}},
        {op="layer.set",id="layer.highlight",layer={amount=.09}},
        {op="set",id="layer.rim.intensity",value=.035},
        {op="set",id="layer.rim.power",value=4.2},
    }}
    assert(m.validate{}.valid, "Check Material Studio graph")
    local profile=m.profile{}
    m.save{path=look,revision=patch.revision}
    return {instructions=profile.instructions}
end
if p.step=="mist" then
    kaiju.render.configure{stage=true,atmosphere={
        enabled=true,fogHeight=-30,fogDensity=.0035,fogFalloff=.16,fogStart=35,
        fogColor={.36,.52,.72},
        volumes={{center={26,-22,7},radius=23,color={.31,.48,.64},density=.085}}
    }}
    return kaiju.render.save{}
end
if p.step=="compile" or p.step=="place" then
    local d=t.open{path=path}
    if p.step=="compile" then return t.compile{revision=d.revision} end
    local s=kaiju.stage.current()
    local placed=t.place{revision=d.revision}
    local i=0
    for _,layer in ipairs(t.inspect().layers) do
        for _,op in ipairs(layer.operations) do
            if op.tool=="convert" then
                local rock=s:get(placed.root.."/section/"..i)
                rock.name=op.label
                i=i+1
            end
        end
    end
    assert(i==placed.sections,"The section layout changed")
    if #s:find("Pass overlook")==0 then
        s:create("camera",{name="Pass overlook",position={0,16,65},rotation={p.elevate and -10 or -14,0,0},
            fields={IsMainCamera=true,NearPlane=.1,FarPlane=420,FOV=45}})
    end
    if p.elevate and #s:find("Lantern portrait")==0 then
        s:create("camera",{name="Lantern portrait",position={12.8,39.37,89.85},rotation={-21.19,7.62,2.95},
            fields={IsMainCamera=false,NearPlane=.1,FarPlane=420,FOV=31.5}})
    end
    if #s:find("Ground")==0 then
        s:create("camera",{name="Ground",position={-1,-5.85,17.5},rotation={12,0,0},
            fields={IsMainCamera=false,NearPlane=.1,FarPlane=420,FOV=58}})
    end
    s:save()
    return {sections=i}
end

local pi,sin,cos,max,min=math.pi,math.sin,math.cos,math.max,math.min
local function clamp(x) return max(0,min(1,x)) end
local function mix(a,b,k)
    k=clamp(k)
    return {a[1]+(b[1]-a[1])*k,a[2]+(b[2]-a[2])*k,a[3]+(b[3]-a[3])*k,1}
end
local function tint(a,k) return {clamp(a[1]*k),clamp(a[2]*k),clamp(a[3]*k),1} end
local seed = 829
local function rand()
    seed=seed*16807%2147483647
    return seed/2147483647
end
local resculpt=p.step=="resculpt"
local d=resculpt and t.open{path=p.path or path} or t.create{name="LanternPass",empty=true}
local active=d.active
local plants=d.foliage
local edits,total={},0
local section
-- Transform each editable section once, after generating its local contours.
local function elevation(name)
    local pine=tonumber(name:match("^Wind pine (%d+)$"))
    if name=="Stone bridge buttress" then return 1.49,8.5*.49 end
    if name=="Spire of the dawn" then return .85,8+7.8*.15 end
    if name=="Beacon stack" then return .58,7.7+3*.42 end
    if name=="High garden" or name=="Sunlit thickets 1" or (pine and pine<=4)
        or name:match("^Hanging tooth [123]$") then return 1,8 end
    if name=="Pilgrim's rest" or name=="Sunlit thickets 3" or (pine and pine<=8)
        or name=="Hanging tooth 4" then return 1,7.7 end
end
local function flush()
    if p.elevate then
        for _,edit in ipairs(edits) do
            if edit.source then
                local scale,shift=elevation(edit.label)
                if scale then
                    for _,v in ipairs(edit.source.positions) do v[2]=v[2]*scale+shift end
                end
            end
        end
    end
    if resculpt then
        local patch={{op="select",name=section}}
        for _,edit in ipairs(edits) do
            patch[#patch+1]={op="update",targetLabel=edit.label,source=edit.source}
        end
        patch[#patch+1]={op="select",index=active}
        d=t.patch{revision=d.revision,edits=patch}
    else
        d=t.patch{revision=d.revision,edits=edits}
    end
    edits,total={},0
end
local function add(op) edits[#edits+1]=op end
local function layer(name)
    if resculpt then
        if section then flush() end
    elseif not section then
        add{op="layer",name=name}
    else
        add{op="add",name=name}
    end
    section=name
end
layer("Cloud sea")
if p.step=="save" then
    add{op="settings",material=m.open{path=look,compact=true}.id}
end
-- Each object is its own Mesh Terrain operation and becomes one editable Stage section.
local mesh
local heightScale,heightShift
local function object(name)
    if total>5600 then flush() end
    mesh={positions={},colors={},indices={}}
    if p.elevate then heightScale,heightShift=elevation(name) end
    add{op="tool",tool="convert",label=name,source=mesh}
end
local function vert(x,y,z,c)
    local i=#mesh.positions
    mesh.positions[i+1],mesh.colors[i+1]={x,y,z},c
    total=total+1
    return i
end
local function tri(a,b,c)
    local idx=mesh.indices
    local i=#idx
    idx[i+1],idx[i+2],idx[i+3]=a,b,c
end
local function quad(a,b,c,d)
    tri(a,b,c)
    tri(a,c,d)
end
local function strip(a,b,n)
    for i=0,n-1 do
        local j=(i+1)%n
        quad(a+i,a+j,b+j,b+i)
    end
end
local function cap(center,ring,n,up)
    for i=0,n-1 do
        local j=(i+1)%n
        if up then tri(center,ring+j,ring+i) else tri(center,ring+i,ring+j) end
    end
end

-- A painted horizon behind several depth-separated groups of cloud volumes.
local haze={.39,.625,.79}
local blue={.065,.238,.465}
local white={.87,.90,.94}
local function sky(x,y)
    local c=mix(haze,blue,clamp((y+108)/110)^1.39)
    if y < -108 then c=mix(haze,white,(-y-108)/100) end
    return mix(c,{.99,.81,.64},.045*clamp((55-x)/145))
end
object("Blue hour")
for j=0,32 do
    local y=-240+j*15
    for i=0,12 do
        local x=-360+i*60
        local f=vert(x,y,-190,sky(x,y))
        if j>0 and i>0 then quad(f-14,f-13,f,f-1) end
    end
end
-- Treetops and low vegetation.
local function lobe(x,y,z,rx,ry,rz,dark,light,n,rows,rough)
    local top=vert(x,y+ry,z,tint(light,1))
    local ring
    for j=1,rows-1 do
        local a=pi*j/rows
        local f=#mesh.positions
        for i=0,n-1 do
            local b=2*pi*(i+.26*j)/n
            local u,v,w=cos(b)*sin(a),cos(a),sin(b)*sin(a)
            local r=1+(rand()-.5)*rough
            local shade=.45+.52*v-.51*u+.06*w+(rand()-.5)*rough
            vert(x+rx*r*u,y+ry*r*v,z+rz*r*w,mix(dark,light,shade))
        end
        if ring then strip(ring,f,n) else cap(top,f,n,true) end
        ring=f
    end
    cap(vert(x,y-ry,z,tint(dark,1)),ring,n,false)
end
-- One continuous cloud shell per bank. Rings run from the near face to
-- the far face across a scalloped outline. The warm wash wraps around
-- the sunward side of each billow, cooling into the shadow underneath.
local function bank(name,x,y,z,r,aspect,phase,mist,tile)
    object(name)
    mesh.uvs={}
    local n,rows=108,18
    local puffs={}
    for i=1,29 do
        local a=i*2.39996+phase
        local k=i<=17 and .76+.061*cos(3*a+phase)+.08*sin(5*a) or .39
        local size=.30+.065*sin(7.35*i+phase)+.051*cos(11.2*i)
        puffs[i]={k*cos(a),k*sin(a),size}
    end
    local function cloud(u,v,w)
        local lit=clamp(.44+.4*v-.22*u+.09*sin(6*u+phase+sin(5*v)))
        local wx,wy,wz=x+r*aspect*u,y+r*(v+.18*u),z+.32*r*w
        -- Continue the horizon gradient over the thin edges. Match the
        -- backdrop's angular height from the overlook above the meadows.
        local reach=276/(86-wz)
        local c=sky(10+(wx-10)*reach,36+(wy-36)*reach)
        local wash=mix({.12,.16,.24},{1,.82,.52},lit)
        c=mix(c,wash,.35*(1-mist)*w^4)
        -- Preserve local lighting if the bank is moved or scaled in Stage.
        -- The upper half of each atlas tile is the sunlit side.
        c[4]=.5
        mesh.uvs[#mesh.uvs+1]={.5*(tile%2+.5+u/3),.5*(math.floor(tile/2)+.5-v/3)}
        return vert(wx,wy,wz,c)
    end
    -- Intersect each radial sweep with the outer envelope of the puffs.
    local outline={}
    for i=0,n-1 do
        local a=2*pi*i/n
        local u,v=cos(a),sin(a)
        local rim=.65
        for _,b in ipairs(puffs) do
            local reach=b[3]^2-(u*b[2]-v*b[1])^2
            if reach>0 then rim=max(rim,u*b[1]+v*b[2]+math.sqrt(reach)) end
        end
        rim=rim+.035
        outline[i]={u*rim,v*rim}
    end
    local front=cloud(0,0,1)
    local ring
    for j=1,rows do
        local theta=pi*j/(rows+1)
        local f=#mesh.positions
        for i=0,n-1 do
            local p=outline[i]
            cloud(p[1]*sin(theta),p[2]*sin(theta),cos(theta))
        end
        if ring then strip(f,ring,n) else cap(front,f,n,false) end
        ring=f
    end
    cap(cloud(0,0,-1),ring,n,true)
    -- Jump 3,918 draws (the previous bank) to keep scatter reproducible.
    seed=seed*1246337957%2147483647
end
-- Keep the banks behind even the far crags. A narrow gap between each
-- bank and the horizon keeps their colors aligned as the viewer moves.
bank("High anvil",36.4,-8.3,-173,27.5,1.38,1.4,.012,0)
bank("Copper dawn",-80.1,9.6,-167,16,1.66,4.8,.08,1)
bank("South wind",-103.6,-113.4,-169,31.2,1.37,2.4,.26,2)
bank("Sea of mist",-1.6,-153,-160,45.4,2.25,5.3,.36,3)

local warm,purple,deep={1,.61,.36},{.18,.19,.24},{.022,.029,.058}
local jade,grass,lime={.011,.047,.017},{.142,.244,.021},{.48,.57,.048}
local function stone(sun,t)
    return mix(mix(deep,purple,.42+.58*sun),warm,sun^1.9*(.56+.44*t))
end
local function smooth(t)
    t=clamp(t)
    return t*t*(3-2*t)
end
-- A narrow band of afternoon light grazes the west faces. Shadow values
-- depend on the orientation of the folds, even on the unlit paint preset.
local function cliffColor(u,v,fold,crack,shelter)
    local sun=smooth((.015-.87*u-.18*v+.32*fold)/.58)
    local c=mix(deep,purple,clamp(.64+.42*fold-.36*crack))
    c=mix(c,warm,sun)
    return tint(c,(1-.52*crack)*(1-.70*shelter))
end
-- A common band of grazing light on both surfaces of the arch joint.
-- Carry the same sunlit facets across the seam of the independent sections.
local function archLight(c,x,y,z,amount)
    if amount<=0 then return c end
    local d=x-.22*z+11.36+.06*sin(.86*y)
    local sun=smooth((.22-d)/.52)
    local face=mix({.018,.022,.068},{1,.57,.32},sun)
    local flake=clamp(2.7*cos(6*d+.45*y))
    return mix(c,tint(face,.78+.22*flake+.13*sin(11*d+.61*y)),amount)
end
-- Same two world-space projections as the cliff material. Wrap at texel
-- centers, including negative coordinates and the seam of the last column.
local height=p.height
if height then assert(#height==4096,"Expected 64x64 height samples") end
local function heightAt(x,y)
    local u,v=x*8-.5,y*8-.5
    local i,j=math.floor(u),math.floor(v)
    local a,b=u-i,v-j
    local l,r=i%64+1,(i+1)%64+1
    local s,t=j%64*64,(j+1)%64*64
    local top=height[s+l]*(1-a)+height[s+r]*a
    local bottom=height[t+l]*(1-a)+height[t+r]*a
    return (top*(1-b)+bottom*b)/255-.5
end

-- Zipper two closed contours, stepping to the next angle on either ring.
-- This lets the taper shed samples without cracks or long fans at the tip.
local function join(a,n,b,m)
    local i,j=0,0
    while i<n or j<m do
        if (i+1)*m <= (j+1)*n then
            tri(a+i%n,a+(i+1)%n,b+j%m)
            i=i+1
        else
            tri(a+i%n,b+(j+1)%m,b+j%m)
            j=j+1
        end
    end
end
local function displace(x,y,z,u,v,rx,rz,relief)
    if not height or relief<=0 then return x,z end
    if heightScale then y=y*heightScale+heightShift end
    local nx,nz=u/rx,v/rz
    local w=nx*nx/(nx*nx+nz*nz)
    local h=.08*relief*(w*heightAt(z,y)+(1-w)*heightAt(x,y))
    return x+h*u,z+h*v
end

-- Spend a fixed triangle budget on connected, tapering rock spires.
-- Negative height grows stalactites down from the ledge.
local function spire(x,y,z,rx,rz,h,lean,n,samples,phase,style)
    local rows=math.floor(1.45*samples/n+.5)
    local bridge,ledge,foot=style=="bridge",style=="ledge",style=="foot"
    local base=h>0 and .82 or 1
    local first,ring,count
    local function budget(j)
        local t=j/rows
        local bias=(bridge or ledge or foot) and .14 or .38
        return math.floor(samples*t*(1+bias-bias*t)+.5)
    end
    for j=1,rows do
        local f=#mesh.positions
        local m=budget(j)-budget(j-1)
        local t=(j-1)/(rows-1)
        local relief=1-smooth((t-.83)/.17)
        local radius=base*(1-.37*t)*(1-.38*t)^2
        local shift=0
        if bridge then
            -- Seat the upper end inside the arch. A waisted column grows
            -- back out to meet the overhang instead of ending in a cone.
            radius=.67+.39*(1-t)^2+.22*smooth((t-.59)/.37)
            shift=-6.6*smooth(t)+.68*sin(2*pi*t)
        elseif ledge then
            -- A broad ramp merging into the foot, with a second, broken
            -- shelf of rock rising toward its scrub-covered flat top.
            radius=.93+.65*(1-t)^2-.16*smooth((t-.53)/.05)+.14*smooth((t-.82)/.08)
            shift=1.7-.32*sin(t*2.7)
        elseif foot then
            radius=.18+1.08*(1-t*t)
        elseif h<0 then
            radius=(1-.59*t)*(.91-.23*smooth((t-.31)/.07)-.11*smooth((t-.78)/.07))
                *(1-.74*smooth((t-.85)/.17))
            if h < -15 then shift=2.1*smooth(t/.27) end
        else
            radius=radius*(1-.20*smooth((t-.54)/.07)-.22*smooth((t-.86)/.11))
        end
        for i=0,m-1 do
            local a=2*pi*i/m
            local u,v=cos(a),sin(a)
            local twist=a+.028*sin(6*t+phase)+phase
            local wide=sin(3*twist+.17*sin(6*t))+.45*sin(5*twist-1.3*t)
            local split=(.5+.5*sin(7*twist+cos(2*twist)+t))^3
            local shoulder=.51+.16*sin(2*a+phase)
            local ledges=.21*(1-smooth((t-shoulder)/.047))+.13*(1-smooth((t-.28)/.05))
            local chip=clamp(2.2*sin(3*a+phase+t*9))*smooth((t-.1)/.08)
            local r=radius*(1+relief*(.16*wide-.13*split+.069*chip+ledges))
            local face=clamp(.5+2.9*cos(6*a+phase+1.1*t))
            if bridge then
                local shoulder=clamp((.55+.15*sin(3*a)-t)*25)
                r=r*(1-.29*max(0,u)+(.09+.08*shoulder)*(face-.68)-.11*chip)
            end
            if ledge then r=radius*(1+.13*wide-.082*split+.055*chip) end
            local X=x+lean*t+rx*r*u
            if bridge then X=X+min(0,u)*1.05*smooth((t-.45)/.27) end
            local Y=y+h*(t+(ledge and 0 or .023*u*t+.012*wide*t))
            local Z=z+rz*r*v+shift
            X,Z=displace(X,Y,Z,u,v,rx,rz,relief)
            local shade=bridge and smooth((t-.12)/.29)*smooth((u+.65)/.64) or 0
            local fold=.76*wide+.29*cos(8*twist)+.19*chip
            if bridge then fold=fold+.67*smooth((t-.54)/.24) end
            local c=cliffColor(u,v,fold,split,shade)
            c=tint(c,.75+.31*face+.09*chip)
            if bridge then
                local worldY=heightScale and Y*heightScale+heightShift or Y
                c=archLight(c,X,worldY,Z,smooth((t-.42)/.24))
            end
            if ledge then c=tint(c,.73+.21*chip) end
            if h>0 and not ledge then
                local grassLine=.13+.085*wide+.036*cos(3*a)
                if style=="near" then grassLine=grassLine+.046-.085*u end
                c=mix(c,{.071,.132,.026},1-smooth((t-grassLine+.07)/.15))
            end
            if foot then c=mix(c,{.069,.112,.028},.64+.24*wide) end
            if ledge and j==rows then c={.065,.115,.027,1} end
            c[4]=1-relief
            vert(X,Y,Z,c)
        end
        if ring then
            if h>0 then join(f,m,ring,count) else join(ring,count,f,m) end
        else
            first=f
        end
        ring,count=f,m
    end
    local endY=ledge and y+h or y+h*(h<0 and 1.048 or 1.023)
    local endZ=z+(bridge and -6.6 or ledge and 1.7-.32*sin(2.7) or h < -15 and 2.1 or 0)
    cap(vert(x+lean,endY,endZ,mesh.colors[ring+1]),ring,count,h>0)
    cap(vert(x,y-h*.002,z+(ledge and 1.7 or 0),mesh.colors[first+1]),first,budget(1),h<0)
end
-- Vertical, chiseled stone ribs follow a drifting centerline. Material color
-- catches afternoon light from the left and cools toward the cloud layer.
local function pillar(x,y,z,rx,rz,h,lean,style,n,samples)
    local first,ring,phase=nil,nil,rand()*2*pi
    if samples then
        spire(x,y,z,rx,rz,h,lean,n,samples,phase,style)
        -- Keep the existing seed for all subsequent placements.
        for i=1,22*n do rand() end
        return
    end
    -- Offset the opposing ridges at different heights. Narrow peaks
    -- catch a strip of light above broad, mist-covered shoulders.
    -- Extend only the bottom ring so the crags run beneath the mist
    -- when seen from above without changing their exposed silhouettes.
    local foot=y-120
    local profile={1.38,1.01,.74,.50,.43,.215,.055}
    local faces={}
    for i=1,n do faces[i]=.78+.42*rand() end
    for j=0,6 do
        local t=j/6
        local taper=profile[j+1]*(1+.18*sin(j*1.89+phase))
        local drift=.084*sin(j*2.67+phase)*sin(pi*t)
        local f=#mesh.positions
        for i=1,n do
            local a=2*pi*i/n
            local u,v=cos(a),sin(a)
            local radius=taper*faces[i]*(.84+.32*rand())
            local l=clamp(.16-.91*u-.15*v+.26*sin(i*15.3+phase))
            local c
            if style=="mist" then
                c=mix({.13,.25,.39},haze,1.03-.68*t*t+.11*l)
            else
                c=mix({.051,.105,.19},haze,.89-.85*t^1.71+.11*l)
            end
            local height=t+.057*rand()+.022*u*t+.031*sin(i*1.21+phase)*sin(t*pi)
            c=mix(c,white,.76*clamp((-y-h*height-47)/30))
            if j==0 then c=mix(c,haze,.7) end
            vert(x+rx*(radius*u+drift)+lean*t,(j==0 and foot or y)+h*height,z+rz*radius*v,c)
        end
        if ring then strip(f,ring,n) else first=f end
        ring=f
    end
    cap(vert(x+lean,y+h*1.06,z,mesh.colors[ring+1]),ring,n,true)
    cap(vert(x,foot-.03*h,z,mesh.colors[first+1]),first,n,false)
end
layer("The blue divide")
for i,pillarSet in ipairs({
    {-41,-63,-65,9,7,48,1,"mist"},{-29,-65,-54,7,6,52,3,"mist"},
    {5,-74,-91,14,9,54,-1,"mist"},{19,-65,-105,13,8,45,1,"mist"},
    {-8,-77,-62,12,8,65,4,"far"},{7,-63,-51,6,7,39,-3,"far"},
    {-29,-59,-9,6,6,52,3,"far"},{31,-60,-28,8,6,49,-4,"far"},
    {24,-67,-35,4,5,47,-2,"far"},{-15,-65,-24,5,5,42,1,"far"}
}) do
    local a=pillarSet
    object("Distant crags "..i)
    pillar(a[1],a[2],a[3],a[4],a[5],a[6],a[7],a[8],15)
    for j=1,4 do
        pillar(a[1]+a[4]*(rand()*1.8-.9),a[2],a[3]+rand()*4,
            a[4]*.44,a[5]*.46,a[6]*(.72+rand()*.28),a[7],a[8],8)
    end
end

-- Extend the canyon out past the portrait framing for widescreen Play.
local savedSeed=seed
for i,a in ipairs({
    {-67,-85,-53,16,11,87,-6},{-48,-74,-36,9,7,61,2},
    {-38,-60,-12,6,5,41,4},{-39,-85,1,10,9,76,-2},
    {55,-64,-54,13,12,58,1},{39,-64,-24,8,6,51,4},
    {51,-60,-8,9,7,63,-5},{42,-60,-5,7,6,49,0}
}) do
    object("Outer pinnacles "..i)
    local style=i%2==0 and "mist" or "far"
    pillar(a[1],a[2],a[3],a[4],a[5],a[6],a[7],style,16)
    for j=1,5 do
        pillar(a[1]+a[4]*(rand()*2.8-1.4),a[2],a[3]+rand()*6,
            a[4]*.54,a[5]*.57,a[6]*(.61+rand()*.33),a[7],style,10)
    end
end
seed=savedSeed

local function turf(x,z,y)
    return y+.12*sin(.7*x+.36*z)+.08*sin(1.45*z-.32*x)+.025*cos(3*x-2.4*z)
end

-- Leave the foliage mask and all interpolated threshold crossings intact.
-- Deepen the cool shadow only where every incident triangle is unplanted.
local function meadowShade()
    local edges,idx,c={},mesh.indices,mesh.colors
    for i=1,#idx,3 do
        local a,b,d=idx[i]+1,idx[i+1]+1,idx[i+2]+1
        if c[a][2]>=.13 or c[b][2]>=.13 or c[d][2]>=.13 then
            edges[a],edges[b],edges[d]=true,true,true
        end
    end
    for i,v in ipairs(mesh.positions) do
        if not edges[i] then
            local light=.39+.07*sin(.94*v[1]+.71*v[3])+.03*cos(2.7*v[3])
            c[i][2]=c[i][2]*light
        end
    end
end

local function mesa(name,x,y,z,rx,rz,depth,drift,n,wallSamples,arch)
    object(name)
    local rim,ring,flute,phase=nil,nil,{},rand()*5
    for i=1,n do flute[i]=rand() end
    local function profile(i)
        local a=2*pi*i/n
        local k=.985+.037*sin(5*a+phase)+.051*sin(3*a)+.018*sin(13*a)+.075*(flute[i]-.5)
        return k*cos(a),k*sin(a)
    end
    -- Concentric terrace rings keep silhouettes jagged without cutting the trail.
    local center=vert(x,turf(x,z,y),z,tint(grass,1))
    for j=1,13 do
        local f=#mesh.positions
        for i=1,n do
            local u,v=profile(i)
            local t=j/13
            local px,pz=x+rx*u*t,z+rz*v*t
            local lit=.47-.4*u*t+.26*sin(.53*px+.29*pz)+.1*cos(1.3*px)-.18*rand()
            local c=mix(grass,lime,lit)
            if y<0 then
                local off=math.sqrt(((px+1)/11)^2+((pz-6)/6)^2)
                c=mix(c,{.019,.055,.028},clamp(6*(1.05-off)+.21*sin(px)))
            elseif x<0 then
                c=mix(c,{.016,.049,.021},clamp(1.7-(pz+3)*.33)*clamp((px+12)*.4))
            end
            if j==13 then c=mix(c,jade,.45*flute[i]) end
            c=tint(c,.80+.2*rand())
            -- Compress the sunlit yellows around the existing grass mask
            -- threshold so the 0.13 foliage boundary stays in place.
            local shadow=smooth((.21-c[2])/.16)
            local meadow=mix({.27,.32,.021},{.018,.059,.028},shadow)
            c[1]=.66*c[1]+.34*meadow[1]
            c[2]=.13+(c[2]-.13)*(x>0 and .58 or .72)
            c[3]=.55*c[3]+.45*meadow[3]
            if y<0 then
                c[1]=c[1]*(.56+.3*shadow)
                c[2]=.13+(c[2]-.13)*.41
                c[3]=c[3]*(.62+.65*shadow)
            end
            vert(px,turf(px,pz,y),pz,c)
        end
        if ring then strip(ring,f,n) else cap(center,f,n,true) end
        ring=f
    end
    if y<0 then meadowShade() end
    rim=ring
    -- A single welded shell from the meadow edge to the tip. Keep the
    -- original terrace triangulation and spend the old rib triangles on
    -- the wall itself, preserving the scatter seeds of downstream faces.
    local rows,full=28,17
    local fork=x>0
    local count=n
    local remaining=wallSamples-full*n
    local tailRows=rows-full
    local function tail(k) return math.floor(remaining*k*(k+1)/(tailRows*(tailRows+1))+.5) end
    for j=1,rows do
        local f=#mesh.positions
        local m=j<=full and n or tail(rows+1-j)-tail(rows-j)
        local t=j==1 and .014 or .98*(j/rows)^1.16
        local rimBlend=1-smooth(t/.19)
        local relief=smooth((t-.014)/.14)*(1-smooth((t-.76)/.24))
        local mask=smooth((depth*t-.08)/.46)
        local taper=(1-t^1.72)^1.12
        local shift=t
        if arch then
            taper=(1-t)^.83*(1-.39*smooth((t-.11)/.24))
            shift=smooth(t/.6)
        elseif fork then
            taper=(1-t^2)^.76*(1-.24*smooth((t-.35)/.10)-.26*smooth((t-.64)/.16))
            shift=smooth((t-.13)/.47)-.18*smooth((t-.63)/.24)
        end
        for i=1,m do
            local a=2*pi*((i-1)/m+1/n)
            local u,v=cos(a),sin(a)
            local top=mesh.positions[rim+(i-1)%n+1]
            local px=.985+.037*sin(5*a+phase)+.051*sin(3*a)+.018*sin(13*a)
            if rimBlend>0 then px=px+.075*(flute[i]-.5)*rimBlend end
            -- Beds roll gently across the vertical grain. Broad buttresses
            -- carry shallower seams that disappear into the rounded base.
            local bed=t*19+1.4*sin(3*a+phase)+.85*cos(5*a-3*t)
            local grain=a+.043*sin(5*t+phase)+.026*sin(3*a-7*t)
            local major=sin(7*grain+phase+.8*sin(3*a))+.53*cos(11*grain-2*t)
            local seam=(.5+.5*cos(17*grain+1.35*sin(7*a+phase)+.35*sin(bed)))^3
            local breakLine=.28+.13*cos(4*a+phase)
            local shelf=.067*smooth((breakLine-t)/.045)-.063*smooth((t-breakLine-.32)/.04)
            local chip=clamp(sin(bed*1.45+3*a)*2.4)
            local fissure=fork and smooth((.21-math.abs(u+.35-.14*t))/.18)*max(0,v) or 0
            local block=clamp(.5+2.8*cos(12*a+phase+.43*bed))
            local edge=clamp(.5+3*sin(9*a-1.73*t+phase))
            local rock=.067*major-.086*seam+.013*sin(bed)+.029*chip+shelf-.22*fissure
                +.069*(block-.67)+.092*(edge-.59)
            local radius=(j==1 and .995 or taper)*(px+relief*rock)
            if arch then
                -- Keep the western wall steep behind the arch, recessing
                -- the eastern wall to open the view between the columns.
                local west=max(0,-u)*smooth((t-.17)/.32)
                local chisel=clamp(.5+1.7*cos(16*a+5.1*t+phase))
                radius=radius*(1+relief*(.11*west-.17*max(0,u)+.08*(chisel-.58)))
            elseif fork then
                radius=radius*(1-relief*(.10+.28*max(0,-u)))
            end
            local X=x+drift*shift+rx*radius*u
            local Y=y+(top[2]-y)*rimBlend-depth*t
            local Z=z+rz*radius*v+(arch and t*3.8 or 0)
            X,Z=displace(X,Y,Z,u,v,rx,rz,relief)
            local fold=.89*cos(7*grain+phase)+.57*cos(13*grain)+.36*sin(23*grain)+.35*chip
            local shade=fissure
            if arch then
                local join=smooth((t-.22)/.34)
                local west=smooth((X+12.4)/2.2)
                fold=fold*(1-.61*join)+join*(.77-1.87*west)
                shade=smooth((t-.04)/.24)*((1-join)*smooth((u+.41)/.48)+join*west)
            end
            local c=cliffColor(u,v,fold,seam,shade)
            c=tint(c,.58+.12*cos(bed)+.08*chip+.19*block+.24*edge)
            if arch then c=archLight(c,X,Y+(heightShift or 0),Z,smooth((t-.26)/.25)) end
            c=mix(c,{.13,.26,.42},.27*smooth((t-.66)/.34))
            c=mix(mix(jade,grass,.37*(1-u)),c,mask)
            c[4]=1-mask
            vert(X,Y,Z,c)
        end
        join(ring,count,f,m)
        ring,count=f,m
    end
    cap(vert(x+drift,y-depth*1.01,z+(arch and 3.8 or 0),{.054,.09,.14,0}),ring,count,false)
    -- Keep the original random stream for moss distribution, the next
    -- meadow and the rest of the scene (ten old rows, two draws per vertex).
    for i=1,20*n do rand() end
    local keep=seed
    local patch=rand()*pi
    for i=1,n do
        local b=mesh.positions[rim+i+n]
        local _,v=profile(i)
        local moss=sin(i*.47+patch)+.48*sin(1.19*i)+.49*flute[i]>1.09
        if moss and v>-.25 then
            for j=1,3 do
                local h=.08+.66*rand()^3
                -- Root each clump along an actual rim edge, so small
                -- lobes never hang loose beside a recessed cliff.
                local k=rand()-.5
                local edge=mesh.positions[rim+n+1+(i+(k<0 and -2 or 0))%n]
                k=math.abs(k)
                lobe(b[1]+k*(edge[1]-b[1]),b[2]+k*(edge[2]-b[2])-.46*h,
                    b[3]+k*(edge[3]-b[3]),h*.47,h,h*.38,
                    jade,tint(grass,.24+.4*rand()),6,3,.61)
            end
        end
    end
    seed=keep
end

layer("Lantern Pass")
mesa("High garden",-8,7.8,-2,11.5,7.7,12,-3.6,102,2310,true)
local garden=mesh
mesa("The wayfarer",-3.5,-7.5,10,13.4,8.8,27,1.3,114,2572)
local meadow=mesh
mesa("Pilgrim's rest",15.8,3,-6,6,4.3,35,1.64,73,1692)
local beacon=mesh
object("Spire of the dawn")
pillar(-10.63,7.2,-4,2.64,2.75,15.6,-.14,"near",30,392)
pillar(-8.33,7.2,-4.4,2.22,2.34,12.6,.08,"near",21,329)
pillar(-6.7,7.2,-4,1.89,2,10.8,-.14,"near",14,242)
pillar(-12.3,7.3,-4.5,2.96,2.5,4.8,.5,"near",16,284)
for i=1,12 do
    pillar(-14+rand()*10,7.2,-4+rand()*2.4,1.1,1.2,1.5+rand()*5.5,.5,"near",8,56)
end
object("Beacon stack")
pillar(15.2,2.8,-6.8,1.6,1.5,4.9,.15,"near",14,209)
pillar(14.4,2.8,-6.3,1.3,1.35,2.6,-.08,"near",11,77)
object("Stone bridge buttress")
pillar(-9,-8.5,5,3.72,3.44,14.5,-1.4,"bridge",25,354)
local ledgeFirst=#mesh.positions+1
pillar(-8.55,-8.5,4.1,2.15,1.85,6.55,1.54,"ledge",19,297)
local ledgeTop=#mesh.positions-1
for j=1,15 do
    local a=2*pi*j/15
    pillar(-9+3.4*cos(a),-8.04,5+3.6*sin(a),1,1,.95+rand()*1.12,-cos(a)*.45,"foot",9,63)
end
local bridge=mesh
-- Hanging teeth on the lee side of the overhang.
for i,a in ipairs({
    {-15.6,7.42,.5,2.1,5.1,292},{-1.85,7.42,2.1,2.30,8.88,215},
    {.2,7.42,-2,1.8,5.8,280},{13,2.62,-5.52,1.92,24,303}
}) do
    object("Hanging tooth "..i)
    local x,y,z,r,h,samples=a[1],a[2],a[3],a[4],a[5],a[6]
    pillar(x,y,z,r,r*.93,-h,-1,"near",16,samples)
end
-- The warm ribbon sits just above the meadow and follows its undulations.
object("Ochre trail")
local function trail(z) return -2+2.25*sin(.53*z-.4)+.31*(12-z) end
local function tread(z)
    local bend=sin(z*1.43)
    return trail(z)+.22*bend+.12*sin(z*3.28)-.15*bend^9
end
-- Project onto the actual terrace triangles. At either end the analytic
-- turf extends past the cliff edge, so taper the tread inside the rim.
local function ground(x,z)
    -- Every ring shares the same radial lines. Search just one spoke.
    local n,ix,pts=114,meadow.indices,meadow.positions
    local angle=math.atan((z-10)/8.8,(x+3.5)/13.4)
    local spoke=(math.floor(angle*n/(2*pi))-1)%n
    for j=0,24 do
        local k=1+3*(j==0 and spoke or n+2*(math.floor((j-1)/2)*n+spoke)+(j-1)%2)
        local a,b,c=pts[ix[k]+1],pts[ix[k+1]+1],pts[ix[k+2]+1]
        local ax,az,bx,bz=a[1]-c[1],a[3]-c[3],b[1]-c[1],b[3]-c[3]
        local u,v=x-c[1],z-c[3]
        local det=ax*bz-az*bx
        local l,r=(u*bz-v*bx)/det,(ax*v-az*u)/det
        if l>=0 and r>=0 and l+r<=1 then
            return a[2]*l+b[2]*r+c[2]*(1-l-r)
        end
    end
    error("The trail left its terrace")
end
seed=7584
for i=0,92 do
    local z=3.45+i*.155
    local x=tread(z)
    local r=(.70+.15*sin(z*1.98)+.09*cos(z*4.5))*clamp(.24+i/7)*clamp((98-i)/8)
    local center=ground(x,z)
    local sun=smooth((z-9.7)/3)+.15*(.5+.5*sin(z*2.4))^4
    for j=-1,1 do
        -- Scalloped banks alternate between loose gravel and sharp cutbacks.
        local lip=.96+.22*cos(3.91*z+j)+.42*(rand()-.5)
        local a=x+j*r*lip
        local sand=mix({.31,.173,.102},{.96,.49,.225},sun)
        local c=tint(sand,.93+.18*rand()-.32*math.abs(j)*rand())
        local y=center
        if j~=0 then
            y=ground(a,z)
            -- A wide triangle can cut through a hump in the meadow.
            local rise=ground((a+x)*.5,z)-(y+center)*.5
            y=y+max(-.017,min(.024,1.6*rise))
        end
        local f=vert(a,y+.028,z,c)
        if j> -1 and i>0 then quad(f-4,f-1,f,f-3) end
    end
end

-- Flush all rock contours into world space before planting on their faces.
if not resculpt then flush() end
layer("Windbreaks")
local shade={.005,.031,.022,1}
local leaf={.027,.125,.055}
local tip={.202,.314,.066}
local function tree(i,x,y,z,h)
    object("Wind pine "..i)
    local base=turf(x,z,y)-.09
    local lean=.075+.12*rand()
    -- A flared root, a slight kink and a narrow upper trunk.
    for j=0,6 do
        local t=j/6
        local r=h*(.036-.021*t+.047*(1-t)^9)
        for k=1,7 do
            local a=2*pi*k/7
            local bark=mix({.017,.014,.025},{.23,.113,.047},.28-.46*cos(a)-.31*t)
            vert(x+r*cos(a)-h*(lean*t+.035*sin(7*t)),base+h*.86*t,z+r*sin(a),bark)
        end
        if j>0 then strip(7*j,7*j-7,7) end
    end
    cap(vert(x,base,z,shade),0,7,false)
    cap(vert(x-lean*h,base+h*.89,z,shade),42,7,true)
    -- Dark lower boughs with smaller, ragged sunlit tufts on the windward side.
    local spread=.80+.36*rand()
    for j=0,6 do
        local a=2*pi*j/6+.4*sin(i)
        local r=h*(j==0 and .41 or .19+.15*rand())
        local arm=j==0 and 0 or h*(.26+.12*rand())
        local cx=x-lean*h+arm*cos(a)*spread
        local cy=base+h*(j==0 and 1.02 or .66+.30*rand()-.05*cos(a))
        local sun=mix(leaf,tip,(cy-base)/h-.46*cos(a)-.16)
        lobe(cx,cy,z+arm*sin(a),r*spread,r*(.58+.38*rand()),r*.85,shade,sun,8,5,.56)
    end
end
for i,a in ipairs({
    {-16.6,7.8,-.4,1.52},{-15.5,7.8,-.2,.72},{-2.8,7.8,-4,1.8},{-1.25,7.8,-3.5,1.1},
    {13.0,3,-6.7,1.38},{17.1,3,-5.4,1.39},{18.35,3,-5.7,.92},{19.65,3,-6.7,1.13},
    {-11,-7.5,10.8,1.66},{-9.6,-7.5,11.6,.82},{-4.7,-7.5,9.2,1.52},
    {6.35,-7.5,8.45,1.62},{7.7,-7.5,8.7,1.19},{5.1,-7.5,6.8,.94}
}) do tree(i,a[1],a[2],a[3],a[4]) end
for i,a in ipairs({{-8,7.8,-2,11,6.9},{-3.5,-7.5,10,12,8},{15.8,3,-6,5.3,4.1}}) do
    object("Sunlit thickets "..i)
    local function clearing()
        local x,z
        repeat
            local u,k=2*pi*rand(),.33+.61*rand()
            x,z=a[1]+cos(u)*a[4]*k,a[3]+sin(u)*a[5]*k
        until i~=2 or math.abs(x-trail(z))>1.24
        return x,z
    end
    -- Root each spray on a triangle of the sculpted wall. Drift along
    -- the face, widening at the rim and splitting into fine tendrils.
    local function ivy(surface,n,spoke,rows,count,width,drift)
        local pts=surface.positions
        local lift=pts[1][2]-turf(a[1],a[3],a[2])
        for j=1,count do
            local q=(j-1)/count
            local t=rows*(q+.025*sin(17*q))
            local s=spoke+drift*q+(.91-.76*q)*sin(j*2.4)+.48*sin(9*q)
            local id=1+n*(12+math.floor(t))+math.floor(s)
            local u,v=s%1,t%1
            local a,b,c=pts[id],pts[id+1],pts[id+n]
            if u+v>1 then
                a,b,c=pts[id+n+1],c,b
                u,v=1-u,1-v
            end
            local anchor=mix(mix(a,b,u/(1-v)),c,v)
            local r=width*(.6+.74*rand())*(1-.77*q)*(.87+.23*cos(11*q))
            local sun=mix(leaf,tip,.54*rand()*(1-q))
            lobe(anchor[1],anchor[2]-lift,anchor[3],r,r*(1.2+rand()),r,shade,sun,6,3,1)
        end
    end
    -- Trade scattered upper shrubs for clumps on the rock. Keep each
    -- section's triangle budget stable so the grass keeps its scatter IDs.
    if i==1 then
        ivy(garden,102,45,8,17,.52,-2)
        ivy(garden,102,44,5,11,.43,1)
        ivy(garden,102,23,6,10,.44,1.6)
        ivy(garden,102,22,3,6,.37,2)
        ivy(garden,102,12,4,8,.35,-1.7)
    elseif i==3 then
        ivy(beacon,73,29,6,24,.45,-3.1)
        ivy(beacon,73,28,4,16,.37,-3.7)
        ivy(beacon,73,12,3,12,.38,1.9)
    else
        -- Root the scrub on the shelf, curling over the right edge.
        local pts=bridge.positions
        local top=pts[ledgeTop]
        for j=1,23 do
            local q=(j-1)/22
            local x=top[1]-1.23+2.84*sin(1.86*q)
            local y=top[2]+.11-3.05*q^4
            local z=top[3]+.23+.34*sin(4*q)+.39*cos(j*2.4)
            if q>.58 then
                local nearest,anchor=math.huge
                for k=ledgeFirst,ledgeTop-1 do
                    local v=pts[k]
                    local d=(x-v[1])^2+(y-v[2])^2+(z-v[3])^2
                    if d<nearest then nearest,anchor=d,v end
                end
                x,y,z=anchor[1],anchor[2],anchor[3]
            end
            local r=(.35+.53*rand())*(1-.55*q^3)
            lobe(x,y,z,r,r*(.94+rand()),r,shade,mix(leaf,tip,.25*rand()),6,3,.83)
        end
        -- Low stones, breaking through the trail at the inside of the bends.
        for j=1,10 do
            local z=({9.4,13.6,16.05})[j%3+1]+(rand()-.5)*.96
            local x=tread(z)+(z>15 and -.46 or .49)+.31*(rand()-.5)
            local r=.053+.101*rand()
            local c=mix({.22,.125,.068},{.74,.44,.18},rand())
            lobe(x,ground(x,z)+.024,z,r,.39*r,.68*r,shade,c,6,3,.46)
        end
    end
    for j=1,(i==2 and 25 or 13) do
        local x,z=clearing()
        local y,r=turf(x,z,a[2]),.08+.23*rand()^3
        if i==2 and j<=18 then
            local u=1+1.95*rand()
            x,z=-9+4.26*cos(u),5+4.1*sin(u)
            y,r=turf(x,z,a[2])+.06,.22+.61*rand()
        end
        lobe(x,y,z,r*1.2,r*(.77+.53*rand()),r,shade,mix(leaf,tip,rand()*.72),6,3,.58)
    end
    for j=1,(i==2 and 263 or 300) do
        local x,z=clearing()
        local y=turf(x,z,a[2])-.048
        local r=(i==2 and .097 or .061)+.17*rand()^5
        local c=mix({.136,.221,.02},{.71,.58,.11},rand()^8)
        local f=vert(x-r*.4,y,z,tint(jade,1))
        vert(x+r*.41,y,z,tint(jade,1))
        vert(x+.62*r,y+r,z,c)
        tri(f,f+1,f+2)
    end
end
flush()
if resculpt then
    local update={}
    for i,species in ipairs(plants or {}) do
        if species.name=="Wind grass" or species.name=="Sun bells" then
            update[#update+1]={op="foliage",index=i,species={maxHeight=p.elevate and 16.07 or 8.07}}
        end
    end
    if #update>0 then d=t.patch{revision=d.revision,edits=update} end
    t.save{revision=d.revision}
    return {triangles=d.triangles,vertices=d.vertices,placements=d.placements}
end
if p.step=="save" then t.save{revision=d.revision,path=path} end
return {triangles=d.triangles,vertices=d.vertices,revision=d.revision}
