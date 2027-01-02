-- One dial controls spark density and the size of the release ring.
local fx = kaiju.vfx
fx.create{source={
  version=1, name="Aurora signal", seed=130,
  parameters={
    {name="charge", type="float", min=0, max=1, default=1},
    {name="tint", type="color", color={1,1,1,1}},
    {name="drift", type="vector", vector={0,1.8,0}}
  },
  layers={{
    name="Fountain", capacity=240, lifetime={2,2}, rate=120,
    radius=0.6, emission={shape="ring"}, spread={0.3,0.3,0.3},
    bindings={{parameter="charge", target="rate"},
              {parameter="tint", target="color"},
              {parameter="drift", target="velocity"}},
    appearance={shape="spark", blend="additive", aspect=3,
                color={"#ffffff","#c6ccff"}, size={0.055,0.035,0},
                emission=2}
  }}
}}
fx.add{name="Release", recipe="builtin/shockwave", emission={bursts={}},
       events={{on="trigger", name="release", count=1}},
       bindings={{parameter="charge", target="size"},
                 {parameter="tint", target="color"}}}
local controls = {charge=0.5, tint={0.15,0.85,1,1}, drift={0.8,2.2,0}}
local report = fx.profile{time=0.5, parameters=controls, trigger="release"}
fx.preview{time=0.5, playing=false, parameters=controls, trigger="release"}
kaiju.render.capture{target="vfx", times={0.2,0.5,0.8,1.1}, columns=2}
return report
