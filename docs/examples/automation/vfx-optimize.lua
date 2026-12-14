-- Run after vfx-direction.lua in the same session with Arcane Charge open.
-- Keep the candidate private. Preview it after reviewing the sheet.
local fx = kaiju.vfx
local current = fx.current()
local result = fx.optimize{
    -- A rate change shifts the positions of individual pinpoints. Allow a
    -- broad CPU search and use the tighter displayed-image limit below.
    layer="Fireflies", times={1.4, 1.8, 2.2}, maxError=0.5,
    parameters=current.overrides, moving=current.moving
}
if result.changed then
    fx.variation{name="Fewer fireflies"}
    local options = {
        target="vfx", time=2.2, autoFrame=true, columns=2,
        width=1024, height=512, parameters=current.overrides,
        studio="night", pitch=-22, yaw=18, solo={},
        shots={{label="Original"}, {variation="Fewer fireflies"}}
    }
    if kaiju.supports("vfx.live") then
        options.profileFrames=16
        options.gpuBudgetMs=2
        options.maxError=0.025
    end
    kaiju.render.capture(options)
end
return result
