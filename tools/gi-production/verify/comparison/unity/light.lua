-- Only use on a separate copy of the unjoined Gallery.
local p=kaiju.params()
local stage=kaiju.stage.current()
local lamp=stage:get("Track lamp")
local constant,linear,quadratic=0,0,1
if p.original then constant,linear,quadratic=1,.05,.45 end
if p.edit then
    lamp.components={light={Constant=constant,Linear=linear,Quadratic=quadratic}}
    stage:save()
elseif p.lighting then
    if p.original then
        kaiju.render.configure{stage=true,remove=true}
    else
        kaiju.render.configure{stage=true,
            atmosphere={enabled=true,air=0,haze=0,strength=0,fogDensity=0,shafts=0},
            reflections={enabled=false},skylight={mode="off",screenStrength=0},
            shadows={contact=0},post={enabled=true,autoExposure=false,exposure=1,toneMap="aces"}}
    end
    kaiju.render.save{}
    return true
end
local desc=lamp:describe()
local l=desc.components.light
assert(math.abs(l.Constant-constant)<1e-6 and math.abs(l.Linear-linear)<1e-6)
assert(math.abs(l.Quadratic-quadratic)<1e-6 and l.Intensity==12)
assert(desc.components["gallery-lamp"].stroke==1.25)
assert(kaiju.project.validate().valid)
return {light=l,lighting=kaiju.render.settings()}
