-- Orbital title. Play with kaiju.motion.play{} after loading the shot.
local shapes, tracks = {}, {}
local function add(s) shapes[#shapes+1]=s end
local function animate(t) tracks[#tracks+1]=t end
local gold, ice = "#FFBA75", "#FFF5DF"
math.randomseed(17)
for i=1,180 do
    add{type="circle", x=math.random(960), y=math.random(540), radius=math.random()*.9+.35,
        opacity=math.random()*.65, fill=ice}
end
add{type="circle", x=480, y=235, radius=380, fill={radial={"#FC72264D","#FC722600"}}}
-- The orbits share a local origin with the eclipse.
local orbits = {}
for i=1,6 do
    local id="orbit"..i
    orbits[i]={type="arc", id=id, radius=121+i*24, start=180+i*24, sweep=342,
        stroke=i==1 and gold or "#FDB88499", strokeWidth=i==1 and 2 or 1,
        scale={1,.32}, rotation=-25+i*2}
    animate{target=id, property="trimEnd", from=0, to=1, start=i*.07, duration=2.2, ease="inOutCubic"}
end
orbits[7]={type="circle",radius=94,fill={linear={"#13162B","#391F32"}},
    stroke=gold,strokeWidth=1.5,glow={color="#FD6822E0",blur=32}}
orbits[8]={type="arc",radius=94,start=188,sweep=116,stroke=ice,strokeWidth=4,
    glow={color=gold,blur=6},roundCaps=true}
add{type="group",id="system",x=480,y=212,children=orbits}
animate{target="system",property="rotation",from=-22,to=12,duration=5}
animate{target="system",property="scale",from={.45,.45},to={1,1},duration=3,ease="outExpo"}
add{type="text",id="title",x=480,y=370,text="KAIJU",size=92,bold=true,tracking=26,fill=ice}
add{type="text",id="caption",x=480,y=452,text="E N G I N E",size=17,tracking=7,fill=gold}
animate{target="title",property="y",unit="glyph",stagger=.09,from=42,to=0,start=.4,duration=.85,ease="outExpo"}
animate{target="title",property="opacity",unit="glyph",stagger=.09,from=0,to=1,start=.4,duration=.5}
animate{target="caption",property="opacity",start=1.1,duration=.6,from=0,to=1}
kaiju.motion.draw{width=960,height=540,duration=5,background="#090E20",shapes=shapes,tracks=tracks}
kaiju.motion.seek{time=2.5}
