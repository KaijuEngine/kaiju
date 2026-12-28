-- Add relief and cloud lighting to the Lantern Pass vertex-toon graph.
-- Put the three PNGs in Imports/ and run steps height, normal, cloud,
-- save, then verify. All steps except verify require --allow-save.
local p, m, a = kaiju.params(), kaiju.material, kaiju.assets
local path = "Content/Looks/LanternPass.material"
local maps = {height="LanternRockHeight.png", normal="LanternRockNormal.png", cloud="LanternCloud.png"}
if maps[p.step] then
    local name = maps[p.step]
    local src, dst = "Imports/"..name, "Content/"..name
    local plan = a.plan_import{source=src, path=dst}
    return a.import{source=src, path=dst, revision=plan.revision}
end

local draft = m.open{path=path, compact=true}
local doc = m.inspect().source.document
if p.step=="verify" then
    assert(doc.outputs.position=="cliffPosition" and doc.outputs.color=="islandSky")
    local controls = {}
    for _,v in ipairs(doc.parameters) do controls[v.id] = v end
    assert(controls.cliffHeight.asset==a.get("Content/"..maps.height).id)
    assert(controls.cliffNormal.asset==a.get("Content/"..maps.normal).id)
    assert(controls.cloudWash.asset==a.get("Content/"..maps.cloud).id)
    assert(m.validate{}.valid)
    return {id=draft.id, relief=controls.cliffRelief.default[1],
        detail=controls.cliffStrength.default[1], bands=controls.cliffBands.default[1],
        cloud=controls.cloudBlend.default[1],
        instructions=m.profile{}.instructions}
end

