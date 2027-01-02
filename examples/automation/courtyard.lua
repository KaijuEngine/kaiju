-- Run against a blank stage. Re-running updates the existing columns in place.
local s = kaiju.stage.current()
local function object(kind, name, options)
    local matches = s:query{query=name}
    for _,e in ipairs(matches) do
        if e.name == name then
            assert(e.kind == kind, name .. " already has a different kind")
            return e:set(options)
        end
    end
    options.name = name
    return s:create(kind, options)
end

kaiju.history.transaction("Courtyard", function()
    local group = object("entity", "Courtyard", {position=vec3()})
    object("cube", "Foundation", {
        parent=group, position=vec3(0,-0.15,0), scale=vec3(10,0.3,10),
        shader={Color={0.2,0.32,0.39,1}}
    })
    for i=1,12 do
        local angle = math.pi * (i - 0.5) / 6
        object("cylinder", "Column " .. i, {
            parent=group, position=vec3(4*math.cos(angle),0,4*math.sin(angle)),
            scale=vec3(0.55,3,0.55), shader={Color={1,0.75,0.44,1}}
        })
    end
    object("sphere", "Center", {
        parent=group, position=vec3(0,1,0), scale=vec3(1,1,1),
        shader={Color={0.82,0.22,0.16,1}}
    })
end)

if kaiju.supports("viewport") then kaiju.viewport.frame_all() end
if kaiju.supports("save") then s:save("Courtyard") end
return s:summary()
