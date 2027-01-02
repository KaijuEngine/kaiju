-- Anatomy of a frame. Six four-second shots, sampled from one clock.
-- The Go integration example sets live=1 to reveal a real mesh behind shot 5.
kaiju.motion.draw{
    width=1280, height=720, duration=24, parameters={live=0, turns=3},
    script=[=[
local s = {}
local function add(shape)
    s[#s+1] = shape
    return shape
end
local ink, paper, soft, rule = "#101116", "#FFF9EB", "#B3B5BF", "#383A43"
local hot, gold, ice = "#FF5834", "#FFC979", "#84DADB"
local sin, cos, pi = math.sin, math.cos, math.pi
local shot = math.min(6, 1+math.floor(time/4))
local t = time-4*(shot-1)
local function ease(v)
    return 1-(1-math.max(0,math.min(1,v)))^4
end
local function rect(x,y,w,h,color)
    if w>0 and h>0 then
        return add{type="rect",x=x,y=y,width=w,height=h,fill=color}
    end
end
local function line(x,y,u,v,color,weight)
    return add{type="line",x=x,y=y,x2=u,y2=v,stroke=color,strokeWidth=weight or 1}
end
local function dot(x,y,r,color)
    return add{type="circle",x=x,y=y,radius=r,fill=color}
end
local function text(x,y,value,size,color,font,align,tracking)
    return add{type="text",x=x,y=y,text=value,size=size,fill=color,
        font=font or "JetBrainsMono-Regular",align=align or "left",tracking=tracking or 0}
end
local function title(x,y,value,size,color,delay,align)
    local p = ease((t-delay)/1.1)
    local label = text(x,y+42*(1-p),value,size,color,"OpenSans-ExtraBold",align,-size*.055)
    label.opacity = p
    return label
end
local function stroke(pts,color,w)
    return add{type="path",commands=pts,stroke=color,strokeWidth=w,roundCaps=true}
end

-- A twisted bundle of isolines. Each strand has the same phase at both ends.
local function orbit(x,y,r)
    for j=0,37 do
        local f = j/37
        local pts = {}
        for i=0,168 do
            local a = i*pi/84
            local phase = parameters.turns*a+.9*t+f*2.6
            local radius = r*(.82+.22*sin(phase)+.13*f)
            pts[#pts+1] = {i==0 and "M" or "L",x+radius*cos(a),y+radius*sin(a)}
        end
        local p = stroke(pts,{linear={hot,gold}},1.7)
        p.opacity = .38+.62*f
        p.trim = {0,ease((t-.32*f)/1.9)}
        if j%9==1 then
            local pt = pts[1+math.floor((j*13+t*27)%168)]
            dot(pt[2],pt[3],4,paper).opacity = ease(t-1)
        end
    end
end

local live = shot==5 and parameters.live==1
if not live then rect(0,0,width,height,ink) end
if shot==1 then
    orbit(919,350,229)
    text(67,176,"KAIJU ENGINE",19,hot,nil,nil,4)
    title(58,274,"Anatomy",111,paper,0)
    title(58,385,"of a frame",111,paper,.09)
    rect(68,493,74*ease(t-.3),5,hot)
    text(165,494,"1 / 60 SECOND",18,soft,nil,nil,2).opacity = ease(t-.5)
elseif shot==2 then
    title(60,152,"From input to pixels",74,paper,0)
    -- Trace three signals through two shared stages of the pipeline.
    local colors = {gold,hot,ice}
    for i,name in ipairs({"KEYBOARD","POINTER","GAMEPAD"}) do
        local y = 259+i*86
        text(68,y,name,21,colors[i])
        local lane = 431+(i-2)*18
        local route = {{"M",213,y},{"C",294,y,375,lane,456,lane},{"L",1177,lane}}
        stroke(route,rule,2)
        local q = ease((t-i*.14)/2.5)
        stroke(route,colors[i],3).trim = {0,q}
        for j=0,3 do
            local u = (t*.45+.09*i+j*.25)%1
            local x = 213+964*u
            local a = math.min(1,(x-213)/243)
            local v = y+(lane-y)*a*a*(3-2*a)
            if u<=q then dot(x,v,5,colors[i]).glow = {color=colors[i].."77",blur=6} end
        end
    end
    for i,name in ipairs({"Host","Drawings","Screen"}) do
        local x = 510+(i-1)*301
        local box = rect(x-104,379,208,104,ink)
        box.stroke,box.strokeWidth,box.radius = i==3 and hot or soft,2,12
        text(x,431,name,30,paper,"OpenSans-Bold","center")
        text(x,522,({"UPDATE","SUBMIT","PRESENT"})[i],15,soft,nil,"center",2)
    end
elseif shot==3 then
    title(60,152,"The frame budget",74,paper,0)
    text(1212,166,"60 FPS   /   EXAMPLE",19,soft,nil,"right")
    local x, colors = 68, {hot,gold,ice}
    for i,v in ipairs({7.4,4.4,4.9}) do
        local p = ease((t-i*.12)/1.65)
        local w = 1144*v/16.7
        rect(x,295,w-6,129,rule)
        rect(x,295,(w-6)*p,129,colors[i])
        text(x,262,({"RENDERING","SIMULATION","AVAILABLE"})[i],18,colors[i],nil,nil,2)
        text(x+22,360,string.format("%.1f ms",p*v),36,ink).opacity = ease(p-.5)
        x=x+w
    end
    for i=0,16 do
        local pos = 68+1144*i/16.7
        line(pos,438,pos,i%4==0 and 462 or 448,soft)
        if i%4==0 then text(pos,488,tostring(i),18,soft,nil,"center") end
    end
    text(68,572,"1000 ms  /  60 frames",25,soft)
    text(1212,565,"16.7 ms per frame",39,paper,"OpenSans-Bold","right")
elseif shot==4 then
    title(58,213,"A curve",86,paper,0)
    title(58,301,"in space",86,paper,.08)
    text(68,425,"x = (2 + cos 3u) cos 2u",21,gold)
    text(68,465,"y = (2 + cos 3u) sin 2u",21,gold)
    text(68,505,"z = sin 3u",21,hot)
    local pts = {}
    for i=0,312 do
        local a = i*pi/156
        local r = 91*(2+cos(3*a))
        local x,y = 876+r*cos(2*a+t*.28),360+r*sin(2*a+t*.28)
        pts[#pts+1] = {i==0 and "M" or "L",x,y}
        if i%6==0 then dot(x,y,3+2*sin(3*a),soft) end
    end
    stroke(pts,{linear={hot,gold}},5).trim = {0,ease(t/3.2)}
    local pt = pts[1+math.floor((t*86)%312)]
    dot(pt[2],pt[3],10,paper).glow={color=hot,blur=17}
elseif shot==5 then
    -- A projected wire study for standalone export. The runtime instead
    -- supplies a shaded, rotating tube in the world's depth-tested pass.
    if not live then
        for j=0,25 do
            local pts = {}
            local b = j*pi/13
            for i=0,240 do
                local a = i*pi/120
                local r = 77*(2+cos(3*a)) + 31*cos(b)
                local x,y,z = r*cos(2*a),r*sin(2*a),77*sin(3*a)+31*sin(b)
                local v = t*.68
                local xp,zp = x*cos(v)+z*sin(v),z*cos(v)-x*sin(v)
                pts[#pts+1] = {i==0 and "M" or "L",640+xp,360-.88*y+.475*zp}
            end
            stroke(pts,{linear={gold,hot}},1.5).opacity=.42+.5*math.abs(cos(b))
        end
    end
    text(68,314,"TREFOIL",19,hot,nil,nil,3)
    text(68,358,live and "3D mesh" or "Wireframe",32,paper,"OpenSans-Bold")
    text(68,405,"p = 2   q = 3",17,soft)
    for _,x in ipairs({340,940}) do
        for _,y in ipairs({90,630}) do
            line(x,y,x+(640-x)*.08,y,soft,2)
            line(x,y,x,y+(360-y)*.09,soft,2)
        end
    end
    text(1212,358,string.format("%03d",math.floor(t*39)).." DEG",24,ice,nil,"right")
    text(1212,399,"Y ROTATION",15,soft,nil,"right",2)
else
    orbit(640,353,231)
    rect(0,239,1280,232,ink)
    title(640,336,"Kaiju Engine",125,paper,.05,"center")
    text(640,446,"KAIJUENGINE.COM",17,soft,nil,"center",4).opacity=ease(t-1)
end

-- Sheet registration, playhead and a wipe centered on every editorial cut.
local names = {"INTRODUCTION","ARCHITECTURE","PERFORMANCE","MATHEMATICS","RENDERING","CREDITS"}
for j=0,2 do line(68+10*j,54,76+10*j,35,hot,5) end
text(116,44,"KAIJU   /   MOTION",16,paper,nil,nil,1)
text(1212,44,string.format("0%d   /   %s",shot,names[shot]),16,soft,nil,"right",1)
line(68,655,1212,655,rule,2)
rect(68,654,1144*time/24,2,hot)
for j=0,6 do
    local x = 68+1144*j/6
    dot(x,655,4,j*4<=time and hot or soft)
end
if shot<6 and t>3.7 then rect(0,0,1280*((t-3.7)/.3)^2,720,hot) end
if shot>1 and t<.3 then rect(1280*ease(t/.3),0,1280,720,hot) end
return s
]=]
}
kaiju.motion.seek{time=2.5}