-- Keep all existing lighting, pigment and virtual texture outputs intact.
-- A cliff has vertex alpha zero. The sculpt fades the mask to white at
-- the turf, leaving the ground, vegetation and other sections unchanged.
assert(doc.outputs.position~="cliffPosition", "The cliff detail graph already exists")
local edits = {}
local function edit(e) edits[#edits+1]=e end
local function add(id, op, ...)
    local node={id=id, op=op}
    if op=="param" then node.ref=id
    elseif op=="const" then
        local values={...}
        node.type=#values==1 and "float" or "vec3"
        node.value=values
    elseif select("#",...)>0 then node.args={...} end
    edit{op="node.add", node=node}
end
local function parameter(id, label, kind, asset, value, range, group)
    edit{op="parameter.add",parameter={id=id, label=label, group=group or "Cliff detail",
        type=kind, asset=asset, default=value, range=range}}
    add(id,"param")
end
local function output(pin,id) edit{op="connect",target="@output",pin=pin,source=id} end
parameter("cliffHeight","Rock height","texture2d",a.get("Content/"..maps.height).id)
parameter("cliffNormal","Rock normal","texture2d",a.get("Content/"..maps.normal).id)
parameter("cliffFilter","Rock filtering","sampler","linear")
parameter("cliffRelief","Additional relief (m)","float",nil,{.12},{0,.3})
parameter("cliffStrength","Normal strength","float",nil,{1},{0,2})
parameter("cliffRepeat","Repeats per metre","float",nil,{.125},{.025,.5})
add("cliffAlpha","w","pigment")
add("cliffPaint","one_minus","cliffAlpha")
add("cliffN","normal")
add("cliffWorld","world_position")
for _,axis in ipairs({"x","y","z"}) do
    add("cliffWorld"..axis,axis,"cliffWorld")
    add("cliffUV"..axis,"mul","cliffWorld"..axis,"cliffRepeat")
end
-- Only clouds have both padded UV0 atlas coordinates and a 0.5 alpha
-- marker. The sculpted rocks have (0,0) UVs, including the feathered lip.
-- Identify each in mesh space so the artist can move either in Stage.
add("cloudUV","uv")
add("cloudU","x","cloudUV")
add("cloudPad","const",.01)
add("cloudAtlas","step","cloudPad","cloudU")
add("cloudThreshold","const",.25)
add("cloudMarker","step","cloudThreshold","cliffPaint")
add("cloudMask","mul","cloudAtlas","cloudMarker")
add("notCloud","one_minus","cloudMask")
add("cliffMask","mul","cliffPaint","notCloud")
-- Two upright planar projections keep vertical cracks continuous around
-- the sides. Blend by the squared surface normal on the horizontal plane.
add("cliffXY","make_uv","cliffUVx","cliffUVy")
add("cliffZY","make_uv","cliffUVz","cliffUVy")
for _,axis in ipairs({"x","z"}) do
    add("cliffN"..axis,axis,"cliffN")
    add("cliffSq"..axis,"mul","cliffN"..axis,"cliffN"..axis)
end
add("cliffEpsilon","const",.0001)
add("cliffXZ","add","cliffSqx","cliffSqz")
add("cliffDenom","max","cliffXZ","cliffEpsilon")
add("cliffWeight","div","cliffSqx","cliffDenom")
add("cliffHalf","const",.5)
-- Explicit vertex mip keeps the finest chips in the normal map.
add("cliffMip","const",3)
for _,plane in ipairs({"XY","ZY"}) do
    add("cliffH"..plane,"sample_level","cliffHeight","cliffFilter","cliff"..plane,"cliffMip")
end
add("cliffH","mix","cliffHXY","cliffHZY","cliffWeight")
add("cliffRed","x","cliffH")
add("cliffSigned","sub","cliffRed","cliffHalf")
add("cliffScale","mul","cliffMask","cliffRelief")
add("cliffDistance","mul","cliffSigned","cliffScale")
add("cliffLocal","position")
add("cliffLocalN","object_normal")
add("cliffOffset","mul","cliffLocalN","cliffDistance")
add("cliffPosition","add","cliffLocal","cliffOffset")
output("position","cliffPosition")

-- Convert the two tangent normals to world-space slopes (-dH/du,
-- -dH/dv). Normalizing after projection avoids seams at the blend.
add("cliffZero","const",0)
add("cliffMinZ","const",.075)
for _,plane in ipairs({"XY","ZY"}) do
    local i = "detail"..plane
    add(i,"sample","cliffNormal","cliffFilter","cliff"..plane)
    for _,axis in ipairs({"x","y","z"}) do
        add(i..axis,axis,i)
        add(i.."Signed"..axis,"sub",i..axis,"cliffHalf")
    end
    add(i.."Z","max",i.."Signedz","cliffMinZ")
    add(i.."U","div",i.."Signedx",i.."Z")
    add(i.."V","div",i.."Signedy",i.."Z")
end
add("slopeXY","vec3","detailXYU","detailXYV","cliffZero")
add("slopeZY","vec3","cliffZero","detailZYV","detailZYU")
add("slope","mix","slopeXY","slopeZY","cliffWeight")
add("baseN","xyz","cliffN")
add("parallel","dot","slope","baseN")
add("projection","mul","baseN","parallel")
add("slopeTangent","sub","slope","projection")
add("slopeScale","mul","cliffMask","cliffStrength")
add("slopeAmount","mul","slopeTangent","slopeScale")
add("chipped","add","baseN","slopeAmount")
add("weatheredN","normalize","chipped")
-- Use only the change in diffuse light, preserving the original painted
-- light and shadow palette and the existing unlit material domain.
add("cliffSun","const",-.87,.46,-.18)
add("plainDiffuse","dot","baseN","cliffSun")
add("roughDiffuse","dot","weatheredN","cliffSun")
add("lightChange","sub","roughDiffuse","plainDiffuse")
add("cliffOne","const",1)
add("cliffDark","const",.6)
add("cliffBright","const",1.4)
add("lightFactor","add","cliffOne","lightChange")
add("cliffLight","clamp","lightFactor","cliffDark","cliffBright")
add("cliffPainted","mul",doc.outputs.color,"cliffLight")
-- Two softened tonal breaks give the broad stone faces painted facets.
-- Reuse the relief texture at fragment resolution and a larger scale,
-- so the chips follow the surface without repeating a whole stroke.
parameter("cliffBands","Mineral bands","float",nil,{1},{0,2})
add("rockFrequency","const",.38197)
for _,plane in ipairs({"XY","ZY"}) do
    add("rockWide"..plane,"mul","cliff"..plane,"rockFrequency")
    add("rockH"..plane,"sample","cliffHeight","cliffFilter","cliff"..plane)
    add("rockW"..plane,"sample","cliffHeight","cliffFilter","rockWide"..plane)
end
add("rockShape","mix","rockHXY","rockHZY","cliffWeight")
add("rockWide","mix","rockWXY","rockWZY","cliffWeight")
add("rockCoarse","const",.35)
add("rockField","mix","rockShape","rockWide","rockCoarse")
add("rockValue","x","rockField")
add("mineralDark","const",.459)
add("mineralMid","const",.479)
add("mineralPale","const",.553)
add("mineralPeak","const",.574)
add("rockCrease","smoothstep","mineralDark","mineralMid","rockValue")
add("rockGlint","smoothstep","mineralPale","mineralPeak","rockValue")
add("shadowWash","const",.58,.61,.69)
add("faceWash","const",1,1,1)
add("edgeWash","const",1.24,1.19,1.15)
add("rockBase","mix","shadowWash","faceWash","rockCrease")
add("rockBand","mix","rockBase","edgeWash","rockGlint")
add("rockColor","rgb","rockBand")
add("rockWash","mul","cliffPainted","rockColor")
add("rockStrength","mul","cliffMask","cliffBands")
add("cliffGouache","mix","cliffPainted","rockWash","rockStrength")
-- The backdrop is a separate band of painted geometry behind the islands.
-- Keep its smooth vertex gradients, fading in grain and cel shading only
-- beyond the far edge of the closest island. No extra texture or channel.
parameter("backdropZ","Backdrop end Z","float",nil,{-28},{-100,-18},"Sky")
add("frontZ","const",-12)
add("islandWeight","smoothstep","backdropZ","frontZ","cliffWorldz")
add("terrainWeight","mul","islandWeight","notCloud")
add("islandColor","mix","painted","cliffGouache","terrainWeight")
parameter("cloudWash","Cloud lighting","texture2d",a.get("Content/"..maps.cloud).id,nil,nil,"Sky")
parameter("cloudBlend","Cloud blend","float",nil,{1},{0,1},"Sky")
add("cloudSample","sample","cloudWash","cliffFilter","cloudUV")
add("cloudColor","rgb","cloudSample")
add("cloudAlpha","w","cloudSample")
add("cloudFeather","mul","cloudMask","cloudAlpha")
add("cloudWeight","mul","cloudFeather","cloudBlend")
add("islandSky","mix","islandColor","cloudColor","cloudWeight")
output("color","islandSky")
local changed=m.patch{revision=draft.revision, edits=edits}
local check=m.validate{}
if not check.valid then error("Invalid cliff detail graph: "..check.diagnostics[1].message) end
if p.step=="save" then return m.save{revision=changed.revision} end
local profile=m.profile{}
m.preview{mesh=p.mesh or "sphere"}
return profile
