-- Run against the demo project in docs/engine/automation_mcp.md.
-- The stage needs a registered entity named Player.
local game = kaiju.game
assert(kaiju.supports("game"), "Use test --launch or attach to a running game")

local player = game.find("Player")
local before = game.pause()
local ok, result = pcall(function()
    assert(before.paused, "Expected a paused simulation")
    local tape = game.record(function()
        game.hold("W", 2)
        game.step(3)
    end)
    assert(game.replay(tape) == 2, "Expected two recorded commands")

    -- Two ticks with W held, one release tick and three explicit steps.
    -- Recording executes the sequence once and replay executes it again.
    local after = game.state().simulation
    assert(after.paused, "Stepping should leave gameplay paused")
    assert(after.frame - before.frame == 12, "Unexpected simulation frame count")

    return {
        player = player.id,
        position = game.find(player.id).position,
        steps = after.frame - before.frame,
        tape = tape
    }
end)

game.resume()
if not ok then error(result) end
return result
