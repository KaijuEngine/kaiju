package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"

	"kaijuengine.com/automation/session"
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
		return Args{"config": draft.config, "effective": draft.config.Resolve(b.doc.Stage.Id, runtime.GOOS), "stage": b.doc.Stage.Id, "platform": runtime.GOOS, "reservedMiB": 32 * draft.config.CapacityFor(runtime.GOOS)}, nil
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
	table("render.settings", session.Read, "kaiju.render.settings{} returns all profiles, effective stage lighting and memory reservation.", (*batch).lightingCall),
	table("render.configure", session.Draft, "kaiju.render.configure{preset='balanced',shadows={near=44,distance=320,memoryMiB=64,enabled=true,cache=true,stable=false,minRadius=18,detail=0.65,blend=0.1,contact=0.2,pages=0,overrideSun=true,azimuth=45,elevation=35,debug='cascades'}}. Optional stage=true, platform='windows', remove=true. Presets off/performance/balanced/ultra. Preview until saved.", (*batch).lightingCall),
	table("render.save", session.Save, "kaiju.render.save{} commits lighting to the project. Requires save permission.", (*batch).lightingCall),
	table("render.profile", session.Read, "kaiju.render.profile{frames=16} measures production Vulkan frames. In the editor samples the active viewport after preview commit.", (*batch).lightingCall),
}
