-- Run once with save permission in a project. Use motion.open and the
-- returned revision for subsequent changes to this path.
local m = kaiju.motion
assert(kaiju.supports("motion.content"))
m.draw{
    version=1, width=960, height=540, fps=60, duration=3,
    parameters={
        title={type="text",default="SIGNAL ACQUIRED"},
        accent={type="color",default="#66F4E3"},
        strength={type="number",min=0,max=100,default=94}
    },
    moments={{id="impact",time=.8},{id="readout",time=1}},
    events={{id="ready",at="readout",offset=.5}},
    shapes={
        {id="plate",type="rect",x=112,y=150,width=736,height=240,
            radius=12,fill={linear={"#111B2CF0","#101322F0"}}},
        {id="heading",type="text",x=480,y=243,text={param="title"},
            size=54,tracking=3,bold=true,fill="#FFF4DD"},
        {id="line",type="line",x=176,y=295,x2=784,y2=295,
            stroke={param="accent"},strokeWidth=3,
            glow={color="#66F4E355",blur=5}},
        {id="label",type="text",x=176,y=342,align="left",size=18,
            font="JetBrainsMono-Regular",text="SIGNAL  /  STRENGTH"},
        {id="value",type="text",x=784,y=342,align="right",size=28,
            font="JetBrainsMono-Regular",text="0",fill={param="accent"}}
    },
    tracks={
        {id="rise",target="heading",property="y",unit="glyph",spread=.35,
            from=32,to=0,duration=.25,endAt="impact",ease="outExpo"},
        {id="fade",target="heading",property="opacity",unit="glyph",spread=.35,
            from=0,to=1,duration=.25,endAt="impact"},
        {id="sweep",target="line",property="trimEnd",from=0,to=1,
            endAt="impact",duration=.6,ease="inOutCubic"},
        {id="count",target="value",property="number",from=0,to={param="strength"},
            startAt="readout",duration=.5,ease="outCubic"}
    }
}
local report=m.validate{times={0,.5,.8,1,1.5,3}}
assert(report.valid)
return m.save{path="Content/Motion/Signal.kmotion"}
