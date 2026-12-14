-- Run attached to a fresh VFX workspace. Leave the editable draft paused.
local fx = kaiju.vfx
fx.create{preset="ashen-dawn", name="Amber inversion"}
fx.patch{layer="Valley fog", set={appearance={
    color={"#66deff", "#2373bc", "#463f98"},
    cinematic={volume=true, lighting="lit", density=3.1,
               scattering=0.18, shadow=0.6, flow={-1.6,0.15}}
}}}
fx.patch{layer="Sunbeams", set={appearance={
    cinematic={pattern="rays", frequency=17}
}}}
local options = {time=2.35, playing=false}
if kaiju.supports("vfx.live") then
    options.resolution = "half"
    options.overdraw = false
end
fx.preview(options)
kaiju.render.capture{target="vfx", time=2.35, width=1280, height=720}
