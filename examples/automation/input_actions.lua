-- Run without params for a read-only check. Pass {"save":true} to commit.
local input = kaiju.input
local map = input.current()
local nextAction = {
    name="menuNext", repeatDelay=.4, repeatInterval=.1,
    bindings={{key="Down"}, {button="down", device=0}}
}
local index = #map.actions + 1
for i, action in ipairs(map.actions) do
    if action.name == nextAction.name then index = i end
end
map.actions[index] = nextAction
local check = input.validate{actions=map.actions}
assert(check.valid, check.error)
if kaiju.params().save then
    input.save{actions=map.actions, revision=map.revision}
end
return map.actions
