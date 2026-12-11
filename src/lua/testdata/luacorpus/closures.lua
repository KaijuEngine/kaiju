-- LuaPort Phase 6 corpus: closures.lua
-- Tests closures and upvalues.
local function counter()
  local c = 0
  return function() c = c + 1 return c end
end
local f = counter()
f()
f()
local function outer()
  local x = 10
  return function(y) return x + y end
end
local g = outer()
return g(5)
