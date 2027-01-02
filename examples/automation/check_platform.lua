-- Run with test --launch on the stage made by moving_platform.lua.
local g = kaiju.game
g.pause()
local clip = g.timeline{id="Lift"}
assert(clip.name == "Crossing" and clip.duration == 2)
g.seek{id="Lift", time=1}
local top = g.find("Lift").position
assert(top.x == 0 and top.y == 1)
g.play{id="Lift"}
g.step(6)
local moved = g.find("Lift").position
assert(moved.x > 0 and moved.y < 1)
g.pause_timeline{id="Lift"}
g.step(6)
assert(g.find("Lift").position.x == moved.x)
return {top=top, moved=moved, clip=g.timeline{id="Lift"}}
