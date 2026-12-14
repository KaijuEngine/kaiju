-- Start from the open effect. Keep the derived version private.
local f = kaiju.vfx
local master = f.current()
local mobile = f.bake_platform{platform="mobile", revision=master.revision}
f.variation{name="Mobile"}
kaiju.render.capture{
    target="vfx", times={1.0,1.1,1.2,1.3,1.4,1.5},
    width=1440, height=560, columns=6,
    studio="night", autoFrame=true, solo={}, parameters={}, trigger="",
    temporal={compare="Mobile", loop=false}
}
return {master=master.renderCapacity, mobile=mobile.renderCapacity}
