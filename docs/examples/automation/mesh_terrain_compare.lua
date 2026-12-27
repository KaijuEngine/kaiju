-- For the saved stages made by mesh_terrain_islands.lua and mesh_terrain_valley.lua.
-- run ... --params '{"scene":"islands","tier":"High"}' --target production --camera Ground --out Ground.png
-- run ... --params '{"scene":"islands","tier":"Mid","shot":"move"}'
-- Omit --allow-save. Each capture previews its lighting only in this process.
local p,render=kaiju.params(),kaiju.render
local scene=p.scene or "islands"
local tier=p.tier or "High"
assert(scene=="islands" or scene=="valley","Expected islands or valley")
local overlook=scene=="islands" and "Pass overlook" or "Main Camera"
local stage=kaiju.stage.current()
assert(stage:get(overlook) and stage:get("Ground"),"Run the example placement step first")

-- Keep authored exposure, color, sun, fog and geometry. Scale sampling,
-- shadow reach and screen effects using Kaiju's raster presets as a guide.
local function profile(level)
    local spec=assert(({
        High={sky=48,ao=.9,samples=16,contact=.35,bloom=.12,near=64,reach=320,memory=96,detail=1},
        Mid={sky=32,ao=.9,samples=8,contact=.18,bloom=.06,near=44,reach=220,memory=96,detail=.65},
        Low={sky=16,ao=0,samples=4,contact=0,bloom=0,near=32,reach=128,memory=64,detail=.5}
    })[level],"Expected High, Mid or Low")
    local low=level=="Low"
    local patch={
        shadows={near=spec.near,distance=spec.reach,memoryMiB=spec.memory,
            detail=spec.detail,contact=spec.contact},
        skylight={resolution=spec.sky,screenStrength=spec.ao,interval=low and 4 or 1},
        atmosphere={samples=spec.samples}
    }
    if scene=="islands" then
        -- Painted colors benefit from gentle diffusion of the lit rock.
        patch.post={enabled=true,autoExposure=false,bloom=spec.bloom,threshold=.52}
    end
    return patch
end

if not p.shot then
    local patch=profile(tier)
    patch.stage=true
    render.configure(patch)
    local r=render.settings().effective
    return {scene=scene,tier=tier,samples=r.atmosphere.samples,sky=r.skylight.resolution,
        bloom=r.post.bloom,contact=r.contact,screenAO=r.skylight.screenStrength}
end

local opts={width=p.width or 1280,height=p.height or 720,frames=24,settle=16,
    before=profile("High"),after=profile(tier)}
if p.shot=="move" then
    opts.poses={}
    local eye=stage:get("Ground").position
    for i=0,23 do
        local t=i/23
        local pose
        if scene=="islands" then
            pose={eye={eye[1]+1.5*t,eye[2]+.3*t,eye[3]-4*t},lookAt={-.5+t,.2,-5}}
        else
            pose={eye={eye[1]-3*t,eye[2]+1.2*t,eye[3]-4*t},lookAt={6,12,-14}}
        end
        pose.hold=1
        opts.poses[i+1]=pose
    end
elseif p.shot=="ground" or p.shot=="overlook" then
    opts.camera=p.shot=="ground" and "Ground" or overlook
else
    error("Expected ground, overlook or move")
end
local result=render.compare(opts)
local function summary(side)
    return {gpuMeanMS=side.metrics.gpuMeanMS,gpuP95MS=side.metrics.gpuP95MS,
        samples=#side.samples,droppedPasses=side.droppedPasses,backend=side.capabilities.activeBackend}
end
return {scene=scene,shot=p.shot,tier=tier,width=opts.width,height=opts.height,
    device=result.after.capabilities.deviceName,baseline=summary(result.before),
    candidate=summary(result.after),lastFrame=result.image}
