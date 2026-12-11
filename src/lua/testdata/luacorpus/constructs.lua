-- LuaPort Phase 6 corpus: constructs.lua
-- Tests control flow constructs.
if 1 then print("one") else print("other") end
while false do print("never") end
repeat until true
for i = 1, 10 do print(i) end
for i = 10, 1, -1 do print(i) end
for k, v in pairs({}) do print(k, v) end
do local x = 1 end
