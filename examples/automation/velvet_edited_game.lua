-- Run against a fresh paused game built after velvet_edit.lua.
local g = kaiju.game
g.pause()
g.step(3)
g.hold("M",1)
g.hold("M",1)
g.hold("W",36)
local entities = g.checkpoint{
    name="edited", entities={"Velvet","RubyExtra","SouthCase1","Sentry1"}
}.entities
assert(not entities.RubyExtra.active, "Duplicate was not collected")
assert(entities.Sentry1.position[3] > 1, "Guard ignored new waypoint")
local z = entities.Velvet.position[3]
assert(z > 3.55 and z < 3.68, "Moved case did not block player")
assert(g.state().camera.position[1] == 1, "Camera did not move")
g.hold("R",1)
assert(g.find("RubyExtra").active, "Retry did not restore duplicate")
return {passed=true, playerZ=z}
