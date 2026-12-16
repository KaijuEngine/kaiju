-- Run on an empty stage. Select Guard or either child to preview the route.
local s = kaiju.stage.current()
local guard = s:create("capsule", {
    name="Guard", components={patrol={Speed=2, Wait=0.75, SightAngle=72, SightRange=6}}
})
s:create("waypoint", {
    name="East", parent=guard, position=vec3(4,0,0), fields={Order=1, Wait=1.5}
})
s:create("waypoint", {
    name="West", parent=guard, position=vec3(-4,0,0), fields={Order=2}
})
local case = s:create("cube", {
    name="Case", position=vec3(3,0,1.5), components={cover={Size={1,1}}}
})
s:create("sphere", {
    name="Gem", position=vec3(4,0,2), components={pickup={Kind="ruby", Radius=0.8}}
})
return {guard=guard.id, cover=case.id}
