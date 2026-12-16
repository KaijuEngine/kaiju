-- Start with a blank stage. Save separately when ready.
local s = kaiju.stage.current()
local player = s:create("cube", {name="Pip"})
s:create("reference", {name="Player link",fields={Role="Player", Target=player.id}})
player.name = "Renamed player"
for i=1,2 do
    local light = s:create("light", {name="Light", position=vec3(i*2,0,0)})
    s:create("reference", {name="Light link "..i,fields={
        Role="Lights", Target=light.id, Many=true
    }})
end
local report = kaiju.stage.references{}
assert(report.valid and report.roles.Player[1] == player.id and #report.roles.Lights == 2)
return report
