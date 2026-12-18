local params=kaiju.params()
local wide=params.projection=="isometric"
local w=wide and 32 or 16
local sheet="Content/Meadow.sprite"
if params.op=="sheet" then
    local regions,tiles={},{}
    for i,id in ipairs({"grass","herbs","shore","pond","lily"}) do
        local pivot={w/2,8}
        regions[i]={id=id,name=id,source={(i-1)*w,0,w,16},size={w,16},pivot=pivot,trim={0,0}}
        tiles[i]={id=id,name=id,region=id,pivot=pivot,terrain=i<=3 and "meadow" or "water",
            weight=i==1 and 3 or 1,metadata={navigation=i<=3 and "land" or "water",cost=i<=3 and "1" or "-1"}}
    end
    tiles[3].neighbors={E="water"}
    return kaiju.sprite.save{texture="Content/Meadow.png",path=sheet,pixelsPerUnit=16,tiles=tiles,regions=regions}
end
local s=kaiju.stage.current()
s:create("camera",{name="Frame",position=vec3(0,0,12),fields={Type=1,IsMainCamera=true,Width=24,Height=13.5}})
local grid=s:create("grid",{name="Island",fields={Projection=params.projection,CellSize={w/16,1},Origin={-w/32,-.5}}})
s:create("tileLayer",{name="Marsh",parent=grid.id,fields={Tileset=sheet,Stream=true}})
local m=kaiju.stage
local path={}
for y=-5,5 do
    local n=math.floor(math.sqrt(36-y*y))
    local d=(y%2==0) and 1 or -1
    table.insert(path,{x=-n*d,y=y})
    table.insert(path,{x=n*d,y=y})
end
local q={id="Marsh",tool="terrain",path=path,tile="grass",seed=71}
assert(m.paint_tiles(q).changed>95)
assert(m.preview_tiles(q).changed==0)
q.tile="pond"
q.path={{x=2,y=1},{x=2,y=2},{x=1,y=3},{x=0,y=3}}
m.paint_tiles(q)
q.path={{x=-260,y=0},{x=-255,y=0}}
m.paint_tiles(q)
q.path={{x=256,y=0},{x=257,y=0}}
q.tile="grass"
m.paint_tiles(q)
assert(m.tile{id="Marsh",x=0,y=0}.cell.tile~="shore")
s:save(params.name)
