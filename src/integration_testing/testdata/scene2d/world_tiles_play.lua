local g=kaiju.game
local params=kaiju.params()
local wide=params.projection=="isometric"
g.pause()
g.resize{width=640,height=360}
g.step(4)
local l=g.tiles{id="Marsh"}
assert(l.stream and l.projection==params.projection and l.stats.resident>0 and l.stats.resident<l.stats.chunks)
local c=g.tile{id="Marsh",x=0,y=0}
assert(c.cell.tile=="shore" and c.navigation.tag=="land" and c.center[1]==0 and c.center[2]==0)
assert(#c.neighbors==(params.projection=="hexagonal" and 6 or 4))
local pond=g.tile{id="Marsh",x=1,y=wide and 1 or 0}
assert(pond.navigation.blocked and pond.center[1]==(wide and 2 or 1) and pond.center[2]==0)
local cold=g.tile{id="Marsh",x=256,y=0}
assert(cold.navigation.blocked==params.edited)
assert(g.tile{id="Marsh",x=-259,y=0}.navigation.blocked)
g.checkpoint{name="marsh",width=640,height=360,entities={"Frame","Island","Marsh"}}
