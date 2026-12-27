-- Lantern Pass. Run in a fresh project. With no step only the terrain draft is evaluated.
-- kaiju run docs/examples/automation/mesh_terrain_islands.lua --project DIR --allow-save --params '{"step":"material"}'
-- Repeat with step="save", then "compile", then "place" on a blank Stage.
-- kaiju render --project DIR --target production --camera "Pass overlook" --width 960 --height 1080 --out Pass.png
-- For matched views and a short camera move, see mesh_terrain_compare.lua.
local p,t,m = kaiju.params(),kaiju.terrain,kaiju.material
local look = "Content/Looks/LanternPass.material"
local path = "database/terrain/LanternPass.terrain.json"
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
        s:create("camera",{name="Pass overlook",position={0,16,65},rotation={-14,0,0},
            fields={IsMainCamera=true,NearPlane=.1,FarPlane=420,FOV=45}})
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
local d=t.create{name="LanternPass",empty=true}
local edits,total={},0
local function flush()
    d=t.patch{revision=d.revision,edits=edits}
    edits,total={},0
end
local function add(op) edits[#edits+1]=op end
local function layer(name)
    add{op="add",name=name}
end
add{op="layer",name="Cloud sea"}
if p.step=="save" then
    add{op="settings",material=m.open{path=look,compact=true}.id}
end
-- Each object is its own Mesh Terrain operation and becomes one editable Stage section.
local mesh
local function object(name)
    if total>5600 then flush() end
    mesh={positions={},colors={},indices={}}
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
local haze={.57,.79,.91}
local blue={.046,.275,.56}
object("Blue hour")
for j=0,32 do
    local y=-240+j*15
    for i=0,12 do
        local x=-360+i*60
        local c=mix(haze,blue,(y+69)/98)
        c=mix(c,{.99,.79,.55},.18*clamp((70-x)/120))
        local f=vert(x,y,-190,c)
        if j>0 and i>0 then quad(f-14,f-13,f,f-1) end
    end
end
-- Lit treetop and cumulus lobes. Sky-facing tops have a stronger warm wash.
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
local cloudShade={.267,.353,.496}
local pearl={1,.765,.517}
local function bank(name,x,y,z,r)
    object(name)
    lobe(x,y,z,1.65*r,.45*r,.67*r,cloudShade,mix(cloudShade,pearl,.67),18,9,.06)
    for i=1,15 do
        local a=2*pi*i/15
        local k=.25+.49*rand()
        local warmth=.6+.26*sin(a)-.14*cos(a)
        local foot=mix(cloudShade,pearl,clamp(warmth-.54)*.53)
        lobe(x+cos(a)*r*1.17,y+r*(.31+.39*sin(a)),z+r*(.46*rand()-.3),
            k*r,k*r*1.2,k*r,foot,mix(cloudShade,pearl,warmth),15,9,.064)
    end
end
bank("High anvil",49,16,-83,20)
bank("Copper dawn",-51,26,-103,12)
bank("South wind",-43,-37,-52,18)
bank("Sea of mist",45,-83,-76,27)

local warm,purple,deep={.99,.65,.32},{.079,.081,.147},{.008,.018,.043}
local jade,grass,lime={.011,.047,.017},{.142,.244,.021},{.48,.57,.048}
local function stone(sun,t)
    return mix(mix(deep,purple,.42+.58*sun),warm,sun^1.9*(.56+.44*t))
end
-- Grow a chipped rib from a sampled column on the rock. Two nearly
-- coincident rows split the light and shadow faces into sharp planes.
local function rib(first,n,last,u,v,w,depth,up,moss)
    local bias=rand()*.62
    local sun=clamp(.12-u-.14*v+bias-.21)
    local shoulder=stone(clamp(sun+.21),1)
    local face=stone(sun,.87)
    local lee=stone(clamp(sun-.23),.64)
    local joint=2+math.floor(rand()*(last-2))
    local root=#mesh.positions
    local crest=.16+rand()*.49
    for j=0,last do
        local p=mesh.positions[first+1+j*n]
        local k=j/last
        local h=(j==0 or j==last) and -.08 or (j==joint and .29 or 1)
        local l=w*(.53+.56*rand())
        local d=depth*h*(.65+.58*rand())
        local light=.53+.62*rand()-.19*k
        local tilt=(rand()-.5)*w*1.16
        local crack=j==joint and .74 or 1
        local step=k*(1-k)*(rand()-.5)*w*1.76
        for i=0,4 do
            local a=({-1,-crest,0,.038,1})[i+1]
            local b=({-.18,.64,1,.993,-.15})[i+1]
            local c=i<2 and shoulder or i==2 and face or lee
            if moss and j<2 then c=mix(c,jade,rand()*.68+.32) end
            local f=vert(p[1]-a*l*v+b*d*u,p[2]+tilt*a+step,p[3]+a*l*u+b*d*v,tint(c,light*crack))
            if j>0 and i>0 then
                if up then quad(f-1,f,f-5,f-6) else quad(f-6,f-5,f,f-1) end
            end
        end
    end
    -- Return into the rock at both ends to keep the ridge attached.
    for _,r in ipairs({root,root+last*5}) do
        for i=1,3 do
            if (r==root)==up then tri(r,r+i,r+i+1) else tri(r,r+i+1,r+i) end
        end
    end
end
-- Vertical, chiseled stone ribs follow a drifting centerline. Material color
-- catches afternoon light from the left and cools toward the cloud layer.
local function pillar(x,y,z,rx,rz,h,lean,style,n)
    local first,ring,phase=nil,nil,rand()*2*pi
    local profile={1,.80,.54,.38,.30,.25,.17}
    local faces={}
    for i=1,n do faces[i]=.80+.33*rand() end
    for j=0,6 do
        local t=j/6
        local f=#mesh.positions
        for i=1,n do
            local a=2*pi*i/n
            local u,v=cos(a),sin(a)
            local taper=profile[j+1]
            if style=="far" or style=="mist" then taper=.31+.69*(1-t)^1.6 end
            local radius=taper*faces[i]*(.84+.32*rand())
            local l=clamp(.16-.91*u-.15*v+.26*sin(i*15.3+phase))
            local c=stone(l,1-t)
            if style=="mist" then
                c=mix({.115,.27,.43},haze,.90-.64*t+.07*l)
            elseif style=="far" then
                c=mix({.074,.16,.31},haze,.80-.75*t+.11*l)
            else
                c=tint(c,.30+.6*faces[i]^2+rand()*.23)
                c=mix(c,warm,.25*clamp(-u-.15)*math.abs(sin(i*1.7+phase)))
                if h>4 and h<14 then c=mix(c,jade,clamp(.60-2*t+.22*sin(i*7))) end
            end
            vert(x+rx*radius*u+lean*t,y+h*(t+.056*rand()+.06*u*t),z+rz*radius*v,c)
        end
        if ring then strip(f,ring,n) else first=f end
        ring=f
    end
    cap(vert(x+lean,y+h*1.06,z,mesh.colors[ring+1]),ring,n,true)
    cap(vert(x,y-.03*h,z,mesh.colors[first+1]),first,n,false)
    if style=="near" and h>4 and rx>1.1 then
        local keep=seed
        for i=1,n do
            local u,v=cos(2*pi*i/n),sin(2*pi*i/n)
            if v>-.2 and rand()>.23 then
                local start=math.floor(rand()^2*3)
                rib(first+i-1+start*n,n,3+math.floor((4-start)*rand()),u,v,
                    rx*(.044+.086*rand()),rx*(.052+.18*rand()),true,false)
            end
        end
        seed=keep
    end
end
layer("The blue divide")
for i,pillarSet in ipairs({
    {-41,-63,-65,9,7,55,1,"mist"},{-29,-65,-54,7,6,63,3,"mist"},
    {5,-74,-91,14,9,72,-1,"mist"},{19,-65,-105,13,8,72,1,"mist"},
    {-2,-77,-62,9,8,65,5,"far"},{10,-63,-51,6,7,53,-3,"far"},
    {-26,-59,-9,5,6,44,3,"far"},{31,-60,-28,7,6,51,-4,"far"},
    {24,-67,-35,4,5,47,-2,"far"},{-15,-65,-24,5,5,42,1,"far"}
}) do
    local a=pillarSet
    object("Distant crags "..i)
    pillar(a[1],a[2],a[3],a[4],a[5],a[6],a[7],a[8],15)
    for j=1,4 do
        pillar(a[1]+a[4]*(rand()*2.5-1.25),a[2],a[3]+rand()*4,
            a[4]*.44,a[5]*.46,a[6]*(.61+rand()*.38),a[7],a[8],8)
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
local function mesa(name,x,y,z,rx,rz,depth,drift,n)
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
            vert(px,turf(px,pz,y),pz,tint(c,.80+.2*rand()))
        end
        if ring then strip(ring,f,n) else cap(center,f,n,true) end
        ring=f
    end
    rim=ring
    for j=1,10 do
        local f=#mesh.positions
        for i=1,n do
            local u,v=profile(i)
            local top=mesh.positions[rim+i]
            local t=j==1 and .014 or ((j-1)/9)^1.22
            local k=1-.97*t^.94+.046*sin(2.6*j+u*7)+.33*(flute[i]-.5)*sin(t*pi)
            local lit=clamp(.14-.96*u+.22*sin(i*7+phase)+.94*(flute[i]-.5))
            local c=tint(stone(lit,1-t),.42+.45*flute[i]+rand()*.39)
            if j==1 then
                k=.995
                c=mix(jade,grass,.75*lit)
            elseif j==2 then
                c=mix(c,deep,.16)
                c=mix(c,jade,clamp(6*(flute[i]-.63)))
            elseif j>7 then
                c=mix(c,{.13,.26,.42},.14*(j-7))
            end
            vert(x+rx*k*u+drift*t,top[2]-(t+.088*rand()*t)*depth,z+rz*v*k,c)
        end
        strip(ring,f,n)
        ring=f
    end
    cap(vert(x+drift,y-depth*1.08,z,tint(deep,1)),ring,n,false)
    -- Break up the cliff with chipped ribs, weathering and pockets of moss.
    local keep=seed
    local patch=rand()*pi
    for i=1,n do
        local b=mesh.positions[rim+i+n]
        local u,v=profile(i)
        local moss=sin(i*.47+patch)+.48*sin(1.19*i)+.49*flute[i]>1.09
        if v>-.25 and flute[i]>.185 then
            local start=math.floor(3*rand()^2.8)+1
            local span=3+math.floor(rand()^1.66*(8-start))
            rib(rim+n*start+i-1,n,span,u,v,
                rx*(.014+rand()*.038),rx*(.017+rand()*.092),false,moss)
            if start==1 and span<6 and rand()>.49 then
                rib(rim+n*(span+1)+i-1,n,3,u,v,rx*.021,rx*.032,false,false)
            end
        end
        if moss and v>-.25 then
            for j=1,3 do
                local h=.08+.66*rand()^3
                local k=(rand()-.5)*.44
                lobe(b[1]-k*v,b[2]-.46*h,b[3]+k*u,h*.47,h,h*.38,
                    jade,tint(grass,.24+.4*rand()),6,3,.61)
            end
        end
    end
    seed=keep
end

layer("Lantern Pass")
mesa("High garden",-8,7.8,-2,11.5,7.7,12,-3.6,102)
mesa("The wayfarer",-3.5,-7.5,10,13.4,8.8,27,1.3,114)
mesa("Pilgrim's rest",15.8,3,-6,6,4.3,34,-2.5,73)
object("Spire of the dawn")
pillar(-9,7.2,-4,4.3,4.2,15.1,-.9,"near",30)
pillar(-6.9,7.2,-4.4,3.2,3,11.3,-.67,"near",21)
pillar(-4.7,7.2,-4,2.9,2,7.6,-.32,"near",14)
pillar(-12.3,7.3,-4.5,3.1,2.5,4.8,.5,"near",16)
for i=1,12 do
    pillar(-14+rand()*10,7.2,-4+rand()*2.4,1.1,1.2,1.5+rand()*5.5,.5,"near",8)
end
object("Beacon stack")
pillar(15.2,2.8,-6.8,1.6,1.5,4.9,.15,"near",14)
pillar(14.4,2.8,-6.3,1.3,1.35,2.6,-.08,"near",11)
object("Stone bridge buttress")
pillar(-9,-8.5,5,4.2,4.1,13,-2,"near",25)
pillar(-7,-8.5,5.5,3.2,3.2,10,-3,"near",19)
for j=1,15 do
    local a=2*pi*j/15
    pillar(-9+3*cos(a),-8.1,5+3.3*sin(a),1,1,2+rand()*4,-cos(a), "near",9)
end
-- Hanging teeth on the lee side of the overhang.
for i,a in ipairs({{-15.6,7.6,.5,2.1,5.1},{-2,7.6,2.1,2.30,7.9},{.2,7.65,-2,1.8,5.8},{17,2.8,-5,2.5,12}}) do
    object("Hanging tooth "..i)
    local x,y,z,r,h=a[1],a[2],a[3],a[4],a[5]
    local start=#mesh.positions
    pillar(x,y,z,r,r*.93,h,-1,"near",16)
    for i=start+1,#mesh.positions do
        local v=mesh.positions[i]
        v[2]=2*y-v[2]
    end
    for i=1,#mesh.indices,3 do mesh.indices[i],mesh.indices[i+1]=mesh.indices[i+1],mesh.indices[i] end
end

-- The warm ribbon sits just above the meadow and follows its undulations.
object("Ochre trail")
local function trail(z) return -2+2.25*sin(.53*z-.4)+.31*(12-z) end
for i=0,92 do
    local z=2.45+i*.173
    local x=trail(z)
    local r=.34+.09*sin(z*2)+rand()*.17
    for j=-1,1 do
        local a=x+j*r
        local c=tint({.93,.57,.27},(.82+.18*rand())*(.22+.78*clamp((z-9)/4)))
        local f=vert(a,turf(a,z,-7.5)+.081,z,c)
        if j> -1 and i>0 then quad(f-4,f-1,f,f-3) end
    end
end

layer("Windbreaks")
local function tree(i,x,y,z,h)
    object("Wind pine "..i)
    local base=turf(x,z,y)-.09
    pillar(x,base,z,h*.088,h*.088,h*.84,-.09*h,"near",7)
    for j=1,6 do
        local a=2*pi*j/6
        local r=h*(.27+rand()*.17)
        local cx=x+cos(a)*h*.30
        local cz=z+sin(a)*h*.22
        local cy=base+h*(.76+rand()*.24)
        local dark={.012,.049,.028}
        local sun={.24,.46,.042}
        lobe(cx,cy,cz,r,r*.87,r*.9,dark,sun,8,5,.32)
    end
    lobe(x-.065*h,base+h*1.09,z,h*.39,h*.37,h*.36,jade,{.4,.59,.06},8,5,.25)
end
for i,a in ipairs({
    {-16.6,7.8,-.4,1.52},{-15.5,7.8,-.2,.72},{-2.8,7.8,-4,1.8},{-1.25,7.8,-3.5,1.1},
    {13.0,3,-6.7,1.38},{17.1,3,-5.4,1.39},{18.35,3,-5.7,.92},{19.65,3,-6.7,1.13},
    {-11,-7.5,10.8,1.66},{-9.6,-7.5,11.6,.82},{-4.7,-7.5,9.2,1.52},
    {6.35,-7.5,8.45,1.62},{7.7,-7.5,8.7,1.19},{5.1,-7.5,6.8,.94}
}) do tree(i,a[1],a[2],a[3],a[4]) end
for i,a in ipairs({{-8,7.8,-2,11,6.9},{-3.5,-7.5,10,12,8},{15.8,3,-6,5.3,4.1}}) do
    object("Sunlit thickets "..i)
    for j=1,65 do
        local u=2*pi*rand()
        local k=.42+.54*rand()
        local x=a[1]+cos(u)*a[4]*k
        local z=a[3]+sin(u)*a[5]*k
        if i~=2 or math.abs(x-trail(z))>1.2 then
            local r=.06+.34*rand()^3
            lobe(x,turf(x,z,a[2]),z,r*1.3,r,r,jade,grass,6,3,.4)
        end
    end
    for j=1,300 do
        local u=2*pi*rand()
        local k=.3+.65*rand()
        local x=a[1]+cos(u)*a[4]*k
        local z=a[3]+sin(u)*a[5]*k
        if i~=2 or math.abs(x-trail(z))>1.2 then
            local y=turf(x,z,a[2])-.048
            local r=.09+.23*rand()^3
            local c=mix(grass,{.92,.81,.13},rand()^7)
            local f=vert(x-r*.4,y,z,tint(jade,1))
            vert(x+r*.41,y,z,tint(jade,1))
            vert(x+.62*r,y+r,z,c)
            tri(f,f+1,f+2)
        end
    end
end
flush()
if p.step=="save" then t.save{revision=d.revision,path=path} end
return {triangles=d.triangles,vertices=d.vertices,revision=d.revision}
