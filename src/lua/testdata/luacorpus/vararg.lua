-- LuaPort Phase 6 corpus: vararg.lua
-- Tests vararg functions.
local function f(...)
  return ...
end
local a, b, c = f(1, 2, 3)
local function g(...)
  return select("#", ...)
end
local n = g(10, 20, 30)
return a, b, c, n
