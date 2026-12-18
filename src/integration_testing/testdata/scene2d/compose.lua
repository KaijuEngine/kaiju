-- Both projects use the same camera path and layout.
local scene=kaiju.params().scene
local pan=scene=="Pan"
local s=kaiju.stage.current()
assert(s:summary().count==0 and (pan or scene=="Illustration"))
local camera=s:create("camera",{name="Frame",position=vec3(0,0,12),fields={
    Type=1,IsMainCamera=true,Width=16,Height=9,FitMode=pan and 5 or 2,
    ReferenceWidth=320,ReferenceHeight=180,PixelsPerUnit=20,SafeArea=.05,
    FrameGuides=true,PixelPerfect=pan,IntegerScale=pan,SnapCamera=pan,SnapSprites=pan}})
local sheet=kaiju.sprite.open{id="Content/Lights.sprite"}
local lamp=sheet.document.regions[2].id
local function sprite(name,x,y,z,fields)
    return s:create("sprite",{name=name,position=vec3(x,y,z),fields=fields})
end
sprite("Sky",0,0,-2,{Texture=kaiju.assets.get("Content/Harbor.png").id,
    Size={16,9},LayerName="Harbor",SortingLayer=-2,Parallax={.5,1},RepeatX=true})
sprite("Traveler",-3.337,-.713,0,{Texture=kaiju.assets.get("Content/Traveler.png").id,
    Size=pan and {1.6,2.4} or {3.2,4.8},LayerName="Actors",SortY=true,SortOrigin={0,-1},FlipX=true})
sprite("Beacon",.012,2.35,0,{Sprite=sheet.id,Region=lamp,Size={.8,.8},LayerName="Lights",SortingLayer=1})
sprite("Guide",-5.25,2.35,0,{Sprite=sheet.id,Region=lamp,Size={.6,.6},CameraRelative=true,
    LayerName="Lights",SortingLayer=1,Order=1})
-- The simulation travels continuously at one unit per second.
kaiju.animation.create{id=camera.id,name="Pan",autoplay=false,keyframes={
    {time=0,position=vec3(0,0,12)}, {time=1,position=vec3(1,0,12)}
}}
local rows=kaiju.stage.draw_order{camera=camera.id,width=640,height=360}
assert(rows[1].name=="Sky" and rows[2].name=="Traveler" and rows[3].name=="Beacon" and rows[4].name=="Guide")
assert(math.abs(rows[2].worldPosition[1]+3.337)<.0001)
assert(math.abs(rows[2].displayPosition[1]+(pan and 3.35 or 3.337))<.0001)
s:save(scene)
