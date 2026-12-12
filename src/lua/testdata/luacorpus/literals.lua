-- LuaPort Phase 6 corpus: literals.lua
-- Tests the lexer/parser/codegen for literals, numbers, strings.
local a = 10
local b = 3.14
local c = 0x10
local d = 1e10
local e = "hello"
local f = 'world'
local g = [[long string]]
local h = true
local i = false
local j = nil
return a, b, c, d, e, f, g, h, i, j
