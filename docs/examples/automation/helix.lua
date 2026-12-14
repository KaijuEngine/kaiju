-- Run in a fresh VFX workspace. This previews an unsaved effect.
local fx = kaiju.vfx
local source = {-1.4, 0.65, 0}
local target = {2.8, 0.65, 0}
fx.create{name="Helix study", recipe="builtin/beam", layer="Core"}
fx.patch{layer="Core", set={offset=source, appearance={target=target}}}
fx.add{name="Spiral", recipe="builtin/beam", offset=source,
       appearance={target=target, turns=3, coil=0.25, segments=72,
                   size={0.055}, color={"#ff59c7"}, emission=2}}
fx.add{name="Rise", recipe="builtin/ribbon", offset={-1.4,0,0}, radius=0.28}
fx.add{name="Impact", recipe="builtin/mesh", offset={1.4,1.3,0},
       velocity={0,0.4,0}, emission={delay=0.35}}
fx.add{name="Scorch", recipe="builtin/decal", offset={-1.4,0,0}}
fx.add{name="Heat", recipe="builtin/distortion", offset=source}
fx.add{name="Flash", recipe="builtin/light", offset=source}
local summary = fx.validate()
assert(summary.renderCapacity > summary.capacity)
fx.preview{time=0.8, playing=false}
kaiju.render.capture{target="vfx", times={0.25,0.8,1.35,1.8}, columns=2}
return summary
