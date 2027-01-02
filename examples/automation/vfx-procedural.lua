-- Gather Silkwing's loose sparks into a halo around the wings.
-- Run with --attach for the live Vulkan preview, or --project for a CPU sheet.
local fx = kaiju.vfx
fx.create{preset="silkwing"}
local halo = {}
for i = 0, 47 do
  local angle = i * math.pi / 24
  halo[i+1] = {1.84 * math.cos(angle), 1.31 * math.sin(angle), 0}
end
fx.patch{layer="Golden dust", set={
  -- Launch together so the sparks reach the outline at the same time.
  rate=0, offset={0,1.28,0.2}, lifetime={2.55,2.55},
  emission={duration=2.8, loop=true, bursts={{time=0, count=180}}},
  motion={{type="morph", strength=1, points=halo}},
  appearance={
    color={"#ff6622","#ffbb44","#ffe98b"},
    sizeKeys={{time=0, ease="bezier", handles={0.25,0,0.5,1}},
              {time=0.75, ease="smooth"}, {time=1}},
    opacity={0,0.6,1,0},
    opacityKeys={{time=0}, {time=0.4}, {time=0.98}, {time=1}}
  }
}}
local report = fx.profile{time=2.5}
fx.preview{time=2.5, playing=false}
kaiju.render.capture{target="vfx", times={0.35,1,1.7,2.5}, columns=2, width=1440, height=810}
return report
