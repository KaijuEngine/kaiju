-- Start with AFTERLIGHT_ROUTE=door. Sample well inside each hold to
-- accommodate a startup tick before the game driver pauses the simulation.
local game=kaiju.game
game.pause()
local samples={}
local previous=0
for _,tick in ipairs({10,30,50,90,130}) do
    game.step(tick-previous)
    previous=tick
    local wall=game.find("Partition").position
    local lamp=game.find("Track lamp").position
    local camera=game.find("Visitor").position
    assert(math.abs(camera[1]-5.7)<.001 and math.abs(camera[3]-2.6)<.001)
    assert(math.abs(lamp[3]-2.1)<.001)
    samples[#samples+1]=wall[2]
    if tick==50 or tick==90 then
        game.checkpoint{name="door"..tick,entities={"Partition","Track lamp","Visitor"},width=1280,height=720}
    end
end
local changed=samples[2]==4.5
assert(samples[1]==2 and samples[2]==(changed and 4.5 or 2))
assert(samples[3]==(changed and 2 or 12) and samples[4]==2 and samples[5]==samples[3])
return {changed=changed,heights=samples}
