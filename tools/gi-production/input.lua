local map=kaiju.input.current()
assert(#map.actions==0)
local controls={}
for _,binding in ipairs({{"manual","Space"},{"switch","L"},{"vault","V"},
    {"forward","W"},{"back","S"},{"left","A"},{"right","D"}}) do
    table.insert(controls,{name=binding[1],bindings={{key=binding[2]}}})
end
assert(kaiju.input.validate{actions=controls}.valid)
kaiju.input.save{actions=controls,revision=map.revision}
