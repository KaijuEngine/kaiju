-- A reusable screen. The sequence owns the reveal and opacity curves.
local ui=kaiju.ui
local op=kaiju.params().op
local path="Content/Line.kui"
local d
if op=="create" then
    d=ui.create{path=path,source=[[
<kui version="1">
  <prop name="line" type="string" default="We made it before the last light."/>
  <style>
    body { margin:0; color:#ffffff; font-size:18px; }
    .dialogue {
        position:absolute; left:5%; top:75%; width:90%; height:20%;
        background-color:#132945; border:2px solid #78ebca;
        box-sizing:border-box; border-radius:8px; padding:10px 16px;
    }
    .speaker { color:#78ebca; font-size:14px; font-weight:bold; }
    @media (max-width:480px) {
        .dialogue { top:66%; height:30%; font-size:15px; padding:6px; }
    }
  </style>
  <body key="root">
    <div key="dialogue" id="dialogue" class="dialogue">
      <div key="speaker" class="speaker">Traveler</div>
      <div key="line" id="line">{line}</div>
    </div>
  </body>
</kui>]]}
else
    d=ui.open{path=path}
    local src=ui.source{}
    assert(string.find(src,op=="restore" and "Guide" or "Traveler",1,true))
    if op=="check" then return end
    d=ui.patch{revision=d.revision,edits={{op="text",key="speaker",value=op=="restore" and "Traveler" or "Guide"}}}
end
ui.validate{}
ui.save{revision=d.revision}
