local sprite=kaiju.sprite
local opts={texture="Content/Lights.png",path="Content/Lights.sprite",
    pixelsPerUnit=10,slice={mode="grid",cell={16,16}},prefix="Lamp",start=1}
local p=sprite.preview{texture=opts.texture,path=opts.path,slice=opts.slice}
assert(#p.preview.regions==2)
sprite.save(opts)
