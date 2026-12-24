local stage=kaiju.stage.current()
local imported=kaiju.assets.get("Gallery.obj")
local materials={}
for _,name in ipairs({"Plaster","Gunmetal","Vermilion","Limestone"}) do
    local m=kaiju.material.open{path="Content/Finishes/"..name..".material"}
    assert(m.source.shadows and m.source.pbr)
    materials[name]=m.id
end
for _,part in ipairs(kaiju.params().parts) do
    local e=stage:create("mesh",{name=part.name, mesh=imported.id.."#mesh="..string.lower(part.name),
        material=materials[part.finish], position=part.position})
    assert(e:describe().material==materials[part.finish])
    local slab=part.name=="VaultFloor" or part.name=="VaultCeiling"
    local jamb=part.name=="VaultNorth" or part.name=="VaultSouth"
    if kaiju.params().joined and (slab or jamb) then
        -- A small lap closes raster cracks without putting the boundary
        -- samples on the far side of the walls. Meet the atrium at x=4.
        local lap=slab and .001 or 0
        e.position={5.6+lap/2,part.position[2],part.position[3]}
        e.scale={(3.2+lap)/3,1,(6+2*lap)/6}
    end
    if kaiju.params().door and part.name=="Partition" then
        e.components={["gallery-partition"]={lift=10,switchEvery=40}}
    end
end
local lamp=stage:create("light",{name="Track lamp",position={-3,2.35,2.10},
    fields={Type=1,Intensity=12,Constant=1,Linear=.05,Quadratic=.45,
        Ambient={0,0,0},Diffuse={1,1,1},Specular={1,1,1},CastsShadows=true}})
lamp.components={["gallery-lamp"]={stroke=1.25,period=360}}
local camera=stage:create("camera",{name="Visitor",position={0,1.55,3.5},rotation={-8,0,0},
    fields={IsMainCamera=true,FOV=60,NearPlane=.05,FarPlane=40}})
camera.components={["gallery-camera"]={travel=.8,turn=155,period=360,walkSpeed=2.5}}
stage:save("Gallery")
return stage:summary()
