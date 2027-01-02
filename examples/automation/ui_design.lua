-- Exercise a native draft at both sides of a breakpoint. This creates
-- a private preview and leaves the files in the project untouched.
local ui = kaiju.ui
local d = ui.create{path="Content/UI/Arrival.kui", source=[[
<kui version="1">
  <prop name="station" type="string" default="North station"/>
  <action name="viewRoute"/>
  <style>
    :root { --accent: #79e0cf }
    body { margin: 0; background-color: #101823; color: #e8f1fa }
    .card { margin: 24px; padding: 20px; background-color: #203c51; border-radius: 16px }
    .heading { font-size: 24px; margin-bottom: 20px }
    .route { background-color: var(--accent); border-radius: 8px; border: 0; padding: 0; color: #11202d; height: 48px }
  </style>
  <body key="root">
    <div key="card" class="card">
      <div key="name" class="heading">{station}</div>
      <button key="route" class="route" onclick="viewRoute">View route</button>
    </div>
  </body>
</kui>]]}
local next = ui.patch{revision=d.revision, edits={
    {op="rule", key="route", name="width", value="240px"},
    {op="rule", key="route", maxWidth=480, name="width", value="160px"},
    {op="rule", key="route", state="focus", name="background-color", value="#c1f7eb"}
}}
local revision = next.revision
local target = "root/card/route"
ui.validate{revision=revision, data={station="Haven Square"}}
for _, width in ipairs({480, 481}) do
    local p = ui.play{revision=revision, width=width, height=256,
        steps={{op="Tab"}, {op="Enter"}}, measure={target}}
    assert(p.simulated and p.focus == target)
    assert(#p.actions == 1 and p.actions[1]:find("viewRoute"))
    local actual = p.metrics[target].rect.width
    assert(actual == (width <= 480 and 160 or 240), "viewport " .. width .. " measured " .. actual)
    assert(ui.inspect().revision == revision)
end
ui.preview{revision=revision}
