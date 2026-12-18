local op=kaiju.params().op
if op=="input" then
    local map=kaiju.input.current()
    return kaiju.input.save{revision=map.revision,actions={
        {name="ask",bindings={{key="Left"}}},
        {name="wait",bindings={{key="Right"}}},
        {name="back",bindings={{key="Space"}}}}}
end
local ui,path=kaiju.ui,"Content/Letter.kui"
if op=="create" or op=="edit" or op=="restore" or op=="check" then
    local d
    if op=="create" then
        d=ui.create{path=path,source=[[
<kui version="1">
  <action name="ask"/><action name="wait"/><action name="back"/>
  <style>
    body { margin:0; color:#fff5e2; font-size:18px; }
    .box { position:absolute; left:5%; top:65%; width:90%; height:32%; background-color:#11253f;
           border:2px solid #70d8cd; box-sizing:border-box; border-radius:10px; }
    .name { position:absolute; top:8%; left:4%; color:#70d8cd; font-weight:bold; font-size:15px; }
    .line { position:absolute; top:29%; left:4%; }
    button { position:absolute; top:58%; width:44%; height:32%; color:#ffdc98; background-color:#254561; border-radius:6px; font-size:15px; }
    button:hover { background-color:#35617a; }
    #ask { left:4%; }
    #wait { left:52%; }
    #back { left:28%; }
  </style>
  <body key="root">
    <div key="box" class="box">
      <div key="speaker" id="speaker" class="name">Traveler</div>
      <div key="line" id="line" class="line">The last boat leaves at dawn.</div>
      <button key="ask" id="ask" onclick="ask">Left / My letter?</button>
      <button key="wait" id="wait" onclick="wait">Right / Wait</button>
      <button key="back" id="back" onclick="back">Space / Return</button>
    </div>
  </body>
</kui>]]}
    else
        d=ui.open{path=path}
        assert(string.find(ui.source{},op=="restore" and "Courier" or "Traveler",1,true))
        if op=="check" then return end
        d=ui.patch{revision=d.revision,edits={{op="text",key="speaker",value=op=="restore" and "Traveler" or "Courier"}}}
    end
    ui.validate{}
    return ui.save{revision=d.revision}
end
local s=kaiju.stage.current()
local voice=kaiju.assets.get("Content/HarborVoice.wav").id
local portrait=kaiju.assets.get("Content/Traveler.png").id
if op=="stage" then
    s:create("camera",{name="Frame",position=vec3(0,0,12),fields={Type=1,IsMainCamera=true,Width=16,Height=9}})
    s:create("sprite",{name="Harbor",position=vec3(0,0,-3),fields={Texture=kaiju.assets.get("Content/Harbor.png").id,Size={16,9},SortingLayer=-2}})
    local actor=s:create("sprite",{name="Traveler",position=vec3(-3,0,0),fields={Texture=portrait,Size={4,6},FlipX=true}})
    local director=s:create("ui",{name="Director",fields={Document=ui.open{path=path}.asset},
        components={sound={SoundId=voice,Trigger=voice,Volume=.7},["harbor-story"]={letters=1,locale="fr"}}})
    local clip={id="greet",name="Greeting",speed=1,duration=1,mode="once",tracks={
        {target=actor.id,property="transform.position",keys={{time=0,value={-3,0,0}},{time=1,value={-1,0,0}}}}}}
    kaiju.animation.save_sequence{id=director.id,document={root="greet",autoplay=false,clips={clip}}}
    return s:save("Dialogue")
end
local d=kaiju.dialogue
if op=="dialogue" then
    local function back() return {{id="back",text="Space / Return",key="return",next="intro"}} end
    local doc={version=1,start="intro",locale="en",
        characters={{id="guide",name="Traveler",portrait=portrait}},
        nodes={
            {id="intro",character="guide",text="The last boat leaves at dawn.",position={0,100},choices={
                {id="ask",text="Left / My letter?",condition="letter",next="letter"},
                {id="wait",text="Right / Wait",next="dawn"}}},
            {id="letter",character="guide",text="I kept your letter.",position={320,0},voice=voice,sequence=s:get("Director").id,choices=back()},
            {id="dawn",character="guide",text="Then we will watch the sun rise.",position={320,220},choices=back()}},
        locales={fr={["@guide"]="Voyageuse",intro="Le dernier bateau part à l'aube.",
            ["intro/ask"]="Gauche / Ma lettre ?",["intro/wait"]="Droite / Attendre",
            letter="J'ai gardé ta lettre.",dawn="Alors regardons le soleil se lever.",["return"]="Espace / Retour"}}}
    return d.save{revision=d.open{}.revision,document=doc}
end
local line=d.preview{locale="fr",node="intro",choice="ask",flags={letter=true}}
assert(line.name=="Voyageuse" and line.text=="J'ai gardé ta lettre." and line.voice==voice and line.sequence==s:get("Director").id and line.portrait==portrait)
assert(#d.preview{locale="fr"}.choices==1 and d.validate{}.valid)
