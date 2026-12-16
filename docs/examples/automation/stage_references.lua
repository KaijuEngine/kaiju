-- Start with a blank stage. Save separately when ready.
local s = kaiju.stage.current()
local player = s:create("cube", {name="Pip"})
s:create("reference", {name="Player link",fields={Role="Player", Target=player.id}})
player.name = "Renamed player"
for i=1,2 do
    local guard = s:create("patrol", {name="Guard", position=vec3(i*2,0,0)})
    s:create("reference", {name="Guard link "..i,fields={
        Role="Guards", Target=guard.id, Many=true, Component="patrol"
    }})
end
local report = kaiju.stage.references{}
assert(report.valid and report.roles.Player[1] == player.id and #report.roles.Guards == 2)
return report
