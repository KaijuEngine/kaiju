-- Run in a project, the Scripting workspace or an instrumented debug game.
-- Pass {"query":"*Spinner*"} to look for a different component.
assert(kaiju.supports("components"), "Component inspection unavailable")
local query = kaiju.params().query or "CameraEntityData"
local matches = kaiju.components.list{query=query}
assert(#matches == 1, "Expected one component, found " .. #matches)
return kaiju.components.describe{id=matches[1].id}
