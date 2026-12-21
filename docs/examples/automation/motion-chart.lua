-- Illustrative data. The animated dot and the curve share a path and easing.
local ink, blue, muted = "#142C41", "#1856E9", "#49647C"
local shapes, tracks = {}, {}
local function add(s) shapes[#shapes+1]=s end
local function label(text,x,y,size,fill,align)
    add{type="text",text=text,x=x,y=y,size=size,fill=fill,align=align or "left",font="JetBrainsMono-Regular"}
end
label("RENDERING   /   SIMULATED DATA",55,52,15,blue)
add{type="text",text="Frame throughput",size=43,bold=true,x=52,y=107,align="left",fill=ink}
add{type="text",id="count",text="0",size=74,x=827,y=86,bold=true,align="right",fill=blue}
label("FPS",844,105,24,blue)
local curve, samples, lengths = {}, {}, {0}
for i=0,3 do
    local y=446-i*88
    add{type="line",x=105,y=y,x2=904,y2=y,stroke="#B9CAD7",strokeWidth=1}
    label(tostring(i*50),88,y,15,muted,"right")
end
local values={36,52,46,81,75,107,99,133,123,144}
for i,v in ipairs(values) do
    local x,h=140+(i-1)*81,1.76*v
    local id="bar"..i
    add{type="rect",id=id,x=x,y=446-h,width=40,height=h,pivot={20,h},radius=5,
        fill={radial={"#91BFFF","#C4DEFF"}}}
    tracks[#tracks+1]={target=id,property="scaleY",from=0,to=1,duration=.6,start=(i-1)*.15,ease="outCubic"}
    label(string.format("%02d",i),x+20,476,15,muted,"center")
    curve[i]={i==1 and "M" or "L",x+20,446-h}
    if i>1 then
        local rise=h-1.76*values[i-1]
        lengths[i]=lengths[i-1]+math.sqrt(81*81+rise*rise)
    end
end
-- Use the same distance at each sample for the marker, stroke and counter.
for i,v in ipairs(values) do
    samples[i]={time=2*lengths[i]/lengths[#values],value=v}
end
tracks[#tracks+1]={target="count",property="number",keyframes=samples}
add{type="path",id="line",commands=curve,stroke=blue,strokeWidth=4,roundJoins=true,roundCaps=true}
add{type="circle",id="tip",radius=9,fill=blue,stroke="#FFFFFF",strokeWidth=3}
tracks[#tracks+1]={target="line",property="trimEnd",from=0,to=1,duration=2}
tracks[#tracks+1]={target="tip",property="follow",path=curve,from=0,to=1,duration=2}
kaiju.motion.draw{width=960,height=540,duration=3,background="#F4F8FC",
    shapes=shapes,tracks=tracks}
kaiju.motion.seek{time=2.5}
