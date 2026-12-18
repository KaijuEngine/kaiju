local g=kaiju.game
g.pause()
g.resize{width=640,height=360}
g.step(3)
assert(g.tiles{id="Ground"}.count==231)
assert(g.tiles{id="Flowers"}.count==11)
for x=-1,1 do
    local c=g.tile{id="Flowers",x=x,y=0}
    assert(c.occupied and c.cell.tile=="flower" and c.cell.rotation==90)
    assert(c.center[1]==x+kaiju.params().offset and c.center[2]==0)
end
g.checkpoint{name="tiles",width=640,height=360,entities={"Frame","Traveler","Ground","Flowers"}}
