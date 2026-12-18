local op=kaiju.params().op
local sp=kaiju.sprite
local hero="Content/Hero.sprite"
local frame="Content/Frame.sprite"
local dialogue="Content/Dialogue.kui"
if op=="import" or op=="update" then
    local req={path=hero}
    if op=="import" then req.images={"Content/Traveler.png","Content/Scarf.png"} end
    local p=sp.preview_import(req)
    assert(#p.document.layers==2 and #p.changes>0)
    if op=="update" then
        local old=sp.open{id=hero}.document
        local layer=p.document.layers[2]
        assert(layer.name=="Ribbon" and layer.offset[1]==9 and layer.id==old.layers[2].id)
        assert(p.document.variations[2].layers[2]==layer.id)
    end
    req.revision=p.revision
    sp.apply_import(req)
elseif op=="variations" then
    local asset=sp.open{id=hero}
    local parts=asset.document.layers
    parts[2].name="Ribbon"
    parts[2].offset[1]=9
    sp.save{id=asset.id,revision=asset.revision,layers=parts,variations={
        {id="plain",name="Plain",layers={parts[1].id}},
        {id="dressed",name="Dressed",layers={parts[1].id,parts[2].id}}}}
elseif op=="panel" then
    sp.save{texture="Content/Frame.png",path=frame,pixelsPerUnit=10,regions={{
        id="box",name="Panel",size={16,16},source={0,0,16,16},trim={0,0},pivot={8,8},
        borders={insets={4,4,4,4},x="repeat",y="mirror",fill=true}}}}
elseif op=="stage" then
    local s=kaiju.stage.current()
    s:create("camera",{name="Frame",position=vec3(0,0,10),fields={Type=1,IsMainCamera=true,Width=16,Height=9}})
    s:create("sprite",{name="Sign",position=vec3(2,0,0),fields={
        Sprite=sp.open{id=frame}.id,Region="box",DrawMode=2,Size={8,3}}})
    s:create("sprite",{name="Traveler",position=vec3(-4,0,0),fields={
        Sprite=sp.open{id=hero}.id,Variation="dressed",Size={4,6}}})
    s:save("Artwork")
else
    local ui=kaiju.ui
    local d
    if op=="dialogue" then
        d=ui.create{path=dialogue,source=[[
<kui version="1">
  <style>
    body { margin:0; background-color:#122033; color:#ffffff; }
    .dialogue { margin:40px; width:320px; height:120px; padding:20px;
       border-image-source:url(']]..sp.open{id=frame}.id..[[#box'); }
  </style>
  <body key="root"><div key="box" class="dialogue">Welcome back.</div></body>
</kui>]]}
    else
        d=ui.open{path=dialogue}
        d=ui.patch{revision=d.revision,edits={{op="css",selector=".dialogue",name="width",value=op=="wide" and "400px" or "320px"}}}
    end
    ui.validate{}
    ui.save{revision=d.revision}
end
