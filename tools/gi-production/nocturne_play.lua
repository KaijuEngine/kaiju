local g=kaiju.game
g.pause()
local plinth=g.find("03 Plinth").position
local changed=math.abs(plinth[1]+2.25)<.0001
assert(changed or math.abs(plinth[1]+2.5)<.0001)
local function capture(name)
    g.checkpoint{name=name,entities={"03 Plinth","Track lamp","Visitor"},width=1280,height=720}
end
capture("start")
g.step(45)
local lamp=g.find("Track lamp").position
local camera=g.find("Visitor").position
-- Check near the stroke extremum so one startup update is immaterial.
assert(math.abs(lamp[3]-(changed and 1.45 or 2.35))<.02, "wrong lamp stroke in Play")
assert(camera[1]>.45 and camera[1]<.65, "camera did not follow the tour")
capture("moved")
return {changed=changed,lamp=lamp,camera=camera,plinth=plinth}
