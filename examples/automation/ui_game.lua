-- Run against a development game with the route fixture loaded.
local g, p = kaiju.game, kaiju.params()
assert(kaiju.supports("game.ui"), "requires an ai_driver build")
local target = {asset=p.asset or "integration_testing/html/route.kui",
                path=p.path or "root/route", instance=p.instance}
local before = g.ui(target)
assert(#before.controls == 1, "expected one matching control")
local button = before.controls[1]
assert(button.active and not button.disabled, "control unavailable")
g.input{coordinate_space=before.coordinate_space, settle_frames=3, actions={
    {type="mouse_move", x=button.x, y=button.y},
    {type="mouse_click", button="left", x=button.x, y=button.y}
}}
target.after, target.instance = before.cursor, button.instance
local result = g.ui(target)
assert(not result.historyLost, "action history expired")
assert(#result.actions == 1 and result.actions[1].name == (p.action or "viewRoute"),
       "expected the Go handler to finish once")
return result.actions[1]
