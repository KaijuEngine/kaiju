-- Start on a blank stage. Scrub the saved motion with render --time.
local s = kaiju.stage.current()
local platform = s:create("cube", {
    name="Lift", position=vec3(-2,0,0), scale=vec3(2,0.25,2),
    shader={Color={0.15,0.75,0.9,1}}
})
for _,x in ipairs({-2,2}) do
    s:create("cube", {
        name="Dock "..x, position=vec3(x,-0.55,0), scale=vec3(2,0.75,2),
        shader={Color={0.18,0.24,0.32,1}}
    })
end
local a = kaiju.animation
a.create{
    id=platform.id, name="Crossing", mode="pingpong", autoplay=true,
    keyframes={
        {time=0,position=vec3(-2,0,0)},
        {time=2,position=vec3(2,0,0)}
    }
}
a.keyframe{id=platform.id,time=1,position=vec3(0,1,0)}
assert(a.sample{id=platform.id,time=0.5}.position[1] == -1)
if kaiju.supports("viewport") then kaiju.viewport.frame_all() end
if kaiju.supports("save") then s:save("Lift") end
return a.get{id=platform.id}
