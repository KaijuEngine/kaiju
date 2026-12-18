local g=kaiju.game
g.pause()
g.resize{width=640,height=360}
g.step(3)
return g.checkpoint{name="artwork",width=640,height=360,entities={"Frame","Sign","Traveler"}}
