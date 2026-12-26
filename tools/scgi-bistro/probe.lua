local s=kaiju.stage.current()
local d=kaiju.material.open{path="Content/Stool_mat.material"}
local stool=kaiju.assets.get("Stool.glb")
local mesh=stool.mesh.Submeshes[1]
assert(mesh.Material==d.id and d.source.shadows and d.source.pbr)
local id=stool.id.."#mesh="..mesh.Key
s:create("mesh",{name="Barstool",mesh=id,position={-.33,0,0},material=d.id,rotation={0,-30,0}})
s:create("mesh",{name="Alternate",mesh=id,position={.33,0,0},material=d.id,rotation={0,30,0}})
s:create("light",{name="Sun",rotation={39,0,-20},position={0,4,3},
    fields={Type=0,Intensity=6,Ambient={.2,.2,.2},Diffuse={1,1,1},Specular={1,1,1},CastsShadows=true}})
s:create("camera",{name="Preview",position={0,.44,1.6},rotation={-15,0,0},
    fields={IsMainCamera=true,FOV=49,NearPlane=.03,FarPlane=20}})
s:save("Probe")
return s:summary()
