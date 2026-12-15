-- Private native preview in either session. Set params.save to write a new asset.
local ui = kaiju.ui
local d = ui.create{path="Content/UI/Status.kui", source=[[
<kui version="1">
  <prop name="dock" type="string" default="Dock 02"/>
  <style>
    body { margin: 0; background-color: #101a2b; color: #ffffff; }
    .status { margin: 32px; width: 360px; padding: 20px; background-color: #1c3048; }
    .title { color: #7dd8e8; font-size: 18px; }
    .value { font-size: 36px; }
  </style>
  <body key="root">
    <div key="status" class="status">
      <div key="title" class="title">LIFT CONTROL</div>
    </div>
  </body>
</kui>
]]}
d = ui.patch{revision=d.revision, edits={
    {op="insert", parent="status", value='<div key="value" class="value">{dock}</div>'}
}}
local report = ui.validate{}
if kaiju.params().save then
    ui.save{revision=d.revision}
else
    kaiju.render.capture{target="ui", width=960, height=540}
    ui.preview{revision=d.revision}
end
return report
