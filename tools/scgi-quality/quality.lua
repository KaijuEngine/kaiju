local s=kaiju.stage.current()
local p=kaiju.params()
local camera=s:get("Guided tour")
local function route()
    return camera:describe().components["bistro-tour"]
end
local changes={quality=p.quality or "Ultra",hardwareQueries=true,patchSize=.09375,
    cascades=5,directions=p.directions or 4,warmupMultiplier=2,multiBounce=true,
    distanceFallback=true,temporalFrames=16,spatialFilter=true,denoisePasses=1}
local old=route()
if p.save then
    camera.components={["bistro-tour"]=changes}
    s:save(p.stage)
end
local current=route()
for k,v in pairs(changes) do assert(current[k]==v,k) end
for _,key in ipairs({"approach","threshold","table","end","entranceLook","tableLook","endLook"}) do
    for i=1,3 do assert(current[key][i]==old[key][i]) end
end
assert(current.travel==old.travel)
local check=kaiju.project.validate()
assert(check.valid and check.editableMaterials==check.materials)
return {fields=current,validation=check,stage=s:summary()}
