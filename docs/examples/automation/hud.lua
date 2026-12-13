-- Preview in the editor or create Content/UI/Status.html offline.
local ui = kaiju.ui
ui.create{path="Content/UI/Status.html", html=[[
<html>
<head><style>
body { background-color: #101a2b; color: #ffffff; }
#status { margin: 32px; width: 360px; height: 156px; background-color: #1c3048; padding: 20px; }
#title { width: 310px; height: 36px; color: #7dd8e8; font-size: 18px; }
#value { width: 310px; height: 56px; color: #ffffff; font-size: 36px; }
</style></head>
<body><div id="status"><div id="title">LIFT CONTROL</div></div></body>
</html>
]]}
ui.append{parent="status",tag="div",id="value",text="Ready"}
ui.set{id="value",text="Dock 02"}
local report = ui.validate{}
if kaiju.supports("ui.preview") then
    ui.preview{}
    kaiju.render.capture{target="ui",settle=5}
elseif kaiju.supports("save") then
    ui.save{}
end
return report
