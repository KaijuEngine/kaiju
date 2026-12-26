-- Convert the source binding without changing its ID or removing PBR controls.
local p=kaiju.params()
local m=kaiju.material
local d=m.open{path=p.path}
assert(d.source.pbr and d.id==p.id)
local edits={{op="settings",settings={name=p.name,shadows=p.blend~="transparent",
    blend=p.blend,twoSided=p.twoSided,cutoff=.5}},
    {op="set",id="roughness",value=p.roughness or 1},
    {op="set",id="metallic",value=p.maps.ormMap and 1 or 0},
    {op="set",id="opacity",value=p.opacity},
    {op="set",id="tint",value=p.tint},
    {op="set",id="emissive",value=p.emission}}
for _,key in ipairs({"baseMap","normalMap","ormMap","emissiveMap"}) do
    if p.maps[key] then table.insert(edits,{op="set",id=key,asset=p.maps[key]}) end
end
local next=m.patch{revision=d.revision,edits=edits}
assert(m.validate{}.valid)
m.save{revision=next.revision}
return d.id
