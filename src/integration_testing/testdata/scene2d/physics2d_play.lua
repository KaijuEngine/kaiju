local g,p=kaiju.game,kaiju.params()
g.pause()
g.resize{width=640,height=360}
g.step(8)
local function snap(name)
    return g.checkpoint{name=name,width=640,height=360,entities={"Frame","Hero","Harbor"}}
end
snap("start")
if p.scene=="Platformer" then
    local terrain=g.tiles{id="Ground"}.tileCollider
    assert(terrain.cells==42 and terrain.contours==1 and terrain.edges==4,"unmerged terrain")
    local function hero() return g.body2d{id="Hero"} end
    assert(hero().grounded and g.physics2d{}.triggers==0,"spawn")
    local ground=g.ray2d{from={0,0},to={0,-4},mask=1}
    assert(ground.hit and math.abs(ground.point[2]+2.5)<.01,"ground ray")
    g.input{actions={{type="key_down",key="Right"},{type="wait_frames",frames=40},{type="key_up",key="Right"}}}
    local run=hero()
    assert(run.grounded and run.position[1]>.2 and math.abs(run.position[2]+1.75)<.03,"seam crossing")
    assert(g.physics2d{}.triggers==1 and g.body2d{id="Sensor"}.contacts[1].trigger,"sensor")
    g.input{actions={{type="key_press",key="Space"}}}
    g.step(12)
    local jump=hero()
    assert(not jump.grounded and jump.position[2]>run.position[2]+.6,"jump")
    assert((jump.velocity[2]>5)==p.edited,"jump setting")
    -- The lower jump still overlaps the sensor at the first checkpoint.
    assert((g.physics2d{}.triggers==1)==(jump.position[2]<-.5),"sensor overlap")
    g.step(10)
    assert(hero().position[2]>-.5 and g.physics2d{}.triggers==0,"sensor exit")
    snap("jump")
    g.step(135)
    assert(hero().grounded and g.physics2d{}.triggers==1,"landing and sensor re-entry")
else
    assert(g.physics2d{}.bodies==0,"unexpected simulation")
    g.input{actions={{type="mouse_move",x=320,y=180}}}
    local q=g.query2d{pointer=true}
    assert(q.count==2 and q.hits[1].priority==7,"expected overlapping hotspots")
    g.input{actions={{type="mouse_click",button="left",x=320,y=180}},settle_frames=3}
    local after=g.query2d{pointer=true}
    assert(after.count==1 and after.hits[1].id==q.hits[2].id,"underlying target")
    local x=p.edited and 5 or 4
    local moved=g.query2d{point={x,0}}
    assert(moved.count==1 and moved.hits[1].id==q.hits[1].id and math.abs(moved.hits[1]["local"][1])<.01,"shift setting")
    assert(g.physics2d{}.bodies==0 and g.physics2d{}.ticks==0)
    snap("clicked")
end
return snap("end")
