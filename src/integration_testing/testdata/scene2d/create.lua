-- The first three scenes use stock primitives for comparison.
-- Every shape is a named, editable Stage entity. The camera faces -Z.
local s = kaiju.stage.current()
assert(s:summary().count == 0, "expected a fresh project")
local scene = kaiju.params().scene
s:create("camera", {name="Frame", position=vec3(0,0,12),
    fields={IsMainCamera=true, Type=1, Width=16, Height=9}})

local ink = {0.03,0.05,0.13,1}
local blue = {0.07,0.16,0.31,1}
local teal = {0.09,0.46,0.48,1}
local gold = {1,0.64,0.18,1}
local rose = {0.89,0.26,0.20,1}
local cream = {1,0.87,0.58,1}
local function shape(name, x,y,z, w,h, color, kind, depth, rotation)
    return s:create(kind or "cube", {
        name=name, position=vec3(x,y,z), scale=vec3(w,h,depth or 0.04),
        rotation=rotation or vec3(), material="basic.material", shader={Color=color}
    })
end

if scene~="Sprites" then shape("Sky", 0,0,-3, 16,9,blue) end
local marker
if scene == "Story" then
    -- A traveller on the shore. Deliberately off-grid and overlapping.
    shape("Dusk", 0,-0.4,-2.7, 16,4.6,rose)
    shape("Sun", 3.37,1.17,-2.4, 2.15,2.15,cream,"sphere")
    shape("Sea", 0,-2.42,-2, 16,4.4,teal)
    for i=1,5 do
        shape("Reflection "..i, 3.37,-i*0.36,-1.8, 3.1-i*0.46,0.09,cream)
    end
    shape("Bank", -4.2,-4.3,-1.5, 16,2,ink,"cube",0.04,vec3(0,0,-9))
    shape("Coat", -3.29,-1.64,-1, 2.14,3.64,ink)
    shape("Face", -3.05,1.03,-0.7, 1.02,1.15,cream,"sphere")
    shape("Hair", -3.71,1.25,-0.4, 0.89,1.35,ink,"sphere")
    shape("Fringe", -3.15,1.92,-0.28, 0.98,0.4,ink,"sphere")
    shape("Eye", -2.49,1.18,0, 0.11,0.18,ink)
    shape("Scarf", -3.21,0.03,0, 2.35,0.44,gold)
    marker = shape("Beacon", 0,2.72,0, 0.68,0.08,cream)
elseif scene == "Pixel" then
    -- A small regular grid with a gap, a stepped ledge and a pickup.
    for x=-8,7 do
        if x ~= 2 then
            local top = x > 2 and -1 or -2
            for y=-4,top do
                shape("Cell "..x.." "..y, x+0.5,y,0, 1,1, y==top and teal or ink)
            end
        end
    end
    for i,row in ipairs({"0110","1111","1010","1111","0110","1001"}) do
        for j=1,#row do
            if row:sub(j,j)=="1" then
                shape("Walker "..i.." "..j, -4+j/4,0.125-i/4,1, 0.25,0.25, i<3 and rose or cream)
            end
        end
    end
    marker = shape("Beacon", 0,1,1, 0.5,0.5,gold)
elseif scene == "Mixed" then
    s:create("sprite",{name="Harbor",position=vec3(0,0,-2),
        fields={Texture=kaiju.assets.get("Content/Harbor.png").id,Size={16,9},SortingLayer=-1}})
    shape("Plinth", 0,-2,0, 9,0.6,ink,"cube",3,vec3(20,0,0))
    shape("Rotated block", -2.4,-0.27,0, 2,2,rose,"cube",2,vec3(23,35,0))
    shape("Orb", 2.15,-0.2,0, 1.35,1.35,cream,"sphere",1.35)
    shape("Foreground rail", 0,-1.3,3, 12,0.22,gold)
    marker = shape("Beacon", 0,2.4,3, 0.34,0.34,gold)
else
    if scene~="Sprites" then error("unknown scene") end
    local sheet=kaiju.sprite.open{id="Content/Lights.sprite"}
    local lamp=sheet.document.regions[2]
    assert(lamp.name=="Lamp2")
    s:create("sprite",{name="Sky",position=vec3(0,0,-2),
        fields={Texture=kaiju.assets.get("Content/Harbor.png").id,Size={16,9},SortingLayer=-1}})
    s:create("sprite",{name="Traveler",position=vec3(-3.35,-0.72,0),
        fields={Texture=kaiju.assets.get("Content/Traveler.png").id,Size={3.2,4.8},FlipX=true}})
    marker=s:create("sprite",{name="Beacon",position=vec3(0,2.35,0),
        fields={Sprite=sheet.id,Region=lamp.id,Order=2}})
end
local y,z = marker.position.y,marker.position.z
kaiju.animation.create{id=marker.id, name="Sweep", autoplay=false, keyframes={
    {time=0,position=vec3(0,y,z)}, {time=1,position=vec3(2,y,z)}
}}
s:save(scene)
return s:summary()
