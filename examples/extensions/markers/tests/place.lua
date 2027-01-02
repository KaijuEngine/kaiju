local stage = kaiju.stage.current()
local count = stage:summary().count
local command = kaiju.extensions.describe{id="org.kaiju.markers"}
assert(command.ui.workspace == "Markers" and command.ui.viewport)
assert(kaiju.editor.run_tool(command.name, {height=4}) == 1)
assert(stage:summary().count == count + 1)
