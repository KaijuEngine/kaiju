-- Start in a fresh VFX workspace or headless project. Pass --out plume.png.
-- The preview is unsaved. The embedded source stays unchanged.
local fx = kaiju.vfx
local sample
for _, preset in ipairs(fx.library().presets) do
    if preset.id == "magma-vent" then sample = preset end
end
assert(sample, "Magma Vent is missing from the effect library")
fx.create{preset=sample.id, name="Blue caldera"}
fx.patch{layer="Lava jet", set={appearance={
    color={"#e3ffff", "#28c2ff", "#3427ff", "#7004bb"}
}}}
local report = fx.profile{time=sample.previewTime}
assert(report.dropped == 0)
fx.preview{time=sample.previewTime, playing=false}
kaiju.render.capture{target="vfx", times={0.55, 0.95, sample.previewTime, 1.7}, columns=2}
return {preset=sample.id, live=report.live}
