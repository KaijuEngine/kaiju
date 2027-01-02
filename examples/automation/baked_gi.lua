-- Run on an already saved Stage. This publishes lighting for Android.
-- Set platform to "" for a Stage-wide bake, or change it to a desktop OS.
local render = kaiju.render
local platform = "android"

render.configure{
    stage=true, platform=platform,
    bakedGI={
        enabled=true, backend="cpu", spacing=1, memoryMiB=8,
        samples=64, bounces=2, workers=0, seed=7,
        strength=1, autoPreview=false, debug="off"
    }
}
local info = render.gi_inspect{platform=platform, layout=true, limit=8}
assert(info.layout.probes > 0)
local bake = render.gi_bake{platform=platform}
assert(bake.available and not bake.preview)
assert(render.gi_inspect{platform=platform}.current)
render.save{}
return bake
