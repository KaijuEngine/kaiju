package automation

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/vfx"
)

var vfxMethods = []method{
	table("vfx.compose", session.Draft, "kaiju.vfx.compose{preset='campfire',group='Torches/East'} imports an editable folder of layers. Choose one preset, path or source. Optional layer copies only that layer and its dependencies. Markers, layer references and parameters are namespaced. Use vfx.patch to set group or locked on a layer. Unlock in a separate edit.", effectCall),
	table("vfx.recipe", session.Draft, "kaiju.vfx.recipe{layer='Smoke',action='create',name='plume'} creates a local recipe linked to this layer. Use action='update' to publish its values to sibling instances or 'detach' to make it independent.", effectCall),
	table("vfx.bounds", session.Read, "kaiju.vfx.bounds{times={0.4,1,2}} samples visible geometry on CPU. Returns min, max, lookAt and span for shared framing. Accepts profile options.", effectCall),
	table("vfx.optimize", session.Draft, "kaiju.vfx.optimize{layer='Smoke',times={1,2},maxError=0.15,maxMotionError=0.03,maxInstances=150} searches emission rates against CPU diagnostic images and optional signed frame deltas. Only updates the local draft on success. Inspect trials and verify in Vulkan before publishing.", effectCall),
	table("vfx.bake_platform", session.Draft, "kaiju.vfx.bake_platform{platform='mobile'} derives a validated quality variant in the script-local draft. Choose desktop, handheld or mobile. Optional revision. Start each bake from the original and use vfx.variation to compare before saving.", effectCall),
	table("vfx.schema", session.Read, "kaiju.vfx.schema() returns the .vfx JSON Schema as text.", effectCall),
	table("vfx.library", session.Read, "kaiju.vfx.library() lists presets with id, name, category, description and previewTime in seconds, layer recipes and built-in textures.", effectCall),
	table("vfx.create", session.Draft, "kaiju.vfx.create{preset='campfire',name='Bonfire'} copies a complete effect into a script-local draft. See vfx.library. Or use recipe='builtin/sparks' for a single layer or source=JSON text or table. Optional path under Content/.", effectCall),
	table("vfx.open", session.Draft, "kaiju.vfx.open{path='Content/Fire.vfx'} loads a saved effect. Or pass id or variation instead.", effectCall),
	table("vfx.current", session.Read, "kaiju.vfx.current() reads the unsaved editor effect or headless preview into this script, including parameter definitions in parameters and preview values in overrides. In the live editor, execution maps layer names to cpu, analytical or compute. gpuScheduledLayers lists device-scheduled event layers. Check qualityPercent for the preview, layerQualityPercent and layerLightingPercent by layer name.", effectCall),
	table("vfx.inspect", session.Read, "kaiju.vfx.inspect{layer='Smoke'} returns budgets, parameters, markers, revision and optionally an expanded layer including bindings. Omit layer for a summary. Optional path, id or variation.", effectCall),
	table("vfx.source", session.Read, "kaiju.vfx.source{} returns the original JSON including recipes. Optional path, id or variation.", effectCall),
	table("vfx.validate", session.Read, "kaiju.vfx.validate{} compiles the draft, saved path, variation or supplied source. Check particle and render capacities, texture and mesh references.", effectCall),
	table("vfx.patch", session.Draft, "kaiju.vfx.patch{layer='Sparks',set={rate=50,capacity=136}} merges fields, replacing arrays. Omit layer to edit parameters or markers. Bind an existing parameter with set={bindings={{parameter='charge',target='size'}}} on a layer. Set qualityPriority to background, normal, high or critical to control GPU density under load. Optional revision.", effectCall),
	table("vfx.bake_surface", session.Draft, "kaiju.vfx.bake_surface{layer='Sparks',mesh='cube'} snapshots a primitive or project mesh ID, path or #mesh= part into a draft layer. Returns triangleCount and draft summary. Re-bake to refresh. Optional revision. Use vfx.patch to set emission.normalSpeed.", effectCall),
	table("vfx.replace", session.Draft, "kaiju.vfx.replace{source=json} replaces the entire draft with valid JSON text or a table.", effectCall),
	table("vfx.add", session.Draft, "kaiju.vfx.add{name='Pulse',recipe='builtin/shockwave'} appends a layer. Other builtin/ recipes include spiral, smoke, sparks, beam, ribbon, mesh, decal, distortion and light.", effectCall),
	table("vfx.remove", session.Draft, "kaiju.vfx.remove{layer='Pulse'} removes a named layer.", effectCall),
	table("vfx.profile", session.Read, "kaiju.vfx.profile{time=2} replays the seeded CPU simulation and reports timings and per-layer live, peak and dropped counts. Optional path, id, variation, layer, parameters={charge=0.5}, moving=true for circular motion or trigger='release' at tick zero. Omitted parameters use authored defaults.", effectCall),
	table("vfx.preview", session.Command, "kaiju.vfx.preview{time=1.2,playing=false} publishes this draft after success. Optional solo layer, variation, moving=true for circular motion or trigger='release' at tick zero (empty string clears). Pass parameters={charge=0.5,tint={1,0,0,1}} to replace preview overrides, {} to clear. The live editor accepts resolution='full'|'half'|'quarter'|'adaptive', qualityPercent=25|50|75|100 and overdraw=true|false. Use kaiju.render.capture{target='vfx',times={0.5,1,2},columns=3} for a PNG contact sheet.", effectCall),
	table("vfx.variation", session.Command, "kaiju.vfx.variation{name='Windy'} keeps this draft private in the session. Use vfx.open{variation='Windy'} to edit it or vfx.preview{variation='Windy'} to apply.", effectCall),
	table("vfx.variations", session.Read, "kaiju.vfx.variations() lists private VFX drafts, paths and revisions.", effectCall),
	table("vfx.discard", session.Command, "kaiju.vfx.discard{name='Windy'} drops one private draft. Optional revision.", effectCall),
	table("vfx.save", session.Save, "kaiju.vfx.save{path='Content/Fire.vfx'} queues one new asset. Omit path to update an opened draft. Requires save permission. Read action.id after commit.", effectCall),
}

