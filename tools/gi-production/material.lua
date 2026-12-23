local m,p = kaiju.material,kaiju.params()
local palette = {
    Limestone={{.70,.65,.56},.72,0},
    Plaster={{.76,.73,.68},.86,0},
    Vermilion={{.91,.065,.022},.75,0},
    Gunmetal={{.58,.66,.78},.24,1}
}
local f=palette[p.name]
local path="Content/Finishes/"..p.name..".material"
local d=m.open{preset="pbr"}
local edits={
    {op="settings",settings={name=p.name,shadows=true}},
    {op="set",id="ormMap",asset="square.png"},
    {op="set",id="tint",value=f[1]},
    {op="set",id="roughness",value=f[2]},
    {op="set",id="metallic",value=f[3]}
}
if p.name=="Limestone" then
    table.insert(edits,{op="set",id="baseMap",asset=kaiju.assets.get("Stone.png").id})
end
local patched=m.patch{revision=d.revision,edits=edits}
assert(m.validate{}.valid)
m.save{path=path,revision=patched.revision}
return path
