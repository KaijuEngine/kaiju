local g=kaiju.game
g.pause()
-- Wait for the requested swapchain before sampling the first frame.
local size=g.resize{width=640,height=360}
if size.width~=640 or size.height~=360 then
    size=g.resize{width=640,height=360,settle_frames=30}
    assert(size.width==640 and size.height==360,"game framebuffer did not resize")
end
g.step(8)
local function snap(name)
    return g.checkpoint{name=name,width=640,height=360,entities={"Frame","Traveler","Director"}}
end
local function key(k)
    g.input{actions={{type="key_press",key=k}},settle_frames=3}
end
local function x() return g.find("Traveler").position.x end
assert(x()==-3)
snap("start")
local cursor=g.audio{}.cursor
g.input{actions={{type="mouse_click",button="left",x=462,y=319}},settle_frames=4}
g.input{actions={{type="mouse_move",x=320,y=180}},settle_frames=3}
snap("wait")
assert(x()==-3 and #g.audio{after=cursor}.events==0,"wait played a greeting")
key("Space")
snap("from-click")
key("Right")
snap("wait-key")
key("Space")
snap("return")
assert(x()==-3)
key("Left")
g.step(24)
local edited=kaiju.params().edited
assert(edited and x()==-3 or not edited and x()>-3 and x()<-1,"unexpected greeting at "..x())
snap("middle")
g.step(64)
assert(math.abs(x()-(edited and -3 or -1))<.001)
local heard=false
for _,event in ipairs(g.audio{after=cursor}.events) do
    assert(event.event~="failed",event.error)
    if event.event=="started" then heard=true end
end
assert(heard~=edited,"voice cue disagrees with the letter choice")
snap("reply")
key("Space")
assert(x()==-3)
return snap("restart")
