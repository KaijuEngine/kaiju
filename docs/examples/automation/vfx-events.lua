-- Call rain once at tick zero. Each drop leaves its own ring and spray.
local fx = kaiju.vfx
fx.create{source={version=1, name="Starlight shower", seed=204,
  layers={{
    name="Drops", capacity=6, lifetime={1,1}, offset={0,2,0},
    radius=1.4, velocity={0,-4.1,0}, emission={shape="ring"},
    events={{on="trigger", name="rain", count=6}},
    collision={shape="plane", response="kill"},
    appearance={shape="spark", blend="additive", color={"#80cdff"},
                size={0.085}, aspect=6, emission=3}
  }}
}}
fx.add{name="Rings", recipe="builtin/shockwave", capacity=6,
       emission={bursts={}},
       events={{on="collision", source="Drops", count=1}},
       appearance={size={0.08,0.75,1.5}, color={"#d2faff","#349eff"}}}
fx.add{name="Spray", capacity=48, eventBudget=48, lifetime={0.25,0.5},
       events={{on="collision", source="Drops", count=8}},
       velocity={0,2,0}, spread={1.3,0.8,1.3}, acceleration={0,-9,0},
       appearance={shape="glow", blend="additive", size={0.12,0.04,0},
                   color={"#ffffff","#7c8dff"}, emission=2}}
local report = fx.profile{trigger="rain", time=0.6}
fx.preview{trigger="rain", time=0.6, playing=false}
kaiju.render.capture{target="vfx", times={0.2,0.45,0.6,0.8}, columns=2}
return report