// A snapshot borrows immutable source bytes, never a workspace model or GPU
// resource. Keep the editor's concurrency token separate from the source hash.
type effectSnapshot struct {
	authoring.VFXDraft
	editorRevision string
}

type effectSession struct {
	live     bool
	preview  effectSnapshot
	options  Args
	variants map[string]effectSnapshot
}

type effectBatch struct {
	effectSnapshot
	project     *Document
	fromPreview bool
	commit      func() (any, error)
}

func (b *batch) currentEffect() (Args, error) {
	if !b.fx.live {
		if b.fx.preview.Data == nil {
			return nil, errors.New("no VFX preview, use vfx.create or vfx.open and vfx.preview first")
		}
		b.effect.effectSnapshot = b.fx.preview
		b.effect.fromPreview = true
		meta := maps.Clone(b.fx.options)
		if values, ok := meta["overrides"].(vfx.ParameterValues); ok {
			meta["overrides"] = values.Clone()
		}
		return meta, nil
	}
	raw, err := b.a.Invoke(b.ctx, "vfx.current", nil)
	if err != nil {
		return nil, err
	}
	info, ok := raw.(Args)
	if !ok {
		return nil, errors.New("invalid VFX workspace response")
	}
	var snap effectSnapshot
	snap.Data, _ = info["data"].([]byte)
	snap.Baseline, _ = info["baseline"].([]byte)
	snap.ID, _ = info["id"].(string)
	snap.Path, _ = info["path"].(string)
	snap.editorRevision, _ = info["revision"].(string)
	if len(snap.Data) == 0 || snap.editorRevision == "" {
		return nil, errors.New("missing VFX source or revision")
	}
	b.effect.effectSnapshot = snap
	meta := maps.Clone(info)
	delete(meta, "data")
	delete(meta, "baseline")
	delete(meta, "revision")
	return meta, nil
}

func (fx *effectSession) variant(a Args) (effectSnapshot, error) {
	name, _ := a["variation"].(string)
	snap, ok := fx.variants[name]
	if !ok {
		return snap, fmt.Errorf("unknown VFX variation %q", name)
	}
	if a["path"] != nil || a["id"] != nil || a["source"] != nil {
		return snap, errors.New("choose a VFX variation or a source, not both")
	}
	return snap, nil
}

