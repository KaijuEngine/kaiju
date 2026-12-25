-- Deliberately alters a disposable copy of Velvet. Use --allow-save.
-- Pass mode=check in a second session to verify the saved stage.
local s, p = kaiju.stage.current(), kaiju.params()
local function close(x, y) return math.abs(x-y)<.001 end
if p.mode ~= "check" then
    assert(s:summary().count == 73, "Start with a fresh copy")
    s:get("SouthCase1").position = vec3(0,0,2.62)
    s:get("Stop1_1").position = vec3(-1,0,1.6)
    s:get("MainCamera").position = vec3(1,21,21)
    local copy = s:get("Ruby0"):duplicate()
    copy:set{name="RubyExtra", position=vec3(0,0,4.4)}
    local score = s:get("Score")
    score.fields = {Volume=.4, MusicId=p.music or score.components.music.MusicId}
    s:save()
    return s:summary()
end
assert(close(s:get("SouthCase1").position[1],0))
assert(close(s:get("Stop1_1").position[3],1.6))
assert(close(s:get("MainCamera").position[1],1))
assert(s:get("RubyExtra").components["velvet.Pickup"].Kind=="ruby")
local score = s:get("Score").components.music
assert(close(score.Volume,.4) and (not p.music or score.MusicId==p.music))
return s:summary()
