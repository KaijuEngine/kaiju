local s=kaiju.stage.current()
local function material(name)
    local m=kaiju.material.open{path="Content/"..name..".material"}
    assert(m.source.shadows and m.source.pbr and m.source.blend=="opaque")
    return m.id
end
local white,floor,black=material("White"),material("Floor"),material("Black")
local function slab(name,position,size,finish)
    local e=s:create("cube",{name=name,position=position,scale=size,material=finish or black})
    assert(e:describe().material==(finish or black))
    return e
end
-- The two floors are flush. The sun can only reach the red half.
slab("Floor",{-1.5,-.1,0},{3,.2,5},floor)
slab("Alcove",{1.5,-.1,0},{3,.2,5},white)
local reflector=slab("Receiver",{0,1.5,-2.6},{6,3,.2},white)
reflector.components={["alcove-reflector"]={absorber={0,0,0}}}
slab("Divider",{0,.65,.75},{.16,1.3,3.5})
slab("Left",{-3.1,1.5,0},{.2,3,5})
slab("Right",{3.1,1.5,0},{.2,3,5})
slab("Front",{0,1.5,2.6},{6,3,.2})
-- Skylight opening from -2.4 to -.5 across, -1.4 to 1 along Z.
slab("Rear roof",{0,3.1,-1.95},{6,.2,1.1})
slab("Front roof",{0,3.1,1.75},{6,.2,1.5})
slab("Left roof",{-2.7,3.1,-.2},{.6,.2,2.4})
slab("Right roof",{1.25,3.1,-.2},{3.5,.2,2.4})
local sun=s:create("light",{name="Sun",rotation={4,0,0},position={0,5,4},
    fields={Type=0,Intensity=8,Ambient={0,0,0},Diffuse={1,1,1},Specular={1,1,1},CastsShadows=true}})
sun.components={["alcove-sun"]={delay=48,onFrames=48,darkFrames=24}}
local camera=s:create("camera",{name="Dolly",position={0,2.55,2.2},rotation={-35,0,0},
    fields={IsMainCamera=true,FOV=55,NearPlane=.05,FarPlane=40}})
camera.components={["alcove-camera"]={travel=.15,period=24,patchSize=.125,rays=2}}
s:save("Alcove")
return s:summary()