func (b *batch) effectRead(name string, a Args) (any, error) {
	v := b.effect.VFXDraft
	if a["variation"] != nil {
		snap, err := b.fx.variant(a)
		if err != nil {
			return nil, err
		}
		v = snap.VFXDraft
		a = maps.Clone(a)
		delete(a, "variation")
	} else if v.Data == nil && a["path"] == nil && a["id"] == nil && a["source"] == nil {
		if _, err := b.currentEffect(); err != nil {
			return nil, err
		}
		v = b.effect.VFXDraft
	}
	if name == "vfx.profile" || name == "vfx.bounds" {
		for key := range a {
			if key == "times" && name == "vfx.bounds" {
				continue
			}
			switch key {
			case "time", "solo", "layer", "path", "id", "moving", "trigger", "parameters":
			default:
				return nil, fmt.Errorf("unexpected VFX profiling option %q", key)
			}
		}
		if a["path"] != nil || a["id"] != nil {
			if _, err := v.Call(b.ctx, b.effect.project, "vfx.open", effectLocation(a)); err != nil {
				return nil, err
			}
		}
		if name == "vfx.bounds" {
			bounds, err := sampleBounds(b.ctx, v.Data, a, nil)
			if err != nil {
				return nil, err
			}
			return bounds.report(), nil
		}
		return profileVFX(b.ctx, v.Data, a)
	}
	return v.Call(b.ctx, b.effect.project, name, a)
}

func effectLocation(a Args) Args {
	out := Args{}
	for _, key := range []string{"path", "id"} {
		if v, ok := a[key]; ok {
			out[key] = v
		}
	}
	return out
}

