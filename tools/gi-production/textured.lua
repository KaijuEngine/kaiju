-- Use separate processes for each save and reopen. Run round trips only
-- against a disposable copy of the authored comparison.
local p = kaiju.params()
local m = kaiju.material
local path = "Content/Ceramic_mat.material"
local maps = {kaiju.assets.get("Glaze.png").id, kaiju.assets.get("Relief.png").id,
    kaiju.assets.get("Finish.png").id}
local mesh = kaiju.assets.get("Ceramic.glb")
local key = mesh.id.."#mesh=ceramic"
local stage = kaiju.stage.current()
local x = p.changed and 1.42 or 1.15
local roughness = p.changed and .35 or 1
local stroke = p.changed and .35 or 1.25
local filter = p.changed and "Nearest" or "Inherit"
local tint = p.changed and .3 or 1
if p.mode == "cook" or p.mode == "material" then
    local d = m.open{path=path}
    assert(d.id == mesh.mesh.Submeshes[1].Material and d.source.pbr)
    local edits = {{op="set", id="roughness", value=roughness}}
    if p.mode == "cook" then
        edits = {
            {op="settings",settings={name="Glazed ceramic",shadows=true}},
            {op="set",id="baseMap",asset=maps[1]},
            {op="set",id="normalMap",asset=maps[2]},
            {op="set",id="ormMap",asset=maps[3]},
            {op="set",id="tint",value={1,1,1}},
            {op="set",id="roughness",value=roughness},
            {op="set",id="metallic",value=1},
            {op="set",id="emissive",value=0}
        }
    end
    local patch = m.patch{revision=d.revision,edits=edits}
    assert(m.validate{}.valid)
    m.save{revision=patch.revision}
    return d.id
elseif p.mode == "place" then
    local d = m.open{path=path}
    assert(d.source.pbr and d.source.shadows and m.validate{}.valid)
    stage:create("mesh",{name="Stock ceramic",mesh=key,position={-1.15,0,.83},
        material="pbr_opaque.material",textures=maps})
    stage:create("mesh",{name="Studio ceramic",mesh=key,position={x,0,.83},material=d.id})
    stage:save()
    return stage:summary()
elseif p.mode == "stage" then
    stage:get("Studio ceramic"):set{position={x,0,.83},shader={tint={tint,1,1,1}}}
    stage:get("Track lamp").components={["gallery-lamp"]={stroke=stroke}}
    stage:save()
    return stage:summary()
elseif p.mode == "texture" then
    kaiju.assets.set_texture_filter{id=maps[1],mode=filter}
    return filter
end
assert(p.mode == "verify")
local left = stage:get("Stock ceramic"):describe()
local right = stage:get("Studio ceramic"):describe()
local lamp = stage:get("Track lamp"):describe()
local d = m.open{path=path}
assert(d.source.pbr and d.source.shadows and d.id == mesh.mesh.Submeshes[1].Material)
assert(left.mesh == key and right.mesh == key and left.id ~= right.id)
assert(left.material == "pbr_opaque.material" and right.material == d.id)
for i = 1,3 do assert(left.textures[i] == maps[i]) end
local params = {}
for _,prop in ipairs(d.source.document.parameters) do params[prop.id] = prop end
assert(params.baseMap.asset == maps[1] and params.normalMap.asset == maps[2] and params.ormMap.asset == maps[3])
assert(math.abs(params.roughness.default[1]-roughness)<.0001)
assert(math.abs(right.position[1]-x)<.0001 and math.abs(left.position[1]+1.15)<.0001)
assert(math.abs(right.shader.tint[1]-tint)<.0001 and left.shader.VertColors[1] == 1)
assert(math.abs(lamp.components["gallery-lamp"].stroke-stroke)<.0001)
assert(kaiju.assets.get("Glaze.png").filterMode == filter)
local v = kaiju.project.validate()
assert(v.valid and v.editableMaterials == v.materials and v.entities == 27)
local a,b = kaiju.stage.bounds{id=left.id},kaiju.stage.bounds{id=right.id}
local diameter = p.changed and 1 or .92
assert(math.abs(a.size[1]-diameter)<.0001 and math.abs(b.size[1]-diameter)<.0001)
return {validation=v,stock=a,studio=b,
    roughness=roughness,stroke=stroke,filter=filter,tint=tint}
