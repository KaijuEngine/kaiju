-- Attach to a game running the Stage from navigation_stage.lua.
local g = kaiju.game
assert(kaiju.supports("game.navigation"))
g.pause()
local info = g.navigation()
assert(info.enabled and not info.error,info.error)
local goal = {20,0,2}
g.set_silhouette{id="Door",enabled=true}
g.step(4)
local from = g.find("Walker").position
assert(g.nav_probe{start=from,goal=goal}.status=="blocked")
g.move_to{id="Walker",goal=goal}
g.step(4)
assert(g.nav_status{id="Walker"}.status=="blocked")
g.set_silhouette{id="Door",enabled=false}
g.step(60)
local moving = g.nav_status{id="Walker"}
assert(moving.position[1]>from[1],"agent did not move after opening the door: "..moving.status)
g.cancel_move{id="Walker"}
assert(g.nav_status{id="Walker"}.status=="idle")
g.follow_route{id="Walker",route="Patrol"}
g.step(420)
local arrived = g.nav_status{id="Walker"}
assert(arrived.status=="arrived" and arrived.position[1]>19,"route ended at "..arrived.position[1].." with status "..arrived.status)
return {agent=arrived.id,position=arrived.position,status=arrived.status}