func effectCall(b *batch, name string, a Args) (any, error) {
	if b.preview != "" {
		return nil, errors.New("use vfx.variation outside stage previews")
	}
	e := &b.effect
	switch name {
	case "vfx.schema":
		return string(vfx.Schema()), nil
	case "vfx.library":
		return Args{"presets": vfx.Library(), "recipes": vfx.Recipes(), "textures": vfx.BuiltinTextures()}, nil
	case "vfx.variations":
		list := []Args{}
		for _, k := range slices.Sorted(maps.Keys(b.fx.variants)) {
			v := b.fx.variants[k]
			list = append(list, Args{"name": k, "path": v.Path, "id": v.ID, "revision": v.Revision()})
		}
		return list, nil
	case "vfx.current":
		meta, err := b.currentEffect()
		if err != nil {
			return nil, err
		}
		info, err := e.Call(b.ctx, e.project, "vfx.inspect", nil)
		if err != nil {
			return nil, err
		}
		maps.Copy(info.(Args), meta)
		return info, nil
	case "vfx.open", "vfx.create":
		if name == "vfx.open" && a["variation"] != nil {
			snap, err := b.fx.variant(a)
			if err != nil {
				return nil, err
			}
			e.effectSnapshot = snap
			e.fromPreview = false
			return e.Call(b.ctx, e.project, "vfx.inspect", nil)
		}
		info, err := e.Call(b.ctx, e.project, name, a)
		if err == nil {
			e.editorRevision = ""
			e.fromPreview = false
		}
		return info, err
	case "vfx.optimize":
		return optimizeVFX(b.ctx, &e.VFXDraft, a)
	case "vfx.inspect", "vfx.source", "vfx.validate", "vfx.profile", "vfx.bounds":
		return b.effectRead(name, a)
	case "vfx.gpu_profile":
		if err := b.independent(); err != nil {
			return nil, err
		}
		if e.Data != nil {
			return nil, errors.New("profile the visible VFX preview in a separate script")
		}
		b.action, b.params = name, a
		return true, nil
	case "vfx.context":
		if err := b.independent(); err != nil {
			return nil, err
		}
		for key, value := range a {
			_, text := value.(string)
			_, flag := value.(bool)
			if !(key == "volume" && flag || (key == "entity" || key == "joint") && text) {
				return nil, fmt.Errorf("invalid VFX context option %q", key)
			}
		}
		b.action, b.params = name, a
		return true, nil
	case "vfx.save", "vfx.preview", "vfx.seek", "vfx.variation", "vfx.discard", "vfx.share":
		if err := b.independent(); err != nil {
			return nil, err
		}
	default:
		return e.Call(b.ctx, e.project, name, a)
	}
	switch name {
	case "vfx.save":
		info, err := e.Call(b.ctx, e.project, name, a)
		if err != nil {
			return nil, err
		}
		e.commit = func() (any, error) {
			if !b.p.Save {
				return nil, errors.New("save permission required")
			}
			if live, ok := b.a.(interface {
				SaveVFX(context.Context, *Document, *authoring.VFXDraft, string) (Args, error)
			}); ok {
				return live.SaveVFX(b.ctx, e.project, &e.VFXDraft, e.editorRevision)
			}
			saved, err := b.a.WriteContent(b.ctx, e.project, e.Save)
			if err == nil && e.fromPreview {
				b.fx.preview = e.effectSnapshot
				delete(b.fx.options, "solo")
				if plan, err := vfx.Parse(e.Data); err == nil {
					if trigger, _ := b.fx.options["trigger"].(string); !plan.HasTrigger(trigger) {
						b.fx.options["trigger"] = ""
					}
					values, _ := b.fx.options["overrides"].(vfx.ParameterValues)
					b.fx.options["overrides"] = values.Compatible(plan)
				}
			}
			return saved, err
		}
		return info, nil
	case "vfx.preview", "vfx.seek":
		return b.previewEffect(name, a)
	}
	k, _ := a["name"].(string)
	if strings.TrimSpace(k) == "" || len(k) > 128 {
		return nil, errors.New("choose a VFX variation name of 1..128 bytes")
	}
	snap, found := b.fx.variants[k]
	if name == "vfx.share" {
		for key := range a {
			if key != "name" && key != "revision" {
				return nil, fmt.Errorf("unexpected VFX gallery option %q", key)
			}
		}
		if !found || a["revision"] != nil && a["revision"] != snap.Revision() {
			return nil, errors.New("unknown or changed VFX variation")
		}
		b.action, b.params = name, Args{"name": k, "data": snap.Data}
		return true, nil
	}
	if name == "vfx.discard" {
		if !found || a["revision"] != nil && a["revision"] != snap.Revision() {
			return nil, errors.New("unknown or changed VFX variation")
		}
		e.commit = func() (any, error) { delete(b.fx.variants, k); return Args{"discarded": k}, nil }
	} else {
		if found || len(b.fx.variants) >= 8 {
			return nil, errors.New("discard an existing VFX variation first (8 unique names maximum)")
		}
		if e.Data == nil {
			return nil, errors.New("load a VFX draft before storing a variation")
		}
		e.commit = func() (any, error) {
			if b.fx.variants == nil {
				b.fx.variants = map[string]effectSnapshot{}
			}
			b.fx.variants[k] = e.effectSnapshot
			return Args{"variation": k, "revision": e.Revision()}, nil
		}
	}
	return true, nil
}

