local stage = kaiju.stage.current()
local before = stage:summary().count
local n = kaiju.editor.run_tool("org.kaiju.stairs.Create Stairs")
assert(n == 8 and stage:summary().count == before + 8)
