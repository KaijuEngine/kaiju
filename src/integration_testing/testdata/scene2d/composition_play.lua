local g=kaiju.game
g.pause()
local function frame(name,w,h)
    g.step(3)
    return g.checkpoint{name=name,width=w,height=h,entities={"Frame","Sky","Traveler","Beacon","Guide"}}
end
g.resize{width=640,height=360}
frame("framing",640,360)
assert(math.abs(g.find("Traveler").position.x+3.337)<.0001)
local pan=kaiju.params().pan
if kaiju.params().baseline then
    assert(g.timeline{id="Frame"}.name=="Pan")
    local function seek(name,t,snapped)
        g.seek{id="Frame",time=t}
        local c=frame(name,640,360)
        assert(math.abs(g.find("Frame").position.x-t)<.0001)
        assert(math.abs(g.find("Beacon").position.x-.012)<.0001)
        assert(math.abs(c.camera.view[13]+(pan and snapped or t))<.0001)
    end
    seek("subpixel",.01,0)
    seek("pixel",.06,.05)
    seek("moving",1,1)
    g.seek{id="Frame",time=0}
    g.step(2)
end
if pan then
    g.resize{width=800,height=480}
    return frame("aspect",800,480)
end
g.resize{width=480,height=360}
return frame("aspect",480,360)
