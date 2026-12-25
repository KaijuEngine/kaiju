-- Run on an empty Stage. The project is saved only when params.save is true.
local s, n = kaiju.stage.current(), kaiju.navigation
assert(kaiju.supports("navigation.stage"))
assert(not n.stage().enabled, "choose a Stage without navigation")
s:create("NavigationSettings", {name="Navigation",fields={SectorSize=16}})
s:create("NavigationProfile", {name="Walker profile",fields={Name="walker",Speed=2}})
s:create("cube", {name="Deck",position={12,-.5,2},scale={24,1,4},
    components={NavigationSurface={Role="walkable",Source="mesh"}}})
s:create("NavigationCut", {name="Wall",position={8,.5,2},scale={.5,2,6}})
local door = s:create("entity", {name="Door",position={16,0,2}})
local gate = s:create("NavigationSilhouette", {name="Gate",position={16,.5,2},
    scale={.5,2,6},fields={Owner=door.id}})
local route = s:create("NavigationRoute", {name="Patrol",fields={Profile="walker"}})
s:create("entity", {name="West",parent=route.id,position={12,0,2}})
s:create("entity", {name="East",parent=route.id,position={20,0,2}})
local actor = s:create("NavigationAgent", {name="Walker",position={12,0,2},fields={Profile="walker"}})
s:create("cube",{name="Walker marker",parent=actor.id,position={0,.5,0},scale={.45,1,.45}})
s:create("camera",{name="Main Camera",position={12,12,14},rotation={-45,0,0},fields={IsMainCamera=true}})

local info = n.stage()
assert(info.valid,info.error)
local preview = n.bake_stage()
local path = {start={12,0,2},goal={20,0,2}}
assert(n.probe{start={2,0,2},goal=path.start}.status=="unreachable")
assert(n.probe(path).status=="blocked")
n.set_silhouette{id=door.id,enabled=false}
assert(n.probe(path).status=="ready")
assert(n.probe_stage(path).status=="blocked") -- the authored gate stays closed
if kaiju.params().save then s:save() end
return {agent=actor.id,gate=gate.id,route=route.id,tiles=preview.tiles}
