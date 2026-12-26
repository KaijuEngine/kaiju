local s=kaiju.stage.current()
local white=kaiju.material.open{path="Content/White.material"}
local stone=kaiju.material.open{path="Content/Debris_mat.material"}
assert(stone.source.pbr and stone.source.shadows)
local mesh=kaiju.assets.get("Debris.obj")
assert(mesh.mesh.Submeshes[1].Material==stone.id)
local function role(name,e,component)
    s:create("reference",{name=name.." role",fields={Role=name,Target=e.id,Component=component}})
end
local seq=s:create("entity",{name="Light and geometry replay"})
seq.components={["dynamic-sequence"]={hold=24,sweepFrames=6}}
role("Sequence",seq,"dynamic-sequence")
local dolly=s:get("Dolly")
dolly:set{position={0,1.18,-.17},rotation={-28,0,0},
    components={camera={FOV=62},["doorway-camera"]={travel=.13,period=24}}}
role("Camera",dolly,"doorway-camera")
local sun=s:get("Sun")
sun.rotation={38,0,-21}
sun.components={["dynamic-solar"]={turn=-9}}
role("Sun",sun,"dynamic-solar")
local lamp=s:create("light",{name="Blue lamp",position={.25,1.15,-1.82},
    fields={Type=1,Intensity=0,Constant=1,Linear=.1,Quadratic=1.5,
        Ambient={0,0,0},Diffuse={.06,.28,1},Specular={.06,.28,1},CastsShadows=true}})
lamp.components={["dynamic-lamp"]={power=4}}
role("Lamp",lamp,"dynamic-lamp")
local pivot=s:create("entity",{name="Door hinge",position={-1.55,0,.16},rotation={0,-90,0}})
pivot.components={["dynamic-pivot"]={sweep=90}}
-- Stage position uses a world-axis offset from the parent's origin.
s:create("cube",{name="Sun door",parent=pivot.id,
    position={0,1.4,1.55},scale={3.1,2.8,.08},material=white.id})
role("Door",pivot,"dynamic-pivot")
local function piece(name,e,lift)
    e.components={["dynamic-piece"]={lift=lift}}
    role(name,e,"dynamic-piece")
end
piece("Wall",s:create("cube",{name="Breakaway wall",position={-.23,.4,-1.32},scale={.96,.8,.2},material=white.id}),0)
piece("Insert",s:create("cube",{name="Loose block",position={.62,-3.69,-1.33},scale={.6,.62,.38},material=white.id}),4)
piece("Stone",s:create("mesh",{name="Broken slab",mesh=mesh.id.."#mesh=wedge",
    position={.03,-4,-1.29},material=stone.id}),4)
piece("Chip",s:create("mesh",{name="Corner fragment",mesh=mesh.id.."#mesh=wedge",
    position={-.93,-4,-1.22},rotation={0,156,0},scale={.48,.62,.66},material=stone.id}),4)
s:save()
return s:summary()
