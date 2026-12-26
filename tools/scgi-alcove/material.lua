-- Reopen on every edit to retain graph layout, exposed controls, and the asset ID.
local m, p = kaiju.material, kaiju.params()
local path = "Content/" .. p.name .. ".material"
local d = m.open(p.create and {preset="pbr"} or {path=path})
local tint = p.name=="Floor" and {.86,.025,.012} or p.name=="Black" and {0,0,0} or {.76,.76,.76}
local edits = {
    {op="set",id="roughness",value=p.changed and .44 or .87}
}
if p.create then
    table.insert(edits,{op="settings",settings={name=p.name,shadows=true}})
    table.insert(edits,{op="set",id="ormMap",asset="square.png"})
    table.insert(edits,{op="set",id="tint",value=tint})
    table.insert(edits,{op="set",id="metallic",value=0})
    table.insert(edits,{op="set",id="emissive",value=0})
end
local next = m.patch{revision=d.revision,edits=edits}
assert(m.validate{}.valid)
if p.create then
    m.save{path=path,revision=next.revision}
else
    m.save{revision=next.revision}
end
return path
