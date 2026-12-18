local op=kaiju.params().op
local sp=kaiju.sprite
local asset="Content/Traveler.sprite"
if op=="clips" then
    local function cell(id,x)
        return {id=id,name=id,size={384,576},source={x,0,384,576},trim={0,0},pivot={192,288}}
    end
    return sp.save{texture="Content/Traveler.png",path=asset,pixelsPerUnit=64,
        regions={cell("open",0),cell("smile",384),cell("stride",768),cell("leap",1152)},
        clips={
          {id="walk",name="Walk",fps=4,loop=true,frames={{region="open",hold=2},{region="stride",hold=1,event="Step"}}},
          {id="jump",name="Jump",fps=2,pingPong=true,frames={{region="leap",hold=1},{region="open",hold=1}}}
        }}
end
local s=kaiju.stage.current()
local a=kaiju.animation
local sheet=sp.open{id=asset}.id
assert(sp.sample{id=sheet,clip="walk",time=.6}.region=="stride")
local camera=s:create("camera",{name="Frame",position=vec3(0,0,12),fields={Type=1,IsMainCamera=true,Width=16,Height=9}})
s:create("sprite",{name="Harbor",position=vec3(0,0,-3),fields={Texture=kaiju.assets.get("Content/Harbor.png").id,Size={21,11.8125},SortingLayer=-2}})
local function figure(name,x,clip)
    return s:create("sprite",{name=name,position=vec3(x,0,0),fields={Sprite=sheet,Region=clip and "" or "open",Clip=clip or "",Size={4,6},FlipX=true}})
end
local runner=figure("Runner",-3,"walk")
local jumper=figure("Jumper",3,"jump")
local actor=figure("Traveler",-10)
local voice=s:create("sound",{name="Chime",fields={SoundId=kaiju.assets.get("Content/Chime.wav").id,Trigger="greeting",Volume=.3}})
local panel=s:create("ui",{name="Dialogue",fields={StartHidden=true,Document=kaiju.ui.open{path="Content/Line.kui"}.asset}})
local owner=s:create("entity",{name="Director"})
local function key(t,x,curve) return {time=t,value=x,interpolation=curve} end
local function track(e,p,...) return {target=e and e.id,property=p,keys={...}} end
local intro={id="enter",name="Entrance",speed=1,duration=1,mode="once",tracks={
    track(nil,"transform.position",{time=0,value={-10,0,0},interpolation="bezier",out={-8,1,0}},{time=1,value={-2,0,0},["in"]={-4,1,0}})}}
local shot={id="shot",name="Last light",speed=1,duration=2,mode="once",
    children={{clip="enter",target=actor.id,start=0,speed=1}},tracks={
    track(camera,"transform.position",key(0,{0,0,12}),key(2,{1,0,12})),
    track(runner,"sprite.opacity",key(0,0)),track(jumper,"sprite.opacity",key(0,0)),
    track(actor,"sprite.region",key(0,"open","step"),key(1.2,"smile")),
    track(panel,"ui.dialogue.opacity",key(0,0),key(.8,0),key(1,1)),
    track(panel,"ui.line.reveal",key(0,0),key(1,0),key(2,1)),
    track(voice,"audio.play",key(1,"greeting")),track(owner,"event",key(1.2,"Welcome"))}}
a.save_sequence{id=owner.id,document={root="shot",autoplay=false,clips={shot,intro}}}
assert(#a.sample_sequence{id=owner.id,time=.5}==7)
s:save("Sequence")
