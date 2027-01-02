-- Exercise a runtime mesh without touching the Stage.
assert(kaiju.supports("navigation"))
local n = kaiju.navigation
local start, goal = vec3(12,0,2), vec3(20,0,2)
local baked = n.bake{
    floor={0,0,24,4,0},
    cuts={{center={8,0.5,2},half={0.25,1,3}}}
}
local wall = n.probe{start={2,0,2},goal=start}
assert(wall.status == "unreachable")

n.set_owner{id="door",position={16,0,2}}
n.set_silhouette{id="gate",owner="door",box={center={16,0.5,2},half={0.25,1,3}}}
local closed = n.probe{start=start,goal=goal}
assert(closed.status == "blocked")
n.move_to{id="walker",start=start,goal=goal}
n.capture()

n.set_silhouette{id="door",enabled=false}
n.apply()
local open = n.probe{start=start,goal=goal}
assert(open.status == "ready")
n.step{ticks=60}
local walker = n.nav_status{id="walker"}
assert(walker.position[1] > start.x)
return {tiles=baked.tiles,static=wall.status,closed=closed.status,
        open=open.status,points=open.points,walker=walker.position}
