-- Preview with --params '{"mesh":"MODEL_ID#mesh=body"}' --target studio --out toon.png
-- Save with --params '{"mode":"save"}' --allow-save and read action.id.
-- Apply with --params '{"mode":"apply","id":"RETURNED_ID","entity":"Actor"}' --allow-save
-- Reopen with the same parameters and mode="verify". Set path in all calls to
-- choose a different project-relative path. Save and apply are separate writes.
local m, p = kaiju.material, kaiju.params()
local path = p.path or "Content/Looks/Painted.material"
if p.mode == "apply" or p.mode == "verify" then
    local asset = m.open{path=path, compact=true}
    assert(asset.id == p.id, "Expected the material ID returned by save")
    local s = kaiju.stage.current()
    local actor = s:get(p.entity)
    if p.mode == "apply" then
        m.apply{entity=actor.id, id=asset.id, revision=asset.revision}
        s:save()
    end
    assert(actor:describe().material == asset.id, "Stage material mismatch")
    return {id=asset.id, entity=p.entity, revision=asset.revision}
end

local draft = m.open{preset="vertex-toon", compact=true}
if p.mode == "inspect" then
    return {layers=draft.layers, presets=m.library{query="toon"}.presets,
        operations=m.operations{query="vertex_color"}}
end
local patch = m.patch{revision=draft.revision, edits={
    {op="settings", settings={name="Painted porcelain"}},
    {op="set", id="layer.cel.shadow", value={.5,.56,.79}},
    {op="set", id="layer.cel.edge", value=.32},
    {op="set", id="layer.rim.power", value=4.5},
    {op="layer.set", id="layer.highlight", layer={amount=.65}},
    {op="response.set", response={id="alert", description="Raise the rim on this instance",
        tracks={{parameter="layer.rim.intensity",keys={
            {position=0,mode="smooth",value={.18}},
            {position=1,mode="smooth",value={1.2}},
        }}}}},
}}
local check = m.validate{}
if not check.valid then return check.diagnostics end
local profile = m.profile{}
if p.mode == "save" then
    m.save{path=path, revision=patch.revision}
else
    m.preview{mesh=p.mesh or "sphere"}
end
return {revision=patch.revision, instructions=profile.instructions}
