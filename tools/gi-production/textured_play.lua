-- AFTERLIGHT_ROUTE=lamp keeps Visitor fixed while the lamp moves through
-- the stroke exposed in Stage. At tick 45 it reaches the positive extreme.
local game = kaiju.game
game.pause()
game.step(45)
local stock = game.find("Stock ceramic").position
local studio = game.find("Studio ceramic").position
local lamp = game.find("Track lamp").position
local changed = studio[1] > 1.3
assert(math.abs(studio[1]-(changed and 1.42 or 1.15))<.001)
assert(math.abs(stock[1]+1.15)<.001)
assert(math.abs(lamp[3]-(changed and 2.45 or 3.35))<.01)
game.checkpoint{name="ceramics",entities={"Stock ceramic","Studio ceramic","Track lamp"},
    width=1280,height=720}
return {changed=changed,stock=stock,studio=studio,lamp=lamp}
