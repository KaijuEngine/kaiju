-- One second of additive light in a 4 x 4 atlas, with a quarter second of
-- pre-roll blended into the tail. Sample one cell per frame at 16 fps.
local fx = kaiju.vfx
fx.create{preset="arcane-charge"}
fx.preview{time=2.25, playing=false}
kaiju.render.capture{
    target="vfx", width=1024, height=1024, columns=4,
    studio="black", autoFrame=true, pitch=-24, yaw=12,
    flipbook={start=2, duration=1, frames=16, blend=4},
    temporal={loop=true}
}
