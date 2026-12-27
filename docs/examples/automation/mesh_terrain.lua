-- With no params this only evaluates a private draft.
-- Save, compile and place use separate requests, in that order.
--   kaiju run docs/examples/automation/mesh_terrain.lua --project DIR --allow-save --params '{"step":"save"}'
--   kaiju run docs/examples/automation/mesh_terrain.lua --project DIR --allow-save --params '{"step":"compile"}'
--   kaiju run docs/examples/automation/mesh_terrain.lua --project DIR --allow-save --params '{"step":"place","stage":"Foothills"}'
-- In a blank Mesh Terrain workspace, use step="preview" for artist review
-- or step="apply" for an immediate undoable edit.
local params = kaiju.params()
local t = kaiju.terrain
local path = "database/terrain/Foothills.terrain.json"
if params.step == "compile" or params.step == "place" then
    local draft = t.open{path=path}
    if params.step == "compile" then
        return t.compile{revision=draft.revision}
    end
    local placed = t.place{revision=draft.revision}
    if params.stage then kaiju.stage.current():save(params.stage) end
    return placed
end

local draft
if params.step == "apply" or params.step == "preview" then
    draft = t.current()
    assert(draft.vertices == 0 and draft.layerCount == 1 and #draft.layers[1].operations == 0,
           "Open a blank Mesh Terrain document first")
else
    draft = t.create{name="Foothills", empty=true}
end
-- The two ridges, the river course and every mask stay editable. Changing a
-- summit or a bend also changes the rock, snow and vegetation above it.
local edits = {}
local function add(edit) edits[#edits+1] = edit end
local function tint(label, mask, rgb, strength)
    add{op="tool", tool="vertexPaint", label=label, mode="fill", mask=mask, strength=strength or 1,
        color={rgb[1],rgb[2],rgb[3],1}}
end
local function gradient(label, channel, source, start, finish)
    add{op="tool", tool="attribute", label=label, channel=channel, brush={action=source},
        value=start, strength=finish-start}
end

add{op="layer", name="Alpine divide"}
add{op="tool", tool="rectangle", label="Valley floor", size={40,1,32}, segments=64}
-- Sloping spurs rise from a broad valley floor. The sharper stamps lie
-- along their crests and break the skyline into separate summits.
add{op="tool", tool="spline", label="West ridge", mode="curve", radius=11, falloff=1, strength=1,
    points={{-20,2,-6},{-12,5,-9},{-6,4,-6},{-3,2,-12}}}
add{op="tool", tool="spline", label="East ridge", mode="curve", radius=8, falloff=1, strength=1,
    points={{16,4,-16},{13,3,-7},{16,2,-1},{19,1,4}}}
for _,p in ipairs({
    {"West shoulder",-15,4,-7,6,4}, {"West summit",-10,5,-9,7,7},
    {"Valley spur",-6,4,-6,6,5}, {"Upper pass",-3,3,-10,5,4},
    {"East summit",14,4,-12,7,5}, {"East saddle",13,3,-6,6,4},
    {"East shoulder",16,2,-2,5,2}, {"West foothill",-15,0,8,9,3},
    {"Meadow rise",-10,0,12,6,2}, {"East foothill",16,0,12,8,2}
}) do
    add{op="tool", tool="heightSculpt", label=p[1], center={p[2],p[3],p[4]}, radius=p[5],
        strength=p[6], falloff=1, brush={profile="linear"}}
end
gradient("Upland mask","uplands","height",.5,4)
add{op="tool", tool="noise", label="Crags", mode="ridged", frequency=.23, strength=2.4, seed=29, mask="uplands"}
add{op="tool", tool="noise", label="Ground relief", frequency=.31, strength=.48, seed=5}

add{op="add", name="Glacial river"}
local river={{6,.05,-18},{5,.04,-11},{7,.03,-7},{4,.02,-3},{-2,.01,0},
             {-3,0,3},{1,-.01,6},{2,-.02,9},{-2,-.03,13},{-2,-.04,18}}
-- A wide pass shelves the banks, then the narrow pass cuts the bed.
add{op="tool", tool="spline", label="River banks", points=river, mode="curve", segments=5,
    radius=4, falloff=.65, strength=1}
add{op="tool", tool="spline", label="River bed", points=river, mode="curve", segments=5,
    radius=2, falloff=.46, strength=1, value=.32, channel="river"}
add{op="tool", tool="spline", label="Shore mask", points=river, mode="curve", segments=5,
    radius=2.65, falloff=.52, strength=1, channel="shore"}

add{op="add", name="Meadow and snowline"}
gradient("Grass line","grass","height",4.2,.6)
gradient("Steep slopes","rock","slope",25,51)
gradient("Snow line","snow","height",5.4,7.4)
add{op="tool", tool="noise", label="Heather patches", frequency=.42, seed=89, strength=1, channel="heather"}
for _,mask in ipairs({"rock","shore"}) do
    add{op="tool", tool="paint", label="Clear grass on "..mask,
        mode="fill", channel="grass", mask=mask, strength=1, value=0}
end
if params.weights then
    -- Pass the asset ID of a saved terrain-weights Material Studio preset.
    -- Keep vertex tint independent of the two per-section data textures.
    add{op="settings", material=params.weights, textureChannels="uplands,shore,grass,heather,snow,river",
        channelTexelWidth=.15}
else
    tint("Soil color",    nil,      {.19,.131,.086})
    tint("Meadow color",  "grass",  {.145,.245,.046})
    tint("Heather color", "heather",{.024,.068,.032},.9)
    tint("Rock color",    "rock",   {.107,.118,.143})
    tint("Snow color",    "snow",   {.82,.9,.97})
    tint("Shore color",   "shore",  {.35,.235,.114},.84)
    tint("River color",   "river",  {.005,.175,.226})
end
-- Pass an imported mesh ID to populate the painted meadow.
if params.tree then
    edits[#edits+1] = {op="foliage", species={name="Trees", mesh=params.tree, mask="grass",
        density=.12, spacing=2, maxSlope=32, minScale=.8, maxScale=1.3, randomYaw=true, seed=17}}
end
draft = t.patch{revision=draft.revision, edits=edits}
local info = t.inspect()
assert(info.triangles == 8192 and info.channels[1] == "grass")
if params.step == "save" then
    t.save{path=path, revision=draft.revision}
elseif params.step == "preview" then
    t.preview{revision=draft.revision}
elseif params.step == "apply" then
    t.apply{revision=draft.revision}
end
return info
