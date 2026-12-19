-- Run in a headless or attached editor session. Each side uses the same
-- camera and the same unmodified stage. Replace automatic framing with
-- poses={{camera="Entrance",hold=8},{camera="Overlook",hold=8}} for cuts.
local result = kaiju.render.compare{
    width=960, height=540, frames=16, settle=12,
    before={rayTracing={quality="off"}},
    after={rayTracing={quality="advanced", backend="auto"}},
    budgets={gpuP95MS=16.67, recordMaxMS=6, missedDispatches=0}
}
return {
    passed=result.passed, violations=result.after.violations,
    device=result.after.capabilities, image=result.image,
    beforeGPU=result.before.metrics.gpuP95MS,
    afterGPU=result.after.metrics.gpuP95MS,
    extraGPU=result.delta.gpuP95MS,
    peakRecording=result.after.metrics.recordMaxMS,
    peakAccelerationBytes=result.after.metrics.accelerationBytes
}
