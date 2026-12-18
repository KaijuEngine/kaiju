-- Create a complete editable scene after importing the source art.
local p=kaiju.params()
if p.input then
    local map=kaiju.input.current()
    local actions={{name="reset",bindings={{key="R"}}}}
    if p.scene=="RPG" then
        for _,key in ipairs({"Up","Down","Left","Right"}) do
            table.insert(actions,{name=string.lower(key),bindings={{key=key}}})
        end
    end
    return kaiju.input.save{revision=map.revision,actions=actions}
end
local s=kaiju.stage.current()
assert(s:summary().count==0)
s:create("camera",{name="Frame",position=vec3(0,0,12),
    fields={Type=1,IsMainCamera=true,Width=16,Height=9}})
local function texture(id)
    return kaiju.assets.get("Content/"..id..".png").id
end
local function image(name,asset,x,y,w,h,order,components,parent)
    return s:create("sprite",{name=name,position=vec3(x,y,0),parent=parent,components=components,
        fields={Texture=texture(asset),Size={w,h},Order=order,SortY=true}})
end
local function role(name,actor,component)
    s:create("reference",{name=name.." link",fields={Role=name,Target=actor.id,Component=component}})
end
if p.scene=="RPG" then
    local map=s:create("grid",{name="Island",fields={CellSize={1,1},Origin={-.5,-.5}}})
    local layer=s:create("tileLayer",{name="Meadow",parent=map.id,fields={Tileset="Content/Meadow.sprite",SortingLayer=-2}})
    local function paint(tile,x,y,right,top)
        kaiju.stage.paint_tiles{id=layer.id,tool="rectangle",tile=tile,from={x=x,y=y},to={x=right,y=top}}
    end
    paint("pond",-8,-4,8,4)
    for _,x in ipairs({-7,1}) do
        paint("grass",x,-2,x+6,2)
        paint("grass",x+1,-3,x+5,3)
    end
    paint("herbs",-4,0,4,0)
    paint("herbs",-4,1,-4,2)
    for _,pt in ipairs({{-7,-3},{-3,4},{-1,3},{0,-2},{2,-4},{6,4},{7,-3}}) do
        paint("lily",pt[1],pt[2],pt[1],pt[2])
    end
    for i,pt in ipairs({{-6,2},{-5,-2},{-2,1},{-3,-2},{2,-1},{3,2},{5,2},{6,-2}}) do
        image("Pine "..i,"Pine",pt[1],pt[2]+.38,1.4,1.8,0,{shape2d={Size={.75,.95}}})
    end
    local keeper=image("Keeper","Keeper",4,0,1.2,1.5,0)
    local sun=image("Sun","Sun",-4,2,1.15,1.15,2)
    local hero=image("Hero","Traveler",-4,0,1,1.5,0,{
        ["dawn-quest"]={meadow=layer.id,sun=sun.id,keeper=keeper.id,lift=1}})
    role("Traveler",hero,"dawn-quest")
    role("Walkable",layer,"engine_entity_data_tilemap.LayerEntityData")
else
    image("Felt","Felt",0,0,16,9,-1)
    local board=s:create("entity",{name="Table",components={["sky-table"]={memory=1}}})
    role("Board",board,"sky-table")
    for i,face in ipairs({"Sun","Moon","Star","Moon","Star","Sun"}) do
        image("Card "..i,"Back",((i-1)%3-1)*3.4,i<=3 and 1.85 or -1.85,2.4,3.2,1,{
            shape2d={Size={2.4,3.2}},["sky-card"]={face=texture(face)}},board.id)
    end
end
s:save(p.scene)
