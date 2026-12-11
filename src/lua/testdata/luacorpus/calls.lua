-- LuaPort Phase 6 corpus: calls.lua
-- Tests expressions, function calls, operators.
local function add(a, b) return a + b end
local function sub(a, b) return a - b end
local x = add(1, 2)
local y = sub(5, 3)
local t = { 1, 2, 3 }
local u = t[1]
local s = "a" .. "b" .. "c"
local n = -x
local m = not false
local z = 1 + 2 * 3 - 4 / 5
return x, y, t, u, s, n, m, z
