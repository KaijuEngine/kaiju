local g=kaiju.game
g.pause()
g.resize{width=640,height=360}
local function frame(name)
    g.step(2)
    return g.checkpoint{name=name,width=640,height=360,entities={"Frame","Traveler","Runner","Jumper"}}
end
assert(g.seek{id="Runner",time=0}.frame.region=="open")
assert(g.seek{id="Jumper",time=0}.frame.region=="leap")
g.play{id="Runner"}
g.play{id="Jumper"}
g.step(36)
assert(g.pause_timeline{id="Runner"}.frame.region=="stride","walk did not advance")
assert(g.pause_timeline{id="Jumper"}.frame.region=="open","jump did not advance")
frame("stride")
g.seek{id="Runner",time=0}
g.seek{id="Jumper",time=0}
frame("leap")
local id="Director"
local x=kaiju.params().endX
local function seek(t)
    local r=g.seek{id=id,time=t}
    assert(not r.error,r.error)
    local expression=false
    for _,s in ipairs(r.samples) do
        if s.property=="sprite.region" then
            assert(s.value==(t<1.2 and "open" or "smile"))
            expression=true
        end
    end
    assert(expression)
    assert(math.abs(g.find("Frame").position.x-x*t/2)<.001,"camera")
end
seek(0)
frame("start")
seek(.5)
assert(math.abs(g.find("Traveler").position.x+6)<.001,"entrance")
frame("enter")
seek(1)
frame("line")
seek(1.5)
frame("half")
seek(2)
local result=frame("end")
assert(math.abs(result.camera.view[13]+x)<.001,"camera view")
assert(g.timeline{id=id}.eventCount==0,"seek fired an event")
local cursor=g.audio{}.cursor
seek(.9)
g.play{id=id}
g.step(30)
local state=g.timeline{id=id}
assert(not state.error,state.error)
assert(state.eventCount>0,"missing event")
local started=false
for _,e in ipairs(g.audio{trigger="greeting",after=cursor}.events) do
    assert(e.event~="failed",e.error)
    if e.event=="started" then started=true end
end
assert(started,"no sound started")
return state
