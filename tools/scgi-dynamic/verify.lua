-- Reopen the selected stage and inspect every active binding.
local s=kaiju.stage.current()
local p=kaiju.params()
local refs=kaiju.stage.references{}
assert(refs.valid)
local ids={Sequence="Light and geometry replay",Wall="Breakaway wall",
    Lamp="Blue lamp",Camera="Dolly",Sun="Sun",Door="Door hinge",
    Insert="Loose block",Stone="Broken slab",Chip="Corner fragment"}
for role,name in pairs(ids) do
    assert(#refs.roles[role]==1 and refs.roles[role][1]==s:get(name).id)
end
local function near(a,b) return math.abs(a-b)<.0001 end
local d=s:get("Dolly"):describe()
local cam=d.components["doorway-camera"]
assert(cam.period==24 and near(cam.travel,.13) and cam.rays==4 and near(cam.patchSize,.2))
local controller=s:get(ids.Sequence):describe().components["dynamic-sequence"]
assert(controller.hold==24 and controller.sweepFrames==6)
local lamp=s:get(ids.Lamp):describe().components["dynamic-lamp"]
assert(near(lamp.power,p.changed and 1 or 4))
local slab=s:get(ids.Stone):describe()
local stone=kaiju.material.open{path="Content/Debris_mat.material"}
assert(stone.id==slab.material and stone.source.pbr and stone.source.shadows)
assert(near(slab.shader.roughness,p.changed and .46 or .82))
local bound=kaiju.stage.bounds{id=s:get(ids.Stone).id}
assert(near(bound.size[3],p.changed and .48 or .36))
local door=kaiju.stage.bounds{id=s:get("Sun door").id}
assert(door.min[3]>d.position[3] and door.size[3]>3)
local validation=kaiju.project.validate()
assert(validation.valid and validation.editableMaterials==3 and validation.materials==3)
return {validation=validation,door=door,stone=bound,roughness=slab.shader.roughness,
    references=refs.roles,lampPower=lamp.power,camera=cam,replay=controller}
