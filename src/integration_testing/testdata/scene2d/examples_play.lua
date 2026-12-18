local g,p=kaiju.game,kaiju.params()
g.pause()
-- Wait for the requested swapchain before sampling the first frame.
local size=g.resize{width=640,height=360}
if size.width~=640 or size.height~=360 then
    size=g.resize{width=640,height=360,settle_frames=30}
    assert(size.width==640 and size.height==360,"game framebuffer did not resize")
end
g.step(8)
local rpg=p.scene=="RPG"
local function snap(name)
    return g.checkpoint{name=name,width=640,height=360,
        entities=rpg and {"Frame","Hero","Sun","Keeper"} or {"Frame","Table","Card 1","Card 6"}}
end
local function key(k,n)
    for i=1,n or 1 do
        g.input{actions={{type="key_press",key=k}},settle_frames=1}
    end
end
snap("start")
if rpg then
    local function at(id,x,y)
        local pos=g.find(id).position
        assert(pos.x==x and pos.y==y,id.." at "..pos.x..","..pos.y)
    end
    at("Hero",-4,0)
    at("Sun",-4,2)
    assert(g.tile{id="Meadow",x=0,y=2}.navigation.blocked)
    key("Down",2)
    key("Left") -- A pine blocks the next step.
    at("Hero",-4,-2)
    key("Up",4)
    at("Hero",-4,2)
    at("Sun",-4,3)
    key("Right",4) -- The last step would enter the stream.
    at("Hero",-1,2)
    at("Sun",-1,3)
    key("Down",2)
    key("Right",5)
    at("Hero",3,0)
    at("Sun",4,p.edited and 2 or 1)
    snap("tuned")
    key("Left")
    at("Hero",3,0)
else
    local function click(x,y)
        g.input{actions={{type="mouse_click",button="left",x=x,y=y}},settle_frames=3}
    end
    click(184,106)
    click(184,106) -- Clicking one face twice cannot match it with itself.
    click(320,106)
    snap("mismatch")
    g.step(75)
    snap("tuned")
    g.step(60)
    snap("hidden")
    click(184,106)
    click(456,254)
    click(320,106)
    click(184,254)
    click(456,106)
    click(320,254)
    g.step(130)
end
snap("finish")
key("R")
g.step(5)
return snap("restart")
