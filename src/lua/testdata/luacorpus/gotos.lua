-- LuaPort Phase 6 corpus: gotos.lua
-- Tests goto/labels and bitwise/global/local scoping.
local i = 0
::top::
i = i + 1
if i < 3 then goto top end
local a = i & 15
local b = i | 15
local c = i ~ 3
local d = i << 2
local e = i >> 1
local f = ~i
return a, b, c, d, e, f
