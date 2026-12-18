local sheet="Content/Terrain.sprite"
if kaiju.params().op=="sheet" then
    local regions,tiles={},{}
    for i,name in ipairs({"Grass","Path","Flower"}) do
        local id=name:lower()
        regions[i]={id=id,name=name,source={(i-1)*16,0,16,16},size={16,16},pivot={8,8},trim={0,0}}
        tiles[i]={id=id,name=name,region=id,pivot={8,8},allowRotate=true,allowFlipX=true,allowFlipY=true,metadata={terrain=id}}
    end
    return kaiju.sprite.save{texture="Content/Terrain.png",path=sheet,pixelsPerUnit=16,regions=regions,tiles=tiles}
end
local s=kaiju.stage.current()
s:create("camera",{name="Frame",position=vec3(0,0,12),fields={Type=1,IsMainCamera=true,Width=16,Height=9}})
local grid=s:create("grid",{name="Map",fields={CellSize={1,1},Origin={-.5,-.5}}})
for i,name in ipairs({"Ground","Flowers"}) do
    s:create("tileLayer",{name=name,parent=grid.id,fields={Tileset=sheet,SortingLayer=i==1 and -2 or 2}})
end
s:create("sprite",{name="Traveler",position=vec3(-3.25,.6,0),fields={Texture="Content/Traveler.png",Size={2,3}}})
local paint=kaiju.stage.paint_tiles
paint{id="Ground",tile="grass",tool="rectangle",from={x=-10,y=-5},to={x=10,y=5}}
paint{id="Ground",tile="path",tool="rectangle",from={x=-10,y=-1},to={x=10,y=1}}
for _,p in ipairs({{-5,3},{-6,3},{4,2},{5,-3},{-4,-2},{-3,-1},{-6,-3},{7,3}}) do
    paint{id="Flowers",tile="flower",x=p[1],y=p[2]}
end
s:save("Tiles")
