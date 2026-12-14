-- Run with --out spell.png. In an attached editor this opens an unsaved
-- preview. In headless mode it produces a CPU diagnostic contact sheet.
local fx = kaiju.vfx
fx.create{name="Twin halos", recipe="builtin/spiral", layer="Charge"}
fx.patch{set={markers={release=0.6}}}
fx.add{name="Front", recipe="builtin/shockwave", emission={at="release"}}
fx.add{name="Echo", recipe="builtin/shockwave",
       emission={at="release", delay=0.15},
       appearance={color={"#bcffff","#187dec"}, emission=1.2}}
local summary = fx.validate()
local profile = fx.profile{time=1}
fx.preview{time=0.8, playing=false}
kaiju.render.capture{target="vfx", times={0.2,0.6,0.8,1.1}, columns=2}
return {summary=summary, profile=profile}
