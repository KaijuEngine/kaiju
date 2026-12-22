-- Match integrationtest=motion. All times are illustrative.
local mint, orange, violet = "#64F5CE", "#FF966B", "#A99AFF"
local paper, muted, hair = "#F2F6FF", "#9AABC6", "#304058"
local shapes = {}
local function add(s)
    shapes[#shapes+1] = s
    return s
end
local function label(x,y,size,text,fill,align)
    return add{type="text",x=x,y=y,size=size,text=text,fill=fill,align=align or "left"}
end
local function mono(x,y,text,fill,align)
    label(x,y,16,text,fill,align).font = "JetBrainsMono-Regular"
end
local function line(x,y,x2,y2,color,width)
    add{type="line",x=x,y=y,x2=x2,y2=y2,stroke=color,strokeWidth=width or 1}
end

add{type="ellipse",x=1070,y=315,rx=460,ry=420,fill={radial={"#32488445","#131D3600"}},blend="additive"}
add{type="image",key="kaiju-icon.png",x=54,y=35,width=46,height=46}
local brand=label(114,57,19,"KAIJU ENGINE",paper)
brand.bold,brand.tracking=true,2
mono(1224,57,"MOTION    /    SAMPLE DATA",muted,"right")
line(56,103,1224,103,hair)
label(53,162,54,"Frame budget",paper).bold=true
mono(58,221,"60 FPS TARGET    /    LAST 10 SECONDS",muted)

for i=0,4 do
    local y=288+i*74
    mono(58,y,string.format("%2d",20-i*5),muted)
    line(105,y,795,y,hair)
end
for i=0,5 do mono(105+i*138,617,(i*2).."s",muted,"center") end
for i=0,45 do
    local x=105+i*15
    line(x,337,x+8,337,orange,1.5)
end
mono(795,315,"16.7 ms",orange,"right")
local heights={477,457,466,421,445,452,421,387,409,398,452,469,441,435,396,376,388,369,420,430,407,421,410}
local path={{"M",105,heights[1]}}
for i=2,#heights do
    local x=105+(i-1)*690/22
    path[i]={"C",x-16,heights[i-1],x-16,heights[i],x,heights[i]}
end
local area={table.unpack(path)}
table.insert(area,{"L",795,584})
table.insert(area,{"L",105,584})
table.insert(area,{"Z"})
add{type="group",clip={105,338,690,246},children={
    {type="path",commands=area,fill={linear={"#607DFF18","#52FFC531"}},strokeWidth=0},
    {type="path",commands=path,stroke={linear={"#928BFF",mint}},strokeWidth=4,roundJoins=true,
        glow={color="#64F5CE30",blur=5}}
}}
local tip=kaiju.motion.path{commands=path,t=1}.point
add{type="circle",x=tip[1],y=tip[2],radius=7,fill=mint,glow={color="#48FAD477",blur=9},stroke="#0E1628",strokeWidth=3}

add{type="rect",x=857,y=142,width=367,height=500,radius=24,fill="#162137",stroke=hair,
    shadow={color="#050A1666",y=10,blur=14}}
local dial={}
for i=0,59 do
    table.insert(dial,{type="group",rotation=i*6,children={
        {type="rect",x=-1,y=-140,width=2,height=6,fill="#53617C"}
    }})
end
local parts={{mint,-88,155,"Rendering","7.4 ms"},{violet,71,91,"Simulation","4.4 ms"},{orange,166,100,"Available","4.9 ms"}}
for i,part in ipairs(parts) do
    table.insert(dial,{type="arc",radius=112,start=part[2],sweep=part[3],stroke=part[1],strokeWidth=20})
end
add{type="group",x=1040,y=313,children=dial}
label(1040,300,52,"11.8",paper,"center").bold=true
mono(1040,344,"ms / frame",muted,"center")
for i,part in ipairs(parts) do
    local y=496+(i-1)*49
    add{type="circle",x=897,y=y,radius=6,fill=part[1]}
    label(920,y,19,part[4],paper)
    mono(1187,y,part[5],paper,"right")
end
line(56,667,1224,667,hair)
mono(56,692,"01    /    FRAME TIME (ms)",muted)
mono(1224,692,"1280 x 720    /    LOGICAL CANVAS",muted,"right")

return kaiju.motion.draw{width=1280,height=720,background={linear={"#101B30","#0A1020"}},shapes=shapes}
