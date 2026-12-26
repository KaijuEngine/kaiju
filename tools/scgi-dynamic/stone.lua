local m,p=kaiju.material,kaiju.params()
local d=m.open{path="Content/Debris_mat.material"}
assert(d.source.pbr and d.source.shadows and d.source.blend=="opaque")
local patch=m.patch{revision=d.revision,edits={
    {op="settings", settings={name="Broken stone", shadows=true}},
    {op="set",id="roughness",value=p.changed and .46 or .82},
    {op="set",id="tint",value={.68,.7,.76}}
}}
assert(m.validate{}.valid)
m.save{revision=patch.revision}
return d.id
