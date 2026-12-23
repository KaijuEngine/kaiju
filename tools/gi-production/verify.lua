local game=kaiju.game
game.pause()
local lamp=game.find("Track lamp")
local camera=game.find("Visitor")
game.step(45)
local moved=game.find("Track lamp")
local visitor=game.find("Visitor")
game.checkpoint{name="gallery",entities={"Track lamp","Visitor"},width=1280,height=720}
return {lamp=lamp, camera=camera, moved=moved, visitor=visitor}
