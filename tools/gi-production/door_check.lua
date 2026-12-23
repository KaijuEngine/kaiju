-- Run on an isolated Gallery authored with --door, in separate edit and
-- inspection processes so the second process reads the persisted fields.
local stage=kaiju.stage.current()
local wall=stage:get("Partition")
local p=kaiju.params()
local lift,every=10,40
if p.changed then lift,every=2.5,20 end
if p.edit then
    wall.components={["gallery-partition"]={lift=lift,switchEvery=every}}
    stage:save()
    return
end
local entity=wall:describe()
local fields=entity.components["gallery-partition"]
assert(entity.position[2]==2 and fields.lift==lift and fields.switchEvery==every)
local plaster=kaiju.material.open{path="Content/Finishes/Plaster.material"}
assert(entity.material==plaster.id)
local report=kaiju.project.validate()
assert(report.valid and report.components==5 and report.editableMaterials==5 and report.materials==5)
return {position=entity.position,fields=fields,validation=report}
