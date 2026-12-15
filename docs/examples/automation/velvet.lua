-- Velvet / The Jade Job. Run in a fresh instrumented game with AI_DRIVER_PAUSED=1.
-- Exercise real keys, including the game's own pause menu and retry controls.
local g = kaiju.game
g.pause()
g.resize{width=1280, height=720}
local function check(name)
    return g.checkpoint{
        name=name, width=1280, height=720,
        entities={"Velvet", "Sentry1", "Sentry2", "Vault", "Exit",
                  "Opal", "Key1", "Key2", "Ruby0", "Ruby1", "Ruby2"}
    }.entities
end

local function frozen(snapshot)
    for _, id in ipairs({"Velvet", "Sentry1"}) do
        local p, q = snapshot[id].position, g.find(id).position
        assert(p[1] == q[1] and p[3] == q[3], id.." moved")
    end
end

g.hold("R", 1)
g.hold("W", 61)
g.hold("P", 1)
local paused = check("paused")
assert(not paused.Ruby0.active)
g.hold("A", 8)
frozen(paused)
g.hold("P", 1)

-- Stand in the west guard's path until caught. Movement should lock.
g.hold("A", 95)
g.step(66)
local caught = check("caught")
assert(caught.Velvet.position[1] < -6)
g.hold("D", 8)
frozen(caught)

g.hold("R", 1)
local retry = check("retry")
assert(retry.Ruby0.active and retry.Velvet.position[3] > 4)
assert(retry.Key1.active and retry.Key2.active and not retry.Exit.active)

-- Vanish past the west patrol, then cross to the east key.
g.hold("A", 104)
g.hold("W", 71)
g.hold("Space", 1)
g.hold("W", 24)
local west = check("west")
assert(not west.Key1.active and west.Key2.active and west.Vault.position[2] == 0)
g.hold("S", 32)
g.hold("D", 209)
g.hold("W", 43)
assert(not g.find("Key2").active)
g.hold("S", 84)
g.hold("W", 43)
local loot = check("loot")
for i=0,2 do assert(not loot["Ruby"..i].active) end
assert(not loot.Exit.active and loot.Vault.position[2] < -3)

g.hold("A", 32)
g.hold("Space", 1)
g.hold("A", 56)
g.hold("W", 63)
local vault = check("vault")
assert(vault.Exit.active and vault.Opal.position[2] > 1)
g.hold("S", 147)
local escaped = check("escaped")
local pos = escaped.Velvet.position
assert(pos[3] > 5.06 and math.abs(pos[1]) < 1.48)
assert(escaped.Opal.position[3] == pos[3])
g.hold("W", 8)
frozen(escaped)
return {escaped=true, rubies=3, keys=2, position=pos}
