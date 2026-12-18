local g=kaiju.game
g.pause()
g.resize{width=640,height=360}
g.step(8)
assert(g.tiles{id="Walkway"}.count==42)
return g.checkpoint{name="harbor",width=640,height=360,entities={"Frame","Sea","Traveler","Beacon","Walkway"}}