func (b *batch) previewEffect(name string, a Args) (any, error) {
	e := &b.effect
	opts := Args{}
	for key, value := range a {
		switch key {
		case "time", "playing", "solo", "moving", "trigger", "parameters":
			opts[key] = value
		case "resolution", "overdraw", "qualityPercent":
			if !b.fx.live {
				return nil, fmt.Errorf("VFX %s requires a live editor preview", key)
			}
			opts[key] = value
		case "variation":
			if name == "vfx.seek" {
				return nil, errors.New("use vfx.preview to apply a variation")
			}
		default:
			return nil, fmt.Errorf("unknown %s option %q", name, key)
		}
	}
	if name == "vfx.seek" {
		if a["time"] == nil || e.Data != nil {
			return nil, errors.New("seek the current effect with vfx.seek{time=seconds} in its own script or use vfx.preview")
		}
		b.action, b.params = "vfx.preview", opts
		return true, nil
	}
	if a["variation"] != nil {
		snap, err := b.fx.variant(a)
		if err != nil {
			return nil, err
		}
		e.effectSnapshot = snap
		e.fromPreview = false
	}
	if e.Data == nil {
		return nil, errors.New("use vfx.create, vfx.open or vfx.current before previewing")
	}
	if b.fx.live {
		opts["data"], opts["baseline"], opts["revision"] = e.Data, e.Baseline, e.editorRevision
		opts["path"], opts["id"] = e.Path, e.ID
		b.action, b.params = name, opts
	} else {
		if playing, ok := opts["playing"]; ok && playing != false {
			return nil, errors.New("headless VFX previews are paused")
		}
		o, err := VFXSamples(opts, false)
		if err != nil {
			return nil, err
		}
		var trigger string
		if o.Trigger != nil {
			trigger = *o.Trigger
		} else if e.fromPreview {
			trigger, _ = b.fx.options["trigger"].(string)
		}
		// The headless snapshot keeps declarations in parameters and the
		// transient playback values in overrides, just like the live editor.
		delete(opts, "parameters")
		values := o.Parameters
		if len(o.Solo) > 0 || trigger != "" || values != nil || e.fromPreview {
			plan, err := vfx.Parse(e.Data)
			if err != nil {
				return nil, err
			}
			if _, err := o.visibleLayers(plan); err != nil {
				return nil, err
			}
			if trigger != "" && !plan.HasTrigger(trigger) {
				if o.Trigger != nil {
					return nil, fmt.Errorf("vfx: unknown trigger %q", trigger)
				}
				trigger = "" // The edit removed the previously previewed trigger.
			}
			if values == nil && e.fromPreview {
				previous, _ := b.fx.options["overrides"].(vfx.ParameterValues)
				values = previous.Compatible(plan)
			} else if err := values.Validate(plan); err != nil {
				return nil, err
			}
		}
		opts["overrides"] = values.Clone()
		opts["time"], opts["playing"] = o.Times[0], false
		moving := o.Moving != nil && *o.Moving
		if o.Moving == nil && e.fromPreview {
			moving, _ = b.fx.options["moving"].(bool)
		}
		opts["moving"], opts["trigger"] = moving, trigger
		e.commit = func() (any, error) {
			b.fx.preview, b.fx.options = e.effectSnapshot, opts
			return Args{"target": "vfx", "time": opts["time"], "moving": moving, "trigger": trigger, "overrides": values.Clone(), "revision": e.Revision()}, nil
		}
	}
	return true, nil
}

func (w *workspace) captureEffect(ctx context.Context, a Args) (mcp.Result, error) {
	a = maps.Clone(a)
	data, err := w.effectSource(ctx, a)
	if err != nil {
		return mcp.Result{}, err
	}
	return captureVFX(ctx, data, a)
}

// Match headless capture and live auto-framing, including explicit clears.
func inheritVFXPlayback(opts, state Args) {
	for _, key := range []string{"moving", "trigger"} {
		if _, set := opts[key]; !set && state[key] != nil {
			opts[key] = state[key]
		}
	}
}

func (w *workspace) effectSource(ctx context.Context, a Args) ([]byte, error) {
	snap := w.fx.preview
	if a["path"] == nil && a["id"] == nil {
		inheritVFXPlayback(a, w.fx.options)
	}
	switch {
	case a["variation"] != nil:
		var err error
		snap, err = w.fx.variant(a)
		if err != nil {
			return nil, err
		}
	case a["path"] != nil || a["id"] != nil:
		d, err := w.a.Snapshot(ctx)
		if err != nil {
			return nil, err
		}
		if _, err = snap.Call(ctx, d, "vfx.open", effectLocation(a)); err != nil {
			return nil, err
		}
	default:
		if snap.Data == nil {
			return nil, errors.New("preview a VFX draft or specify a path, id or variation")
		}
		if a["time"] == nil && a["times"] == nil {
			a["time"] = w.fx.options["time"]
		}
		if _, set := a["parameters"]; !set && w.fx.options["overrides"] != nil {
			a["parameters"] = w.fx.options["overrides"]
		}
		if a["solo"] == nil && a["layer"] == nil && w.fx.options["solo"] != nil {
			a["solo"] = w.fx.options["solo"]
		}
	}
	return snap.Data, nil
}
