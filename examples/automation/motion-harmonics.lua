-- Deterministic procedural motion. Change petals with motion.set.
kaiju.motion.draw{
    width=960,height=540,duration=8,loop=true,background="#100D20",
    parameters={petals=5},seed=77,
    shapes={
        {type="text",text="Harmonics",x=54,y=240,align="left",size=53,bold=true,fill="#F7F1FF"},
        {type="text",text="POLAR WAVES",x=58,y=304,align="left",size=15,tracking=6,fill="#AC96D9"},
    },
    script=[[
        local s={}
        local tau, phase=2*math.pi,time*math.pi/4
        for j=0,23 do
            local path={}
            local f=j/23
            for i=0,180 do
                local a=tau*i/180
                local r=122+66*f+45*math.sin(parameters.petals*a+phase+f*3)+13*math.cos(3*a-phase)
                path[i+1]={i==0 and "M" or "L",655+r*math.cos(a),270+r*math.sin(a)}
            end
            s[#s+1]={type="path",commands=path,stroke={linear={"#FE7BD9","#69E9ED"}},
                strokeWidth=1.4,opacity=.45+.4*f,blend="additive",roundJoins=true}
            local tip=path[1+math.floor(math.random()*180)]
            s[#s+1]={type="circle",x=tip[2],y=tip[3],radius=2.4,fill="#FFF4FF",
                glow={color="#FF89FF99",blur=4}}
        end
        return s
    ]]
}
kaiju.motion.seek{time=1.5}
