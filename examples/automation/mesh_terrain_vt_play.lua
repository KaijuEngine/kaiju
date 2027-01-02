-- Run with kaiju test --launch after creating the Mossbank example.
local game=kaiju.game
game.pause()
game.resize{width=1280,height=720}
game.step(38)
game.checkpoint{name="Mossbank",width=1280,height=720,
    entities={"Crown","Shoulder","Contact camera"}}
return {crown=game.find("Crown").position,camera=game.find("Contact camera").position}
