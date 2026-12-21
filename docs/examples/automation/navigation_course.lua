-- Disposable navigation course. Run on a blank Stage. No save by default.
local s, n = kaiju.stage.current(), kaiju.navigation
assert(not n.stage().enabled, "use an empty Stage")
s:create("NavigationSettings",{name="Navigation",fields={SectorSize=16}})
for _,p in ipairs({
    {Name="walker", Step=.2}, {Name="wide",Radius=.85,Height=2,Step=.2},
    {Name="swimmer",Step=.2,SwimSpeed=2}
}) do
    s:create("NavigationProfile",{name=p.Name,fields=p})
end
local function deck(name,pos,size,roll)
    s:create("cube",{name=name,position=pos,scale=size,rotation={0,0,roll or 0},
        components={NavigationSurface={Role="walkable",Source="mesh"}}})
end

-- A gate at a tile boundary and a 1.3 m passage between permanent cuts.
deck("Causeway",{24,-.25,4},{48,.5,8})
for _,z in ipairs({1,7}) do
    s:create("NavigationCut",{name="Bollard "..z,position={10,1,z},scale={1,3,4.7}})
end
local gate=s:create("NavigationSilhouette",{name="Barrier",position={16,1,4},scale={.45,3,10}})
deck("Bridge",{24,3,4},{5,.4,16})
deck("Gentle ramp",{34,1,4},{6.35,.2,4},18)
deck("Raised platform",{40,1.85,4},{6,.4,4})
deck("Steep slope",{45,1.35,4},{3,.25,3},65)
for i=1,6 do
    deck("Step "..i,{25+i,.075*i,1.25},{1,.15*i,2})
end
-- Swimming occurs at feet height below the water surface.
s:create("NavigationWater",{name="Channel",position={8,.73,12},scale={16,1,8},
    fields={Depth=2,Current={.25,0}}})
for i=1,8 do
    local a=s:create("NavigationAgent",{name="Agent "..i,position={3+i%2,0,.4+i*.8}})
    s:create("cube",{name="Marker "..i,parent=a.id,position={0,.45,0},scale={.35,.9,.35}})
end
s:create("camera",{name="Main Camera",position={24,24,29},rotation={-45,0,0},fields={IsMainCamera=true}})
local info=n.bake_stage()
local test={start={3,0,4},goal={19,0,4}}
assert(n.probe(test).status=="blocked")
n.set_silhouette{id=gate.id,enabled=false}
assert(n.probe(test).status=="ready")
test.profile="wide"
assert(n.probe(test).status=="unreachable")
assert(n.probe{profile="swimmer",start={5,0,4},goal={5,0,13}}.status=="ready")
if kaiju.params().save then s:save("Course") end
return info
