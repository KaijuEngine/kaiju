local s=kaiju.stage.current()
local function material(name)
    local m=kaiju.material.open{path="Content/"..name..".material"}
    assert(m.source.shadows and m.source.pbr and m.source.blend=="opaque")
    return m.id
end
local white,floor=material("White"),material("Floor")
local function slab(name,position,size,finish)
    local e=s:create("cube",{name=name,position=position,scale=size,material=finish or white})
    assert(e:describe().material==(finish or white))
    return e
end
local ground=slab("Floor",{0,-.1,.5},{7,.2,6},floor)
ground.components={["doorway-floor"]={alternate={.012,.025,.86}}}
slab("Receiver",{0,1.6,-2.6},{7,3.2,.2})
slab("Ceiling",{0,3.3,-1.3},{7,.2,2.8})
slab("Lintel",{0,2.85,0},{3,.7,.2})
for _,side in ipairs({-1,1}) do
    local label=side==-1 and "Left" or "Right"
    slab(label.." jamb",{2.5*side,1.6,0},{2,3.2,.2})
    slab(label.." return",{3.4*side,1.6,-1.3},{.2,3.2,2.4})
end
local sun=s:create("light",{name="Sun",rotation={38,0,0},position={0,5,4},
    fields={Type=0,Intensity=5,Ambient={0,0,0},Diffuse={1,1,1},Specular={1,1,1},CastsShadows=true}})
sun.components={["doorway-sun"]={enabled=true}}
local camera=s:create("camera",{name="Dolly",position={0,1.42,3.15},rotation={-7,0,0},
    fields={IsMainCamera=true,FOV=55,NearPlane=.05,FarPlane=40}})
camera.components={["doorway-camera"]={travel=.55,period=120,patchSize=.2,rays=4}}
s:save("Doorway")
return s:summary()
