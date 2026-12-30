package automation

import (
	"context"
	"errors"
	"runtime"

	"kaijuengine.com/automation/renderdiag"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/virtual_texture_stats"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

type lightDraft struct {
	previewGI    *lighting.GIBake
	giPlatform   string
	giStage      string
	base, config lighting.Config
	changed      bool
}

func (b *batch) lightingCall(name string, a Args) (any, error) {
	if name == "render.camera_passes" {
		if err := renderdiag.Decode(a, &struct{}{}); err != nil {
			return nil, err
		}
		return Args{"effects": lighting.CameraEffects(), "limit": lighting.MaxCameraPasses, "input": "display RGB after grading", "output": "before overlays and UI"}, nil
	}
	if name == "render.regression" {
		return renderdiag.Regression(a, b.lightingCall)
	}
	if b.doc.Files == nil {
		return nil, errors.New("lighting requires a project")
	}
	if b.light == nil {
		if b.doc.Lighting.Default.MemoryMiB > 0 {
			b.light = &lightDraft{base: b.doc.SavedLighting, config: b.doc.Lighting, previewGI: b.doc.GIPreview, giPlatform: b.doc.GIPlatform, giStage: b.doc.Stage.Id}
		} else if b.previewLights != nil {
			draft := *b.previewLights
			draft.changed = false
			b.light = &draft
		} else {
			cfg, err := lighting.ReadProject(b.doc.Files)
			if err != nil {
				return nil, err
			}
			b.light = &lightDraft{base: cfg, config: cfg}
		}
	}
	draft := b.light
	switch name {
	case "render.gi_bake", "render.gi_status", "render.gi_cancel", "render.gi_apply", "render.gi_inspect":
		return b.giCall(name, a)
	case "render.settings":
		var scope struct{ Platform string }
		scope.Platform = runtime.GOOS
		if err := renderdiag.Decode(a, &scope); err != nil {
			return nil, err
		}
		if !lighting.ValidPlatform(scope.Platform) {
			return nil, errors.New("invalid platform")
		}
		cfg := draft.forPreview(b.doc.Stage.Id)
		bake := cfg.BakeFor(b.doc.Stage.Id, scope.Platform)
		cfg.Bakes = nil
		p := cfg.Resolve(b.doc.Stage.Id, scope.Platform)
		info := Args{"available": bake != nil, "matches": bake.Matches(p.Skylight)}
		if bake != nil {
			info["center"] = bake.Center
			info["bytes"] = len(bake.Probes)
		}
		profiles := Args{"default": renderdiag.Settings(cfg.Default)}
		if len(cfg.Overrides) > 0 {
			scopes := Args{}
			for id, override := range cfg.Overrides {
				scopes[id] = renderdiag.Settings(override)
			}
			profiles["overrides"] = scopes
		}
		var vt any = virtual_texture_stats.Read(nil)
		if b.live {
			var err error
			vt, err = b.a.Invoke(b.ctx, "render.virtualTextures", nil)
			if err != nil {
				return nil, err
			}
		}
		return Args{"config": profiles, "bake": info, "bakedGI": giReport(cfg, b.doc.Stage.Id, scope.Platform), "slotBytes": p.Skylight.SlotBytes(), "effective": renderdiag.Settings(p), "stage": b.doc.Stage.Id, "platform": scope.Platform, "reservedMiB": 32 * draft.config.CapacityFor(scope.Platform), "virtualTextures": vt}, nil
	case "render.environment", "render.lut":
		if err := b.independent(); err != nil {
			return nil, err
		}
		var opts struct {
			authoring.LightingAsset
			Stage    bool
			Platform string
		}
		if err := renderdiag.Decode(a, &opts); err != nil {
			return nil, err
		}
		stage := ""
		if opts.Stage {
			stage = b.doc.Stage.Id
		}
		if opts.Stage && stage == "" || !lighting.ValidPlatform(opts.Platform) {
			return nil, errors.New("invalid lighting scope")
		}
		p, err := b.doc.ImportLighting(draft.config.Resolve(stage, opts.Platform), opts.LightingAsset, name == "render.lut")
		if err != nil {
			return nil, err
		}
		draft.config = draft.config.With(stage, opts.Platform, p, false)
		draft.changed = true
		return renderdiag.Settings(p), nil
	case "render.bake":
		if err := b.independent(); err != nil {
			return nil, err
		}
		var opts struct {
			Center   matrix.Vec3
			Platform string
			Remove   bool
		}
		if err := renderdiag.Decode(a, &opts); err != nil {
			return nil, err
		}
		cfg, err := b.doc.BakeSkylight(b.ctx, draft.config, opts.Platform, opts.Center, opts.Remove)
		if err != nil {
			return nil, err
		}
		draft.changed = true
		draft.config = cfg
		return Args{"stage": b.doc.Stage.Id, "baked": !opts.Remove}, nil
	case "render.save":
		if draft.previewGI != nil {
			return nil, errors.New("a GI preview cannot be saved, run render.gi_bake without preview first")
		}
		if err := b.independent(); err != nil {
			return nil, err
		}
		b.savingLighting = true
		b.write = func(ctx context.Context, d *Document) (Args, error) {
			if err := d.SaveLighting(draft.base, draft.config); err != nil {
				return nil, err
			}
			b.previewLights = nil
			return Args{"lighting": draft.config}, nil
		}
		return true, nil
	case "render.profile", "render.traverse", "render.compare", "render.capabilities":
		if b.live && (name == "render.profile" || name == "render.capabilities") {
			if draft.changed {
				return nil, errors.New("commit the lighting preview before profiling the editor")
			}
			return b.a.Invoke(b.ctx, name, a)
		}

		return b.renderDiagnostics(name, a, draft.forPreview(b.doc.Stage.Id))
	}
	if err := b.independent(); err != nil {
		return nil, err
	}
	var opts struct {
		renderdiag.Options
		Stage    bool
		Platform string
		Remove   bool
	}
	if err := renderdiag.Decode(a, &opts); err != nil {
		return nil, err
	}
	stage := ""
	if opts.Stage {
		stage = b.doc.Stage.Id
		if stage == "" {
			return nil, errors.New("stage override requires a stage ID")
		}
	}
	if !lighting.ValidPlatform(opts.Platform) {
		return nil, errors.New("invalid platform")
	}
	p := draft.config.Resolve(stage, opts.Platform)
	if opts.Remove && stage == "" && opts.Platform == "" {
		return nil, errors.New("cannot remove project default")
	}
	p, err := opts.Apply(p)
	if err != nil {
		return nil, err
	}
	if _, edited := opts.Post["passes"]; edited && !opts.Remove {
		for _, pass := range p.Post.Passes {
			if pass.Effect != lighting.CameraGraph {
				continue
			}
			raw, _, _, err := b.doc.StudioSource(pass.Asset)
			if err != nil {
				return nil, err
			}
			if _, err := rendering.ReadCameraProgram(raw); err != nil {
				return nil, err
			}
		}
	}
	draft.config = draft.config.With(stage, opts.Platform, p, opts.Remove)
	// Viewing the same temporary field at a different sampling rate, debug
	// mode or intensity does not change the traced result.
	for key := range opts.BakedGI {
		if key != "sampling" && key != "debug" && key != "strength" {
			draft.previewGI = nil
			break
		}
	}
	if opts.Remove || opts.Preset != "" {
		draft.previewGI = nil
	}
	draft.changed = true
	return renderdiag.Settings(draft.config.Resolve(stage, opts.Platform)), nil
}

const cameraPassHelp = `Full-screen camera passes run after grading and before overlays and UI. Inspect kaiju.render.camera_passes{} for effects, defaults and ranges. For custom passes create material preset camera-effect or camera-echo, save the graph, then include {id="echo",effect="cameraEffect",asset=savedID,params={mix=1}}. Read render.settings().effective.post.passes first. Replace the ordered list with kaiju.render.configure{post={enabled=true,passes={{id="lens",effect="lensDistortion",params={amount=-.12}},{id="grain",effect="filmGrain",params={amount=.15,rate=0}}}}}. Use post.bypassPasses=true to compare without changing grading, disabled=true on a pass to bypass it, passes={} to clear all. Omit passes to keep the stack. Capture production headlessly or viewport in Lighting. Persist with render.save.`

const environmentHelp = cameraPassHelp + "\n" + `Local lighting is automatic. For point and spot lights set Range and ShadowPriority on the light component. Zero selects Automatic for each. A positive Range is a distance in world units. Higher ShadowPriority favors shadow updates when lights compete.
New sections accept partial edits. Example:
kaiju.render.configure{
 rayTracing={quality="medium",enabled=true,directionalShadows=true,localShadows=true,contactShadows=true,ambientOcclusion=true,animated=true,foliage=true,denoise=true,samples=2,maxLights=4,maxDistance=24,shadowDistance=10,sunRadius=.008,localRadius=.06,historyWeight=.85,contactDistance=.35,aoRadius=1,aoStrength=.75},
 atmosphere={enabled=true,stageSun=false,worldSky=false,fogSquared=false,clock=true,hour=16,daySeconds=0,air=1,haze=1,strength=1,fogDensity=.002,fogHeight=0,fogFalloff=.03,fogStart=5,fogColor={.34,.43,.54},shafts=.5,samples=8,volumes={{center={0,1,0},radius=7,color={.4,.5,.6},density=.02}}},
 reflections={enabled=true,intensity=1,rotation=0,normalFilter=.5,foliage=.45,probes={{center={1,2,3},radius=4,intensity=1,rotation=0}}},
 post={enabled=true,autoExposure=false,toneMap="neutral",exposure=1,bloom=.1,threshold=1,saturation=1,contrast=1,vignette=.15,tint={1,1,1},lutStrength=1,volumes={{center={0,1,0},radius=4,exposure=1.5,saturation=.8,tint={1,.94,.85}}}}}
Ray tracing quality (off, low, medium, high, advanced) sets the base preset before overrides. Omit quality to patch individual fields. Set rayTracing.backend to auto, query or pipeline. Save and relaunch to request new hardware support.
To enable only global illumination use kaiju.render.configure{rayTracing={quality="medium",enabled=true,backend="auto",foliage=false,directionalShadows=false,localShadows=false,contactShadows=false,ambientOcclusion=false,reflections=false,globalIllumination=true,giQuality="medium",giDistance=6,giStrength=1}}.
` + renderdiag.GIHelp + `
Up to 4 fog volumes, 8 reflection probes (2 active per view) and 2 post volumes. Use {} to skip a slot, radius=0 to disable. Use render.environment and render.lut to import maps. Tone maps are aces, neutral, reinhard and none. With post enabled, none skips only the tone curve.`

var lightMethods = []method{
	table("render.gi_bake", session.Draft, "kaiju.render.gi_bake{platform='android'} computes production GI for the current Stage. Optional platform (default all, 'js' for WebGPU), preview=true for temporary low quality, async=true for a session job, remove=true to clear this scope. Use render.gi_status and render.gi_apply for async jobs. Use render.save to publish production results. Configure with render.configure{stage=true,bakedGI={enabled=true,backend='auto',samples=64,bounces=2,spacing=1,memoryMiB=32,strength=1,workers=0,seed=0,autoPreview=false,debug='off'}}. Use bakedGI.quality (draft, medium, high, production) to set samples and bounces. Backend auto/cpu/compute/hardware and debug off/gi/coverage.", (*batch).lightingCall),
	table("render.gi_inspect", session.Read, "kaiju.render.gi_inspect{platform='android',layout=true,offset=0,limit=50} checks baked GI freshness and reports quality, qualities and resolved settings. Set platform='js' to inspect WebGPU. Optional layout includes grids with spacing and position offsets, paged positions and issues, warnings and memory. Pass layout.issues[i].id to viewport.gi_probes as focus in a separate attached call. Set entity to a static mesh ID for resolved instance material inputs at the first triangle center. Limit 1..200.", (*batch).lightingCall),
	table("render.gi_status", session.Read, "kaiju.render.gi_status{} reports the latest GI job and progress. Optional jobId checks the exact job.", (*batch).lightingCall),
	table("render.gi_cancel", session.Draft, "kaiju.render.gi_cancel{jobId=id} cancels a GI job. The last saved bake remains unchanged.", (*batch).lightingCall),
	table("render.gi_apply", session.Draft, "kaiju.render.gi_apply{jobId=id} checks a completed GI job against the current Stage and installs its draft. Call render.save separately for production.", (*batch).lightingCall),
	table("render.camera_passes", session.Read, cameraPassHelp, (*batch).lightingCall),
	table("render.regression", session.Read, renderdiag.RegressionHelp, (*batch).lightingCall),
	table("render.capabilities", session.Read, "kaiju.render.capabilities{} reports Vulkan or DXR ray capabilities, negotiated features, backend, limits and fallback reason. Headless checks the current profile without rendering. Use probe=true headlessly to try Advanced without changing the draft. Use render.profile to check actual dispatch.", (*batch).lightingCall),
	table("render.traverse", session.Read, "kaiju.render.traverse{poses={{eye={2,1,3},lookAt={0,0,0},hold=8},{camera='Overview'}},budgets={recordMaxMS=6,gpuP95MS=16.67}} measures up to 240 frames in one private production scene. Warmup applies once. Each pose holds for hold or frames (default 1). Returns samples, metrics, budgetPassed and violations.", (*batch).lightingCall),
	table("render.compare", session.Read, "kaiju.render.compare{before={rayTracing={quality='off'}},after={rayTracing={quality='advanced'}},frames=12,maxRMSE=10} compares private production renders without editing the project. Same options as traverse or profile. before defaults to current lighting. Returns timing deltas, final image errors and candidate budget result.", (*batch).lightingCall),
	table("render.environment", session.Draft, "kaiju.render.environment{path='Content/Forest.hdr'} bakes a Radiance lat-long environment. Optional probe=1..8 selects a local probe. Use remove=true instead of path to clear. Optional stage=true and platform. Enable reflections with render.configure and persist with render.save.", (*batch).lightingCall),
	table("render.lut", session.Draft, "kaiju.render.lut{path='Content/Warm.cube'} imports a 3D grading LUT. Use remove=true instead of path to clear. Optional stage=true and platform. Enable post and set lutStrength with render.configure. Persist with render.save.", (*batch).lightingCall),
	table("render.settings", session.Read, "kaiju.render.settings{} returns profiles, effective stage lighting, bake metadata and memory. Optional platform override. virtualTextures reports live device feedback support, sampled bytes, streaming[textureId] and runtime[assetOrVolume] page statistics in the attached editor. Inspect directResident for GPU-only slots, directPages and directBytes for the last update and gpuLoaded for cumulative page submissions. Headless returns virtualTextures.available=false.", (*batch).lightingCall),
	table("render.configure", session.Draft, "kaiju.render.configure{preset='balanced',shadows={near=44,distance=320,memoryMiB=96,enabled=true,cache=true,stable=false,minRadius=18,detail=0.65,blend=0.1,contact=0.2,pages=0,overrideSun=true,azimuth=45,elevation=35,debug='cascades'}}. Also accepts skylight={mode='dynamic',distance=24,resolution=32,interval=1,color={1,1,1},intensity=1,strength=.85,transmission=.72,indoor=.18,outdoor=1,screenRadius=1.2,screenStrength=.9,debug='off'}. Modes off/dynamic/static/baked, debug off/sky_visibility/bent_normals/occlusion. Optional stage=true, platform='windows', remove=true. Presets off/performance/balanced/ultra/2d replace the selected profile. Use 2d for neutral unlit sprites. Preview until saved. "+environmentHelp, (*batch).lightingCall),
	table("render.bake", session.Draft, "kaiju.render.bake{center={0,0,0}} bakes world visibility into the current stage override and selects baked mode. Optional platform, remove=true. Use render.save to persist.", (*batch).lightingCall),
	table("render.save", session.Save, "kaiju.render.save{} commits lighting to the project. Requires save permission.", (*batch).lightingCall),
	table("render.profile", session.Read, "kaiju.render.profile{frames=16,settle=12,budgets={gpuP95MS=16.67,recordMaxMS=6}} measures Vulkan or D3D12 frames. Returns samples with paired RT counters, metrics, budgetPassed and violations. Other budgets include cameraPassesP95MS, wallP99MS, accelerationBytes, builds and missedDispatches. Headless supports width, height, time, camera or eye and lookAt. In the editor samples the active viewport after preview commit. rayTracing reports deviceEnabled, dispatched, effects, geometry and memory for the latest primary view. Inspect localShadows for the default view's raster lights, faces, draws, cached, deferred, evictions, maxWaitFrames, tileSize, atlasBytes and budget per frame. Inspect each sample's rayIndirectMS and rayTracing fields activeBackend, giQuality, surfaceWidth, surfaceHeight, traceWidth and traceHeight.", (*batch).lightingCall),
}
