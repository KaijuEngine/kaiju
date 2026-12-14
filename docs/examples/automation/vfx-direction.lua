-- Three art directions, one seed and one framing volume.
-- Run in a fresh workspace or a headless session. No disk changes.
local fx = kaiju.vfx
assert(kaiju.supports("vfx.direction"))
fx.create{preset="arcane-charge"}
local bounds = fx.bounds{times={1.4, 2.2}}
assert(bounds.instances > 0)
fx.preview{time=2.2, playing=false}
kaiju.render.capture{
    target="vfx", time=2.2, width=1440, height=900, columns=3,
    studio="night", pitch=-22, yaw=18, autoFrame=true,
    shots={
        {label="Azure", parameters={charge=1}},
        {label="Solar", parameters={charge=1.5, tint={1,0.43,0.09,1}}},
        {label="Orchid", parameters={charge=1.9, tint={0.75,0.18,1,1}}},
        {label="Side", yaw=96, pitch=-6},
        {label="Above", yaw=45, pitch=-65},
        {label="Overdraw", overdraw=true}
    }
}
return bounds
