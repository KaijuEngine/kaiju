-- Run with --target viewport --out work.png for a display preview.
assert(kaiju.supports("viewport.display"), "Open a project or attach to the editor")
local viewport = kaiju.viewport
viewport.preset("modeling")
viewport.configure{
    grid={
        visible=true, scale="fixed", spacing=0.5, majorDivisions=4,
        contrast="custom", color={0.65,0.8,1}, opacity=0.55,
        thickness=1.2, axes=true, axisOpacity=0.9
    },
    environment={background="custom", color={0.12,0.16,0.20}},
    markers={enabled=true, size=28, occlusion="ghost", lights=true, cameras=false, effects=true},
    helpers=true
}
local x = viewport.display()
assert(x.effective.grid.spacing == 0.5)
assert(x.effective.markers.size == 28 and not x.effective.markers.cameras)
if x.lighting then
    assert(x.effective.environment.background == "sky")
else
    assert(x.effective.environment.background == "custom")
end
return x
