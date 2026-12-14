package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"

	"kaijuengine.com/automation/session"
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
		return Args{"config": cfg, "bake": info, "slotBytes": p.Skylight.SlotBytes(), "effective": p, "stage": b.doc.Stage.Id, "platform": scope.Platform, "reservedMiB": 32 * draft.config.CapacityFor(scope.Platform)}, nil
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
		if b.fx.live {
			if draft.changed {
				return nil, errors.New("commit the lighting preview before profiling the editor")
			}
			return b.a.Invoke(b.ctx, name, a)
		}

		result, err := productionPreview(b.ctx, b.doc, a, draft.config)
		return result.Data, err
	}
	if err := b.independent(); err != nil {
		return nil, err
	}
	var opts struct {
		Stage    bool            `json:"stage"`
		Platform string          `json:"platform"`
		Preset   string          `json:"preset"`
		Remove   bool            `json:"remove"`
		Shadows  json.RawMessage `json:"shadows"`
		Skylight json.RawMessage `json:"skylight"`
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
	if opts.Shadows != nil {
		decoder := json.NewDecoder(bytes.NewReader(opts.Shadows))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&p); err != nil {
			return nil, err
		}
	}
	if opts.Skylight != nil {
		if p.Skylight.Resolution == 0 {
			p.Skylight = lighting.SkyPreset("balanced")
		}
		decoder := json.NewDecoder(bytes.NewReader(opts.Skylight))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&p.Skylight); err != nil {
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
	return draft.config.Resolve(stage, opts.Platform), nil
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

var lightMethods = []method{
	table("render.settings", session.Read, "kaiju.render.settings{} returns profiles, effective stage lighting, bake metadata and memory. Optional platform override.", (*batch).lightingCall),
	table("render.configure", session.Draft, "kaiju.render.configure{preset='balanced',shadows={near=44,distance=320,memoryMiB=64,enabled=true,cache=true,stable=false,minRadius=18,detail=0.65,blend=0.1,contact=0.2,pages=0,overrideSun=true,azimuth=45,elevation=35,debug='cascades'}}. Also accepts skylight={mode='dynamic',distance=24,resolution=32,interval=1,color={1,1,1},intensity=1,strength=.85,transmission=.72,indoor=.18,outdoor=1,screenRadius=1.2,screenStrength=.9,debug='off'}. Modes off/dynamic/static/baked, debug off/sky_visibility/bent_normals/occlusion. Optional stage=true, platform='windows', remove=true. Presets off/performance/balanced/ultra. Preview until saved.", (*batch).lightingCall),
	table("render.bake", session.Draft, "kaiju.render.bake{center={0,0,0}} bakes world visibility into the current stage override and selects baked mode. Optional platform, remove=true. Use render.save to persist.", (*batch).lightingCall),
	table("render.save", session.Save, "kaiju.render.save{} commits lighting to the project. Requires save permission.", (*batch).lightingCall),
	table("render.profile", session.Read, "kaiju.render.profile{frames=16} measures production Vulkan frames. In the editor samples the active viewport after preview commit.", (*batch).lightingCall),
}
