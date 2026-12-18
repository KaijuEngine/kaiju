local g=kaiju.game
g.pause()
g.resize{width=640,height=360}
local function capture(name)
    g.step(4)
    g.checkpoint{name=name,width=640,height=360,entities={"Frame","Hero","Harbor"}}
    local q=g.timeline{id="Hero",kind="sprite"}
    local p=q.rigAttachments.hand
    assert(p and q.bounds and q.bounds.min[1]<p[1] and q.bounds.max[1]>p[1],"hand bounds")
    return p[2]
end
local y=capture("start")
local function seek(time)
    local q=g.seek{id="Director",time=time}
    assert(not q.error,q.error)
end
seek(0)
local rest=capture("rest")
g.play{id="Director"}
g.step(24)
local playing=g.timeline{id="Director"}
assert(not playing.error and playing.time>0 and playing.time<1,"animation did not advance")
seek(.5)
local half=capture("half")
seek(1)
local raised=capture("end")
assert(rest<half and half<raised and raised-rest>1,"hand did not follow elbow")
assert(math.abs(y-(kaiju.params().edited and raised or rest))<.001,"initial rig time")
return g.timeline{id="Director"}
