local stage = kaiju.stage.current()
local before = stage:summary().count
local n = kaiju.editor.run_tool("org.kaiju.stairs.Create Stairs", {
    steps = 3, rise = 0.5, depth = 1, width = 4
})
assert(n == 3 and stage:summary().count == before + 3)
local top = stage:get("Step 3")
assert(top.position.z == -2 and top.position.y == 0.75)
assert(top.scale.x == 4 and top.scale.y == 1.5)
