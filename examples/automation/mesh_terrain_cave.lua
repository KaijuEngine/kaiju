-- Private draft by default. To preview in a blank Mesh Terrain workspace:
-- kaiju run docs/examples/automation/mesh_terrain_cave.lua --attach --params '{"step":"preview"}'
local t, step = kaiju.terrain, kaiju.params().step
local live = step == "apply" or step == "preview"
local d = live and t.current() or t.create{name="Sandstone", empty=true}
assert(d.vertices == 0 and (not live or (d.layerCount == 1 and #d.layers[1].operations == 0)),
       "Open a blank Mesh Terrain document first")

-- Extrude a hand-shaped arch along Z. The two caps close the cutter beyond
-- the ridge. Mesh indices start at zero, unlike Lua array offsets.
local arch = {{-2.6,.03},{2.4,.03},{2.9,1.7},{2.3,3.5},{.7,4.4},
              {-.9,4.2},{-2.4,3.1},{-3,1.5}}
local cutter, n = {positions={},indices={}}, #arch
for _,z in ipairs({-7,7}) do
    for _,p in ipairs(arch) do table.insert(cutter.positions,{p[1],p[2],z}) end
end
local function face(a,b,c)
    local f = cutter.indices
    f[#f+1],f[#f+2],f[#f+3] = a,b,c
end
for i=0,n-1 do
    local j = (i+1)%n
    face(i,j,n+j)
    face(i,n+j,n+i)
end
for i=1,n-2 do
    face(0,i+1,i)
    face(n,n+i,n+i+1)
end

-- Refine just the rock outcrop. Open terrain is solid below the surface.
local crest = {{-11,2,-1},{-7,8,.7},{-2,6.5,.1},{3,7,-.6},{7,5.5,.5},{11,1,-1}}
d = t.patch{revision=d.revision,edits={
    {op="layer",name="Sandstone ridge"},
    {op="tool",tool="rectangle",label="Canyon floor",size={26,1,20},segments=16},
    {op="tool",tool="splineRemesh",label="Ridge detail",points=crest,mode="curve",radius=5,iterations=2},
    {op="tool",tool="spline",label="Ridge crest",points=crest,mode="curve",radius=4.5,falloff=.58,strength=1},
    {op="tool",tool="noise",label="Weathering",frequency=.47,strength=.23,seed=17},
    {op="add",name="Cave passage"},
    {op="tool",tool="boolean",label="Tunnel arch",mode="subtract",source=cutter},
    {op="add",name="Ochre and shadow"},
    {op="tool",tool="attribute",label="Cliff mask",channel="cliff",brush={action="slope"},value=18,strength=48},
    {op="tool",tool="attribute",label="Ceiling mask",channel="vault",brush={action="slope"},value=86,strength=29},
    {op="tool",tool="vertexPaint",label="Sand color",mode="fill",strength=1,color={.65,.39,.16,1}},
    {op="tool",tool="vertexPaint",label="Cliff color",mode="fill",strength=1,mask="cliff",color={.41,.106,.049,1}},
    {op="tool",tool="vertexPaint",label="Vault shadow",mode="fill",strength=1,mask="vault",color={.057,.023,.034,1}}
}}
local info = t.inspect()
assert(#info.sections == 2 and info.sections[2].triangles > 0, "Missing cave lining")
if step == "preview" then
    t.preview{revision=d.revision}
elseif step == "apply" then
    t.apply{revision=d.revision}
elseif step == "save" then
    t.save{revision=d.revision}
end
return info
