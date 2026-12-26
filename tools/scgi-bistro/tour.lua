local p=kaiju.params()
local city=p.scene=="Exterior"
local room=p.scene=="Interior"
local s=kaiju.stage.current()
local white=kaiju.material.open{path="Content/White.material"}
local stone=kaiju.material.open{path="Content/Debris_mat.material"}
local mesh=kaiju.assets.get("Debris.obj")
assert(mesh.mesh.Submeshes[1].Material==stone.id)
local function role(name,e,component,many)
    s:create("reference",{name=name.." role "..e.name,fields={Role=name,Target=e.id,Component=component,Many=many or false}})
end
local seq=s:create("entity",{name="Light and geometry replay"})
seq.components={["dynamic-sequence"]={hold=24,sweepFrames=6}}
role("Sequence",seq,"dynamic-sequence")
local outside={-3.8737,1.82,.7136}
local entrance={-.6571,1.7,-.9061}
local inside={1.4845,1.92,-1.7563}
local dining={.7085,1.37,-3.6456}
local camera=s:create("camera",{name="Guided tour",position=room and inside or outside,
    rotation=room and {-16,21,0} or {-4,-63,0},
    fields={IsMainCamera=true,FOV=65,NearPlane=.04,FarPlane=245}})
local path={
    approach={-2.8383,1.80,.0953},threshold={-.7222,1.85,-.8093},
    table=inside,["end"]={2.0192,1.90,-2.0293},entranceLook=entrance,
    tableLook=dining,endLook={.2482,1.4,-1.3309},travel=.075
}
if room then
    path.approach={1.7001,1.92,-1.829}
    path.threshold={1.568,1.92,-1.787}
    path.entranceLook=dining
elseif city then
    path.threshold={-3.85,1.85,.68}
    path.table={-4.4,1.72,.74}
    path.tableLook={-.63,3.35,-1.12}
    path["end"]=outside
    path.endLook=entrance
end
camera.components={["bistro-tour"]=path}
role("Camera",camera,"bistro-tour")
local sun=s:create("light",{name="Evening sun",rotation={-26.111,0,49.1113},position={0,6,2},
    fields={Type=0,Intensity=5,Ambient={0,0,0},Diffuse={1,.91,.79},Specular={1,.91,.79},CastsShadows=true}})
sun.components={["dynamic-solar"]={turn={8.3308,0,-10.4067}}}
role("Sun",sun,"dynamic-solar")
local lamp=s:create("light",{name="Inspection lamp",position=city and {-2.7,2.65,.12} or {.6458,2.86,-1.8488},
    fields={Type=1,Intensity=0,Constant=1,Linear=.1,Quadratic=1.5,
        Ambient={0,0,0},Diffuse={.14,.39,1},Specular={.14,.39,1},CastsShadows=true}})
lamp.components={["dynamic-lamp"]={power=9}}
role("Lamp",lamp,"dynamic-lamp")
s:create("light",{name="Threshold spotlight",position={-2.209,2.18,-.5645},rotation={23.531,0,52.002},
    fields={Type=2,Intensity=12,Constant=1,Linear=.1,Quadratic=.6,Cutoff=.91,OuterCutoff=.69,
        Ambient={0,0,0},Diffuse={1,.89,.7},Specular={1,.89,.7},CastsShadows=true}})
local building="Bistro_Research_Exterior_Paris_Building_01_paris_building_01_bottom_"
local function hinge(name)
    local leaf=s:get(name)
    leaf.components={["dynamic-pivot"]={sweep=78,hinge={-1.1697,.39,-1.76311}}}
    role("Door",leaf,"dynamic-pivot",true)
end
if city then hinge("dOORS_2") hinge(building.."4825") else hinge(building.."121") end
local x,y,z=1.26239,1.11,-1.09978
if city then x,y,z=-2.14807,.94,-.31696 end
local function piece(name,offset,height,distance,size,fragment)
    local pos={x+.424777*offset+.905298*distance,y+height-5,z+.905298*offset-.424777*distance}
    local opt={name="Replay "..name,position=pos,rotation={0,-64.863,0},scale=size,material=fragment and stone.id or white.id}
    if fragment then opt.mesh=mesh.id.."#mesh=wedge" end
    local e=s:create(fragment and "mesh" or "cube",opt)
    e.components={["dynamic-piece"]={lift=5}}
    role(name,e,"dynamic-piece")
end
piece("Wall",0,0,0,{1.2,1.42,.12},false)
piece("Insert",-.8,-.36,.09,{.32,.70,.28},false)
piece("Stone",0,-.71,0,{.98,1.1,.9},true)
piece("Chip",-.68,-.71,.04,{.4,.6,.52},true)
s:save()
return s:summary()
