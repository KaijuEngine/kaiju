-- Preview two passes on the project default. Use a project without a matching
-- stage/platform override, or edit the matching scope in Lighting > Camera.
local render = kaiju.render
local catalog = render.camera_passes{}
local post = render.settings().config.default.post
local passes = post.passes or {}
local function ensure(id, effect, params)
    for _, pass in ipairs(passes) do
        if pass.id == id then
            assert(pass.effect == effect, "Camera pass ID already in use")
            return
        end
    end
    assert(#passes < catalog.limit, "No free camera passes")
    passes[#passes+1] = {id=id, effect=effect, params=params}
end
ensure("preview-lens", "lensDistortion", {amount=-0.12, zoom=1})
ensure("preview-grain", "filmGrain", {amount=0.15, size=1, rate=0, seed=17})
local result = render.configure{post={enabled=true, bypassPasses=false, passes=passes}}
return result.post.passes
