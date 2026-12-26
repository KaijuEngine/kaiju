-- stage.py supplies rows from the FBX manifest. Use one pivot per source
-- model. Child slots retain a shared origin and individually editable graphs.
local stage=kaiju.stage.current()
local p=kaiju.params()
assert(stage:summary().count==p.prior)
for _,row in ipairs(rows) do
    local group
    if #row[3]>1 then
        group=stage:create("entity",{name=row[1],position=row[2]})
    end
    for _,part in ipairs(row[3]) do
        local options={name=part[1],mesh=part[2],material=part[3]}
        if group then
            options.parent=group.id
        else
            options.position=row[2]
        end
        stage:create("mesh",options)
    end
end
local summary=stage:summary()
assert(summary.count==p.expected)
if p.prior==0 then stage:save(p.title) else stage:save() end
return summary
