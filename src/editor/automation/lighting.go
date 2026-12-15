package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/lighting"
)

type lightDraft struct {
	base, config lighting.Config
	changed      bool
}

func (b *batch) lightingCall(name string, a Args) (any, error) {
	if b.doc.Files == nil {
		return nil, errors.New("lighting requires a project")
	}
	if b.light == nil {
		if b.doc.Lighting.Default.MemoryMiB > 0 {
			b.light = &lightDraft{base: b.doc.SavedLighting, config: b.doc.Lighting}
		} else if b.previewLights != nil {
			b.light = &lightDraft{base: b.previewLights.base, config: b.previewLights.config}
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
	case "render.settings":
		var scope struct{ Platform string }
		scope.Platform = runtime.GOOS
		if err := decodeLighting(a, &scope); err != nil {
			return nil, err
		}
		if !lighting.ValidPlatform(scope.Platform) {
			return nil, errors.New("invalid platform")
		}
		cfg := draft.config
		bake := cfg.BakeFor(b.doc.Stage.Id, scope.Platform)
		cfg.Bakes = nil
		p := cfg.Resolve(b.doc.Stage.Id, scope.Platform)
		info := Args{"available": bake != nil, "matches": bake.Matches(p.Skylight)}
		if bake != nil {
			info["center"] = bake.Center
			info["bytes"] = len(bake.Probes)
		}
		profiles := Args{"default": lightingReport(cfg.Default)}
		if len(cfg.Overrides) > 0 {
			scopes := Args{}
			for id, override := range cfg.Overrides {
				scopes[id] = lightingReport(override)
			}
			profiles["overrides"] = scopes
		}
		return Args{"config": profiles, "bake": info, "slotBytes": p.Skylight.SlotBytes(), "effective": lightingReport(p), "stage": b.doc.Stage.Id, "platform": scope.Platform, "reservedMiB": 32 * draft.config.CapacityFor(scope.Platform)}, nil
	case "render.environment", "render.lut":
		if err := b.independent(); err != nil {
			return nil, err
		}
		var opts struct {
			authoring.LightingAsset
			Stage    bool
			Platform string
		}
		if err := decodeLighting(a, &opts); err != nil {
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
		return lightingReport(p), nil
	case "render.bake":
		if err := b.independent(); err != nil {
			return nil, err
		}
		var opts struct {
			Center   matrix.Vec3
			Platform string
			Remove   bool
		}
		if err := decodeLighting(a, &opts); err != nil {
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
	case "render.profile":
		if b.live {
			if draft.changed {
				return nil, errors.New("commit the lighting preview before profiling the editor")
			}
			return b.a.Invoke(b.ctx, name, a)
		}

		result, err := productionPreview(b.ctx, b.doc, a, draft.config, nil)
		return result.Data, err
	}
	if err := b.independent(); err != nil {
		return nil, err
	}
	var opts struct {
		Stage       bool   `json:"stage"`
		Platform    string `json:"platform"`
		Preset      string `json:"preset"`
		Remove      bool   `json:"remove"`
		Shadows     Args   `json:"shadows"`
		Skylight    Args   `json:"skylight"`
		Atmosphere  Args   `json:"atmosphere"`
		Reflections Args   `json:"reflections"`
		Post        Args   `json:"post"`
		RayTracing  Args   `json:"rayTracing"`
	}
	if err := decodeLighting(a, &opts); err != nil {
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
	if opts.Preset != "" {
		var err error
		p, err = lighting.Preset(opts.Preset)
		if err != nil {
			return nil, err
		}
	}
	if opts.Skylight != nil && p.Skylight.Resolution == 0 {
		p.Skylight = lighting.SkyPreset("balanced")
	}
	if len(opts.RayTracing) > 0 {
		if quality, ok := opts.RayTracing["quality"].(string); ok {
			preset, err := lighting.RayTracingPreset(quality)
			if err != nil {
				return nil, err
			}
			p.RayTracing = preset
		} else if p.RayTracing == (lighting.RayTracing{}) {
			p.RayTracing, _ = lighting.RayTracingPreset("medium")
			p.RayTracing.Enabled = false
		} else if p.RayTracing.Quality == "off" && opts.RayTracing["enabled"] == true {
			p.RayTracing.Quality = "medium"
		}
		p.RayTracing = p.RayTracing.WithIndirectDefaults()
	}
	for _, block := range []struct {
		key   string
		patch Args
		dst   any
	}{
		{"shadows", opts.Shadows, &p}, {"skylight", opts.Skylight, &p.Skylight},
		{"rayTracing", opts.RayTracing, &p.RayTracing},
		{"atmosphere", opts.Atmosphere, &p.Atmosphere}, {"reflections", opts.Reflections, &p.Reflections}, {"post", opts.Post, &p.Post},
	} {
		if err := patchLighting(block.key, block.patch, block.dst); err != nil {
			return nil, err
		}
	}
	if opts.Skylight != nil && p.Skylight.Debug != "off" {
		p.Debug = "off"
	} else if opts.Shadows != nil && p.Debug != "off" && p.Skylight.Active() {
		p.Skylight.Debug = "off"
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	draft.config = draft.config.With(stage, opts.Platform, p, opts.Remove)
	draft.changed = true
	return lightingReport(draft.config.Resolve(stage, opts.Platform)), nil
}
func decodeLighting(a Args, v any) error {
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if err = d.Decode(v); err != nil {
		return fmt.Errorf("lighting: %w", err)
	}
	return nil
}

// Decode each touched slot separately. Decoding a partial list directly into
// a Go array would erase the remaining probes and silently drop extra slots.
func patchLighting(group string, patch Args, dst any) error {
	if len(patch) == 0 {
		return nil
	}
	v := reflect.ValueOf(dst).Elem()
	for key, value := range patch {
		var field reflect.Value
		for i := range v.NumField() {
			name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ",")
			if name == key && name != "" {
				field = v.Field(i)
				break
			}
		}
		if !field.IsValid() || field.Kind() == reflect.Struct || value == nil {
			return fmt.Errorf("invalid %s setting %q", group, key)
		}
		if key == "map" || key == "lut" {
			return errors.New("use render.environment or render.lut to import or clear baked data")
		}
		if field.Kind() != reflect.Array {
			continue
		}
		items, ok := value.([]any)
		if !ok || len(items) > field.Len() || len(items) == 0 {
			return fmt.Errorf("%s.%s expects 1 to %d items", group, key, field.Len())
		}
		if field.Type().Elem().Kind() != reflect.Struct {
			if len(items) != field.Len() {
				return fmt.Errorf("%s.%s expects %d coordinates", group, key, field.Len())
			}
			continue
		}
		for i, item := range items {
			fields, ok := item.(Args)
			if !ok {
				return fmt.Errorf("%s.%s[%d] expects a table", group, key, i+1)
			}
			if err := patchLighting(key, fields, field.Index(i).Addr().Interface()); err != nil {
				return err
			}
		}
		delete(patch, key)
	}
	return decodeLighting(patch, dst)
}

// Override the baked payload fields with presence flags in Lua and MCP.
type probeReport struct {
	lighting.ReflectionProbe
	Map bool `json:"map"`
}
type profileReport struct {
	lighting.Profile
	Reflections struct {
		lighting.Reflections
		Map    bool          `json:"map"`
		Probes []probeReport `json:"probes"`
	} `json:"reflections"`
	Post struct {
		lighting.Post
		LUT bool `json:"lut"`
	} `json:"post"`
}

func lightingReport(p lighting.Profile) profileReport {
	r := profileReport{Profile: p}
	r.Post.Post, r.Post.LUT = p.Post, p.Post.LUT != ""
	r.Reflections.Reflections, r.Reflections.Map = p.Reflections, p.Reflections.Map != ""
	for _, probe := range p.Reflections.Probes {
		r.Reflections.Probes = append(r.Reflections.Probes, probeReport{probe, probe.Map != ""})
	}
	return r
}

const environmentHelp = `New sections accept partial edits. Example:
kaiju.render.configure{
 rayTracing={quality="medium",enabled=true,directionalShadows=true,localShadows=true,contactShadows=true,ambientOcclusion=true,animated=true,foliage=true,denoise=true,samples=2,maxLights=4,maxDistance=24,shadowDistance=10,sunRadius=.008,localRadius=.06,historyWeight=.85,contactDistance=.35,aoRadius=1,aoStrength=.75},
 atmosphere={enabled=true,clock=true,hour=16,daySeconds=0,air=1,haze=1,strength=1,fogDensity=.002,fogHeight=0,fogFalloff=.03,fogStart=5,fogColor={.34,.43,.54},shafts=.5,samples=8,volumes={{center={0,1,0},radius=7,color={.4,.5,.6},density=.02}}},
 reflections={enabled=true,intensity=1,rotation=0,normalFilter=.5,foliage=.45,probes={{center={1,2,3},radius=4,intensity=1,rotation=0}}},
 post={enabled=true,autoExposure=false,toneMap="neutral",exposure=1,bloom=.1,threshold=1,saturation=1,contrast=1,vignette=.15,tint={1,1,1},lutStrength=1,volumes={{center={0,1,0},radius=4,exposure=1.5,saturation=.8,tint={1,.94,.85}}}}}
Ray tracing quality (off, low, medium, high, advanced) resets ray settings before overrides. Omit quality to patch individual fields. Save and relaunch to request hardware support.
For one bounce use kaiju.render.configure{rayTracing={quality="advanced",reflections=true,reflectionDistance=12,reflectionStrength=1,maxRoughness=.65,globalIllumination=true,giDistance=6,giStrength=1,indirectSamples=1}}.
Up to 4 fog volumes, 2 reflection probes and 2 post volumes. Use {} to skip a slot, radius=0 to disable. Use render.environment and render.lut to import maps. Tone maps are aces, neutral and reinhard.`

var lightMethods = []method{
	table("render.environment", session.Draft, "kaiju.render.environment{path='Content/Forest.hdr'} bakes a Radiance lat-long environment. Optional probe=1 or 2 selects a local probe. Use remove=true instead of path to clear. Optional stage=true and platform. Enable reflections with render.configure and persist with render.save.", (*batch).lightingCall),
	table("render.lut", session.Draft, "kaiju.render.lut{path='Content/Warm.cube'} imports a 3D grading LUT. Use remove=true instead of path to clear. Optional stage=true and platform. Enable post and set lutStrength with render.configure. Persist with render.save.", (*batch).lightingCall),
	table("render.settings", session.Read, "kaiju.render.settings{} returns profiles, effective stage lighting, bake metadata and memory. Optional platform override.", (*batch).lightingCall),
	table("render.configure", session.Draft, "kaiju.render.configure{preset='balanced',shadows={near=44,distance=320,memoryMiB=64,enabled=true,cache=true,stable=false,minRadius=18,detail=0.65,blend=0.1,contact=0.2,pages=0,overrideSun=true,azimuth=45,elevation=35,debug='cascades'}}. Also accepts skylight={mode='dynamic',distance=24,resolution=32,interval=1,color={1,1,1},intensity=1,strength=.85,transmission=.72,indoor=.18,outdoor=1,screenRadius=1.2,screenStrength=.9,debug='off'}. Modes off/dynamic/static/baked, debug off/sky_visibility/bent_normals/occlusion. Optional stage=true, platform='windows', remove=true. Presets off/performance/balanced/ultra. Preview until saved. "+environmentHelp, (*batch).lightingCall),
	table("render.bake", session.Draft, "kaiju.render.bake{center={0,0,0}} bakes world visibility into the current stage override and selects baked mode. Optional platform, remove=true. Use render.save to persist.", (*batch).lightingCall),
	table("render.save", session.Save, "kaiju.render.save{} commits lighting to the project. Requires save permission.", (*batch).lightingCall),
	table("render.profile", session.Read, "kaiju.render.profile{frames=16} measures production Vulkan frames. In the editor samples the active viewport after preview commit. rayTracing reports deviceEnabled, dispatched, effects, geometry and memory for the latest primary view.", (*batch).lightingCall),
}
