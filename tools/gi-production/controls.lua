-- Used only on copies by controls.py. Change one Stage instance, never the
-- shared Vermilion graph or the red panel in the far recess.
local stage = kaiju.stage.current()
local p = kaiju.params()
local divider = stage:get("Partition")
local panel = stage:get("Vermilion")
local recess = stage:get("Recess")
if p.edit then
    if p.case == "vault-open" then
        divider.position = {4.1,12,0}
    elseif p.case == "idle-black" then
        panel.shader = {tint={0,0,0,1}}
    else
        error("Unknown control")
    end
    stage:save()
    return
end
local wall = divider:describe().position
local a,b = panel:describe(),recess:describe()
local tint = a.shader.tint
local red = b.shader.tint
assert(a.material == b.material and math.abs(red[1]-.91)<.00001)
for i=1,3 do
    assert(tint[i] == (p.case == "idle-black" and 0 or red[i]))
end
assert(wall[2] == (p.case == "vault-open" and 12 or 2))
assert(kaiju.project.validate().valid)
return {partition=wall,reflector=tint,recess=red}
