-- Check an independently reopened Stage and both Studio graphs.
local s=kaiju.stage.current()
local p=kaiju.params()
local travel=p.zero and 0 or .55
local exposure=p.changed and .7 or 1
local roughness=p.changed and .44 or .87
local camera=s:get("Dolly"):describe()
local route=camera.components["doorway-camera"]
assert(math.abs(route.travel-travel)<1e-5 and route.period==120)
assert(route.rays==4 and math.abs(route.patchSize-.2)<1e-5)
local light=s:get("Sun"):describe()
assert(light.components["doorway-sun"].enabled and light.components.light.CastsShadows)
local floor=s:get("Floor"):describe()
assert(math.abs(floor.components["doorway-floor"].alternate[3]-.86)<1e-5)
local settings=kaiju.render.settings().effective
assert(settings.atmosphere.stageSun and settings.skylight.mode=="off")
assert(math.abs(settings.post.exposure-exposure)<1e-5)
for _,name in ipairs({"Floor","White"}) do
    local d=kaiju.material.open{path="Content/"..name..".material"}
    local object=s:get(name=="White" and "Receiver" or name):describe()
    assert(d.id==object.material and d.source.pbr and d.source.shadows)
    local inputs={}
    for _,prop in ipairs(d.source.document.parameters) do
        inputs[prop.id]=prop.default or prop.asset
    end
    assert(inputs.baseMap=="square.png" and inputs.ormMap=="square.png")
    assert(inputs.metallic[1]==0 and inputs.emissive[1]==0)
    assert(math.abs(inputs.roughness[1]-(name=="Floor" and roughness or .87))<1e-5)
    for i=1,3 do assert(math.abs(object.shader.tint[i]-inputs.tint[i])<1e-5) end
end
local validation=kaiju.project.validate()
assert(validation.valid and validation.editableMaterials==2 and validation.materials==2)
return {validation=validation,travel=route.travel,roughness=roughness,exposure=settings.post.exposure,
    receiver=kaiju.stage.bounds{id=s:get("Receiver").id}}
