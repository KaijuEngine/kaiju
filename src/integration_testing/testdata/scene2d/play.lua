-- Drive the saved component and check both movement and pause in a fresh game.
local g = kaiju.game
g.pause()
g.resize{width=640,height=360}
local clip = g.timeline{id="Beacon"}
assert(clip.name == "Sweep" and clip.duration == 1)
g.seek{id="Beacon",time=0.5}
assert(g.find("Beacon").position.x == 1)
g.play{id="Beacon"}
g.step(3)
assert(g.find("Beacon").position.x > 1)
g.pause_timeline{id="Beacon"}
g.seek{id="Beacon",time=0}
g.step(3)
assert(g.find("Beacon").position.x == 0)
return g.checkpoint{name="framing",entities={"Frame","Beacon","Sky"}}
