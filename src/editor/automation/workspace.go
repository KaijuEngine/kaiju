// Package automation shares scripting and history between the live editor
// and offline project sessions. All authoring in a script uses a private copy.
package automation

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"

	"kaijuengine.com/automation/components"
	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/editor/authoring/sdkdoc"
	"kaijuengine.com/editor/automation/navlab"
	"kaijuengine.com/editor/navpreview"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/navdebug"
	"kaijuengine.com/rendering"
)

type Args = session.Args
type Document = authoring.Document

type Adapter interface {
	Snapshot(context.Context) (*Document, error)
	CheckProjectWrite(context.Context, *Document) error
	WriteContent(context.Context, *Document, ContentWrite) (Args, error)
	Apply(ctx context.Context, before, after *Document, save, frame bool) error
	Invoke(context.Context, string, Args) (any, error)
}

type Permissions struct{ Save, Build, Launch, PluginRebuild bool }

var editorOperations = []session.Operation{
	{Name: "editor.state", Effect: session.Read, Bind: true, Usage: "kaiju.editor.state() reports active editor renderer, rendererPreference for restart, workspace, Stage, pending changes, preview status and capture readiness without switching workspaces."},
	{Name: "actions.list", Effect: session.Read, Usage: "actions.list(query) searches the editor action registry."},
	{Name: "actions.definitions", Effect: session.Read, Usage: "actions.definitions() returns registered editor actions. Search help for an action ID, label or tag to see automation topics with parameters, required workspace and permissions. Check actions.can_run before dispatch."},
	{Name: "actions.can_run", Effect: session.Read, Usage: "actions.can_run(id,params) checks current permissions and availability."},
	{Name: "actions.run", Effect: session.Command, Usage: "actions.run(id,params) queues one editor action. Game builds save pending stage changes first. editor.rebuildPlugins blocks on unsaved changes, recompiles enabled Go plugins and restarts the editor. Check actions.can_run(id,params).data.willSave before dispatch. Use actions.run('editor.build',{mode='release'}), actions.run('editor.buildAndRun',{mode='debug',aiDriver=true}), actions.run('editor.runCurrentStage',{aiDriver=true,startPaused=true}) or actions.run('editor.runPlaytest',{profile='default'}) for Playtest/default.lua. On macOS, set platform='ios' or 'ios-simulator' on editor.build, editor.buildAndOpen or editor.buildAndRun. Poll action.data.jobId with actions.status."},
	{Name: "actions.status", Effect: session.Read, Usage: "actions.status(jobId) or inspect actions.status with params.id returns the build state (saving, building, restarting, recovering, launching, testing, succeeded or failed), revision, paths, playtest report and error. For an interactive instrumented launch use --attach --job ID --port PORT with the editor's KAIJU_MCP_TOKEN."},
	{Name: "playtest.results", Effect: session.Read, Bind: true, Requires: []string{"actions", "save", "build", "launch"}, Usage: "kaiju.playtest.results{jobId=id} returns the completed editor.runPlaytest report and ready capture options in captures.final, captures.frames[name] and captures.sheet when available. Pass captures.sheet to kaiju.render.capture for labeled checkpoints. Set against to a baseline jobId for state, RMS and pixel differences."},
	{Name: "selection", Effect: session.Read, Usage: "kaiju.viewport.selection() returns selected IDs."},
	{Name: "viewport.pick", Effect: session.Read, Usage: "kaiju.viewport.pick(x,y) resolves a pick ID at a viewport pixel."},
	{Name: "viewport.pick_all", Effect: session.Read, Usage: "kaiju.viewport.pick_all(x,y) lists entities nearest first at a bottom-left viewport pixel without changing selection."},
	{Name: "viewport.camera", Effect: session.Command, Usage: "kaiju.viewport.camera{width=1280,height=720} pins Stage preview at 64..4096 px per axis. Use {preset='Phone'} for a named project preset. Follows the main camera, or the engine default if none. Pass {} to restore selection preview. Capture camera_preview for the world image, editor to include the inset."},
	{Name: "viewport.camera_status", Effect: session.Read, Bind: true, Usage: "kaiju.viewport.camera_status() returns pinned, source (default, main, selection or none), width, height, mainCount and optional entity and name. Stage only. Game code may override the runtime camera."},
	{Name: "viewport.mode", Effect: session.Command, Usage: "kaiju.viewport.mode('wireframe') in its own script. Also normal, unlit or profile."},
	{Name: "viewport.gi_probes", Effect: session.Command, Bind: true, Usage: "kaiju.viewport.gi_probes{enabled=true,platform='android'} toggles the live editor probe overlay in Stage or Lighting. Use focus=issue.id from render.gi_inspect{layout=true} to frame an affected area. Optional section='main', 'quality' or 'review' opens the matching Lighting Bake controls. Run separately. Capture viewport or editor and inspect viewport.gi_status."},
	{Name: "viewport.gi_status", Effect: session.Read, Bind: true, Usage: "kaiju.viewport.gi_status() reports the live probe overlay, platform, focused issue, shown and total probes, and current Bake section."},
	{Name: "viewport.frame_all", Effect: session.Command, Usage: "kaiju.viewport.frame_all() fits the stage. Capture target viewport or editor."},
}

var workspaceOperations = []session.Operation{
	{Name: "viewport.display", Effect: session.Read, Bind: true, Usage: "kaiju.viewport.display() returns configured and effective display settings. Lighting suspends Stage environment overrides."},
	{Name: "viewport.configure", Effect: session.Draft, Bind: true, Usage: "kaiju.viewport.configure{viewDistance=10000,grid={visible=true,contrast='auto',color={1,1,1},opacity=.65,scale='adaptive',spacing=1,majorDivisions=10,thickness=1,axes=true,axisOpacity=.9},markers={enabled=true,size=24,occlusion='ghost',lights=true,cameras=true,effects=true,audio=true},environment={background='sky',color={.1,.1,.1},brightness=1,fog=true,shafts=true,cameraEffects=true,cameraPasses=false,fullQuality=false},helpers=true} patches session display only. View distance 1–10000 world units for editor cameras only. Contrast auto/light/dark/custom, scale adaptive/fixed/snap, marker size 12–96 logical px, occlusion ghost/visible/occluded, background sky/neutral/custom/hidden. Helpers must be on to see markers. Enable fullQuality for full resolution and authored software GI in Stage. Capture target viewport to see changes."},
	{Name: "viewport.preset", Effect: session.Draft, Usage: "kaiju.viewport.preset('modeling') selects editing, modeling or production for this session. Editing keeps grading but skips camera passes. Modeling removes fog, shafts and camera effects. Production restores authored passes and hides helpers and grid."},
	{Name: "viewport.reset", Effect: session.Draft, Bind: true, Usage: "kaiju.viewport.reset() restores saved artist display preferences or headless editing defaults."},
	{Name: "session", Usage: "kaiju.session() reports versions, project, stage and grants. Inspect session directly for the absolute project root. Use kaiju.capture.targets() for capture options."},
	{Name: "stage.save", Effect: session.Save, Usage: "s:save('Main') requests persistence on success, requires save permission"},
	{Name: "history", Usage: "kaiju.history.transaction('label',function() ... end). Stage edits commit once per script. Use undo() or redo() separately."},
	{Name: "history.list", Effect: session.Read, Usage: "kaiju.history.preview('A') before edits stores a private variation. list(), accept('A', optionalIDs) or discard('A') in a separate script."},
}

var handleOperations = []session.Operation{
	{Name: "stage.components", Effect: session.Read, Usage: "kaiju.stage.components{query='sound',limit=1} searches built-in aliases, component IDs and type names. Omit options for all. Each row has fields (defaults), schema and name (built-in alias or project ID). Use e.components={light={Intensity=2},['my-script-id']={speed=30}} or false to detach a component. For a nested edit, get e:describe().components, update the desired record or one-based list, then reassign the complete top-level field."},
	{Name: "stage.summary", Effect: session.Read, Usage: "local s=kaiju.stage.current(); return s:summary() -- For scenery generated in Go, export named mesh assets and create editable entities with assets.place_model."},
	{Name: "stage.list", Effect: session.Read, Usage: "s:find('Tree_*'), s:find_in_radius(vec3(0,0,0),20), s:query{kind='cube',limit=100}"},
	{Name: "stage.get", Effect: session.Read, Usage: "s:get(id_or_name) returns an entity handle. e:describe() refreshes values and lists editable shaderProperties. New primitives use pbr_opaque.material. Stock PBR exposes VertColors and MeRoEmAo. Use stage.bounds to measure the object."},
	{Name: "stage.create", Effect: session.Edit, Usage: "local s=kaiju.stage.current() local e=s:create('cube',{name='Box',position=vec3(0,1,0)}). Pass mesh or template for asset instances. Search help for a kind (e.g. stage.create.sound) for its schema and example. Supported kinds include " + strings.Join(authoring.StageKinds(), ", ")},
	{Name: "stage.set", Effect: session.Edit, Usage: "e.position=vec3(1,2,3); e.parent=another; e:set{rotation=vec3(0,45,0),scale=vec3(2,2,2)}. Also worldPosition/worldRotation/worldScale, locked, material, fields. Use e:set{shader={loc12={1,0,0,1},loc13=0.5}} with IDs from e:describe().shaderProperties."},
	{Name: "stage.delete", Effect: session.Edit, Usage: "e:delete() deletes a subtree"},
	{Name: "stage.duplicate", Effect: session.Edit, Usage: "local copy=e:duplicate()"},
	{Name: "assets.list", Effect: session.Read, Usage: "kaiju.assets.list('Stone*') or kaiju.assets.list{kind='Terrain',query='Ridge',limit=20} filters Content by type, name or path."},
	{Name: "assets.get", Effect: session.Read, Usage: "kaiju.assets.get(id_or_name)"},
}

func Session(mode string, a Adapter, p Permissions) session.Session {
	caps := []string{"lighting", "viewport.display", "stage", "assets", "history", "animation", "ui", "ui.studio", "ui.preview", "ui.scenarios", "ui.variations", "vfx", "material", "input.actions", components.Capability}
	if p.Save {
		caps = append(caps, "save")
	}
	if p.Build {
		caps = append(caps, "build")
	}
	if p.Launch {
		caps = append(caps, "launch")
	}
	if mode == "editor" && p.PluginRebuild {
		caps = append(caps, "pluginRebuild")
	}
	ops := slices.Clone(workspaceOperations)
	caps = append(caps, "navigation", "navigation.stage", "navigation.overlay")
	ops = append(ops, navlab.Operations()...)
	methods := make(map[string]method)
	register := func(m method) {
		methods[m.Name] = m
		ops = append(ops, m.Operation)
	}
	for _, op := range handleOperations {
		register(method{Operation: op})
	}
	for _, m := range lightMethods {
		register(m)
	}
	caps = append(caps, "render.regression", "render.bakedGI", "sdk", "motion", "motion.animation", "motion.production", "motion.review", "motion.jobs", "motion.content")
	for _, m := range slices.Concat(motionMethods, motionReviewMethods, motionJobMethods) {
		register(m)
	}
	caps = append(caps, "texture.compression")
	for _, m := range documentMethods {
		register(m)
	}
	caps = append(caps, "animation.workspace", "animation.direction", "terrain")
	for _, m := range terrainMethods {
		register(m)
	}
	for _, methods := range [][]method{animationMethods, uiStudioMethods, uiScenarioMethods, uiVariationMethods, materialMethods, explorationMethods, probeMethods, qualityMethods, bindingMethods} {
		for _, m := range methods {
			register(m)
		}
	}
	for _, m := range vfxMethods {
		register(m)
	}
	for _, op := range components.Operations() {
		register(method{op, inspectComponents})
	}
	register(previewLayout)
	if mode == "editor" {
		register(table("rvt.bake", session.Save, "local a=kaiju.rvt.open{path='Content/Valley.rvt'} return kaiju.rvt.bake{id=a.id,revision=a.revision,levels=2} saves low mips from the active Stage volume. Choose 1 to 6 levels within the virtual tile resolution or 0 to clear. Run separately from Stage changes. Reopen to check bakedLevels, bakedBytes and bakeIssue.", rvtCall))
		caps = append(caps, "terrain.live")
		for _, m := range slices.Concat(liveTerrainMethods, terrainHandoffMethods) {
			register(m)
		}
		caps = append(caps, "motion.live")
		for _, m := range liveMotionMethods {
			register(m)
		}
		caps = append(caps, "editor.state")
		for _, m := range liveUIMethods {
			register(m)
		}
		caps = append(caps, "material.live", "ui.live")
		caps = append(caps, "viewport", "capture", "actions", "vfx.live", "playtest.results", "playtest.sheet")
		register(table("vfx.context", session.Command, "kaiju.vfx.context{entity='stage-entity-id',joint='12',volume=true,environment='empty'} follows an entity or animated joint in the active VFX workspace. Omit entity to use world origin. Volume defaults to false. Set environment to empty, floor, auto or stage, or omit it to keep the current preview environment.", effectCall))
		register(table("vfx.share", session.Command, "kaiju.vfx.share{name='Windy'} copies a private named variation into the artist's live VFX gallery for review. Optional revision. No preview change or save. Use a separate script after vfx.variation.", effectCall))
		register(table("vfx.seek", session.Command, "kaiju.vfx.seek{time=1.2,playing=false} moves the live playhead without editing. Optional solo layer name, parameters table, trigger to fire at tick zero, resolution='full'|'half'|'quarter'|'adaptive', qualityPercent=25|50|75|100 or overdraw=true|false.", effectCall))
		register(table("vfx.gpu_profile", session.Command, "kaiju.vfx.gpu_profile{frames=30} samples Vulkan frame and pass timings in the active VFX workspace. Read action after commit. Includes other editor rendering. KAIJU_GPU_STATS=1 adds VFX vertex and fragment invocation counts when supported.", effectCall))
		ops = append(ops, session.Operation{Name: "capture", Usage: "Capture editor, live viewport, camera_preview (Stage camera inset without UI), terrain (active Mesh Terrain preview), ui or vfx. Use production to render the Stage snapshot separately without viewport overrides. For vfx use time in seconds or times and columns for a contact sheet. Optional parameters table or trigger at tick zero."})
		ops = append(ops, editorOperations...)
	}
	w := &workspace{a: a, p: p, variants: map[string]variation{}, methods: methods, display: rendering.DefaultViewportDisplay()}
	w.live = mode == "editor"
	s := session.Session{Mode: mode, Capabilities: caps, Operations: ops, Begin: func(ctx context.Context) session.Batch { return &batch{workspace: w, ctx: ctx} }}
	s.Shutdown = func() {
		w.giJobs.Shutdown()
		if j := w.compressionJob; j != nil {
			j.cancel()
			<-j.done
		}
		w.jobs.shutdown()
	}
	s.Describe = describeOperation
	s.HelpTopics = func(op, q string) []Args {
		if op == "stage.create" {
			return stageHelp(q)
		}
		if op == "actions.run" {
			if registry, ok := a.(interface{ ActionHelp(string) []Args }); ok {
				return registry.ActionHelp(q)
			}
		}
		return nil
	}
	if live, ok := a.(interface {
		Capture(context.Context, Args) (mcp.Result, error)
	}); ok && w.live {
		s.Capabilities = append(s.Capabilities, "terrain.capture")
		s.Capture = func(ctx context.Context, a Args) (mcp.Result, error) {
			if _, supplied := a["variationData"]; supplied {
				return mcp.Result{}, errors.New("use a named variation")
			}
			if a["target"] == "production" {
				return w.capture(ctx, a)
			}
			if a["target"] == "vfx" && a["variation"] != nil {
				snap, err := w.fx.variant(a)
				if err != nil {
					return mcp.Result{}, err
				}
				a = maps.Clone(a)
				delete(a, "variation")
				a["variationData"] = snap.Data
			}
			return live.Capture(ctx, a)
		}
	}
	if mode == "headless" {
		s.Capture = w.capture
		s.Capabilities = append(s.Capabilities, "capture")
		s.Operations = append(s.Operations, session.Operation{Name: "capture", Usage: "Use target viewport for a Vulkan scene with the session grid and environment, production for the clean scene, or a windowless Vulkan geometry preview. Choose target geometry, material (first texture and tint), depth, object_ids, normals, lighting or wireframe. Optional width, height, camera, eye, lookAt, variation and time in clip seconds. Target vfx gives a CPU sprite diagnostic of the current preview, path or variation. Use time or times and columns, optional layer, parameters table or trigger at tick zero."})
	}
	if capture := s.Capture; capture != nil {
		s.Capabilities = append(s.Capabilities, "capture.targets")
		s.Operations = append(s.Operations, session.Operation{Name: "capture.targets", Bind: true, Effect: session.Read, Usage: "kaiju.capture.targets() lists PNG target names, options, readiness and next steps for this session. Pass target to inspect one."})
		s.Capabilities = append(s.Capabilities, "material.capture", "material.response_states", "ui.capture")
		s.Capabilities = append(s.Capabilities, "vfx.direction", "vfx.temporal")
		for i := range s.Operations {
			if s.Operations[i].Name == "capture" {
				s.Operations[i].Usage += " Target motion captures the private motion.draw composition at optional absolute time in seconds. Use target motion_review with name to decode an exported video. Use times and columns for a sheet of 1..16 frames. Width and height apply to the entire PNG, up to 4096 per axis."
				s.Operations[i].Usage += " Target animation renders a sampled .kanim preview at time in seconds using owner (Stage entity), optional path or id and isolated=true to show only its hierarchy. Use times and columns for a contact sheet or against for paired frames. Named variations prefer private, then shared. Use shared=true or false to force a scope and againstShared to override it for the candidate."
				s.Operations[i].Usage += " Target ui renders a private ui.preview, named variation or saved .kui path. Use a saved scenario or data at width, height, dpr and time in seconds."
				s.Operations[i].Usage += " Target studio captures the live Material Studio preview. Headless renders the preview or a named material variation on a temporary Vulkan stage. Use shots={{rig='daylight'},{variation='Frost',rig='night'}} and columns for up to eight headless studio views."
				s.Operations[i].Usage += " In both modes, target studio with states={{name='Idle'},{name='Glow',inputs={charge=1}}} renders a private Vulkan comparison from the preview or a path, id or variation. Optional mesh, time, columns and sheet width/height. See material.response_states."
				s.Operations[i].Usage += " With vfx.direction, kaiju.render.capture{target='vfx',time=1,autoFrame=true,shots={{yaw=0},{yaw=90,studio='day'}}} compares 1..16 views, parameter overrides or variations. Use flipbook={start=1,duration=2,frames=16,blend=3} instead to bake a loop. Live shots support profileFrames and gpuBudgetMs."
				s.Operations[i].Usage += " Use temporal={loop=true,compare='Mobile'} with increasing times to check motion, flicker, brightness, loop transitions and optional variation differences. Use temporal={loop=true} on a flipbook to measure the baked atlas."
			}
		}
		s.Capture = func(ctx context.Context, a Args) (mcp.Result, error) {
			if a["target"] == "compression" {
				return w.compressionCapture(ctx, a)
			}
			if a["target"] == "motion_review" {
				return w.captureMotionReview(ctx, a)
			}
			if a["target"] == "motion" {
				return w.captureMotion(ctx, a)
			}
			if a["target"] == "navigation" && !w.live {
				return w.captureNavigation(ctx, a)
			}
			if a["target"] == "animation" {
				return w.captureAnimation(ctx, a)
			}
			if a["target"] == "studio" && a["states"] != nil {
				return w.captureResponseStates(ctx, a)
			}
			if a["target"] == "ui" {
				return w.captureUI(ctx, a)
			}
			if a["target"] == "vfx" {
				return w.directVFX(ctx, a, capture)
			}
			return capture(ctx, a)
		}
	}
	return s
}

type variation struct {
	base, doc       *Document
	source, version string
	terrainSources  terrainSources
}
type workspace struct {
	giJobs            authoring.GIJobs
	compressionJob    *textureJob
	jobs              motionJobs
	motionPreview     *motionPreview
	overlay           navpreview.State
	navigation        navlab.Simulation
	sdkCache          sdkdoc.Cache
	live              bool
	uiPreview         uiDraft
	uiVariations      map[string]uiVariation
	studio            materialSession
	display           rendering.ViewportDisplay
	previewLights     *lightDraft
	fx                effectSession
	animationPreview  animationDraft
	animationVariants animationdoc.Variants
	a                 Adapter
	p                 Permissions
	variants          map[string]variation
	methods           map[string]method
}
type batch struct {
	terrain        terrainDraft
	terrainSources terrainSources
	motionDraft    *motionPreview
	longCommit     bool
	navDraft       *navlab.Simulation
	sdk            *sdkdoc.Index
	material       materialDraft
	// A draft can queue one publication, executed only after a successful script.
	publish          func() (any, error)
	viewport         *viewportDraft
	light            *lightDraft
	savingLighting   bool
	effect           effectBatch
	animation        animationDraft
	animationMissing []string
	schemas          project.ComponentBindings
	schemaErr        error
	layout           authoring.UILayout
	ui               uiDraft
	write            ContentWrite
	*workspace
	ctx                                      context.Context
	base, doc                                *Document
	save, frame, dirty                       bool
	preview, accept, discard, action, source string
	aborted                                  bool
	result                                   any
	params                                   Args
}

func (b *batch) LongCommit() bool                     { return b.longCommit }
func (b *batch) SetCommitContext(ctx context.Context) { b.ctx = ctx }
func (b *batch) SetSource(s string)                   { b.source = s }
func (b *batch) load() error {
	if b.base != nil {
		return nil
	}
	d, err := b.a.Snapshot(b.ctx)
	if err != nil {
		return err
	}
	b.base = d
	b.doc = d.Clone()
	return nil
}
func (b *batch) Call(name string, a Args) (any, error) {
	if name == "history.abort" {
		b.aborted = true
		return true, nil
	}
	if b.action != "" || b.discard != "" || b.write != nil || b.publish != nil {
		return nil, errors.New("queue the content, UI or history action last in its own script")
	}
	if strings.HasPrefix(name, "navigation.") {
		if name == "navigation.overlay_status" {
			if len(a) != 0 {
				return nil, errors.New("overlay_status takes no arguments")
			}
			if b.live {
				return b.a.Invoke(b.ctx, name, nil)
			}
			if b.overlay.Status == "" {
				return new(navpreview.Controller).State(), nil
			}
			if b.overlay.Options.Visible {
				// A Stage edit may have changed the route since the last command.
				f, state, err := b.navigationFrame(b.ctx, nil)
				if err != nil {
					return nil, err
				}
				state.Truncated = visitNavigationMap(f, func(navdebug.Primitive) { state.Primitives++ })
				return state, nil
			}
			return b.overlay, nil
		}
		if name == "navigation.overlay" {
			if b.base != nil || b.frame || b.navDraft != nil {
				return nil, errors.New("configure navigation overlay separately")
			}
			b.action, b.params = name, a
			return true, nil
		}
		if name == "navigation.stage" || name == "navigation.bake_stage" || name == "navigation.probe_stage" {
			if err := b.load(); err != nil {
				return nil, err
			}
			return b.navigation.Stage(b.ctx, &b.navDraft, b.doc, name, a)
		}
		return b.navigation.Call(b.ctx, &b.navDraft, name, a)
	}
	switch name {
	case "editor.state", "capture.targets":
		return b.discoverCapture(name, a)
	case "viewport.display", "viewport.configure", "viewport.preset", "viewport.reset":
		return b.viewportCall(name, a)
	case "history.label":
		return true, nil
	case "history.list":
		out := []Args{}
		for _, k := range slices.Sorted(maps.Keys(b.variants)) {
			v := b.variants[k]
			info, err := v.doc.Call("stage.summary", nil)
			if err != nil {
				return nil, err
			}
			out = append(out, Args{"name": k, "version": v.version, "stage": info, "changes": authoring.Changes(v.base, v.doc), "script": v.source})
		}
		return out, nil
	case "selection", "actions.list", "actions.definitions", "actions.can_run", "actions.status", "playtest.results", "viewport.pick", "viewport.pick_all", "viewport.camera_status", "viewport.gi_status":
		return b.a.Invoke(b.ctx, name, a)
	case "actions.run", "history.undo", "history.redo", "viewport.camera", "viewport.mode", "viewport.gi_probes":
		if b.base != nil || b.frame {
			return nil, errors.New("cannot mix UI actions with stage operations")
		}
		b.action, b.params = name, a
		return true, nil
	case "viewport.frame_all":
		if b.preview != "" {
			return nil, errors.New("cannot frame an unapplied preview")
		}
		if err := b.load(); err != nil {
			return nil, err
		}
		b.frame = true
		return true, nil
	case "stage.save":
		if !b.p.Save {
			return nil, errors.New("save permission required")
		}
		if b.preview != "" {
			return nil, errors.New("cannot save a preview")
		}
		if err := b.load(); err != nil {
			return nil, err
		}
		if n, _ := a["name"].(string); n != "" {
			if strings.ContainsAny(n, "/\\:") || n == "." || n == ".." {
				return nil, errors.New("expected a stage name")
			}
			b.doc.Name = n
		}
		b.save = true
		return true, nil
	case "history.preview", "history.accept", "history.discard":
		k, _ := a["name"].(string)
		if k == "" || len(k) > 128 || b.base != nil {
			return nil, errors.New("choose a named variation before editing")
		}
		v, ok := b.variants[k]
		if a["version"] != nil && v.version != a["version"] {
			return nil, errors.New("variation changed, refresh the list")
		}
		if name == "history.preview" && ok {
			return nil, errors.New("variation already exists, discard it first")
		}
		if name == "history.discard" {
			if !ok {
				return nil, errors.New("variation not found")
			}
			b.discard = k
			return true, nil
		}
		if err := b.load(); err != nil {
			return nil, err
		}
		if name == "history.preview" {
			if !ok && len(b.variants) >= 8 {
				return nil, errors.New("discard a variation first (limit 8)")
			}
			b.preview = k
		} else {
			if !ok {
				return nil, errors.New("variation not found")
			}
			var only []string
			if a["ids"] != nil {
				ids, ok := a["ids"].([]any)
				if !ok || len(ids) == 0 {
					return nil, errors.New("ids must be a nonempty array")
				}
				for _, raw := range ids {
					id, _ := raw.(string)
					only = append(only, id)
				}
			}
			merged, err := authoring.Merge(v.base, v.doc, b.base, only)
			if err != nil {
				return nil, err
			}
			b.accept = k
			b.doc = merged
			b.terrainSources = v.terrainSources.selected(only)
			b.dirty = true
		}
		return true, nil
	}
	return b.documentCall(name, a)
}

func (b *batch) Commit() error {
	if b.aborted {
		return errors.New("transaction aborted")
	}
	if err := b.commitWorkspace(); err != nil {
		return err
	}
	if b.navDraft != nil {
		b.navigation = *b.navDraft
	}
	if b.motionDraft != nil {
		b.motionPreview = b.motionDraft
	}
	return nil
}

func (b *batch) commitWorkspace() error {
	if d := b.viewport; d != nil && d.display != d.before.Configured {
		if b.live {
			// A live display and a stage edit have different commit points.
			// Refuse to partially apply either if the other could fail.
			if b.independent() != nil || b.write != nil || b.action != "" || b.discard != "" || b.publish != nil || (b.light != nil && b.light.changed) {
				return errors.New("preview the editor viewport separately from other changes")
			}
			_, err := b.a.Invoke(b.ctx, "viewport.configure", Args{"before": d.before, "display": d.display})
			return err
		}
		if err := b.commitChanges(); err != nil {
			return err
		}
		b.workspace.display = d.display
		return nil
	}
	return b.commitChanges()
}

func (b *batch) commitChanges() error {
	if b.light != nil && b.light.changed && !b.savingLighting {
		if b.write != nil {
			return errors.New("preview lighting separately from content writes")
		}
		if err := b.independent(); err != nil {
			return err
		}
		if b.action != "" || b.publish != nil {
			return errors.New("preview lighting separately")
		}
		if b.live {
			if _, err := b.a.Invoke(b.ctx, "render.configure", Args{"lighting": b.light.config, "before": b.base.Lighting, "previewGI": b.light.previewGI, "giPlatform": b.light.giPlatform}); err != nil {
				return err
			}
		}
		if !b.live {
			b.previewLights = b.light
		}
	}
	if b.publish != nil {
		if err := b.ctx.Err(); err != nil {
			return err
		}
		v, err := b.publish()
		b.result = v
		return err
	}
	if b.write != nil {
		if !b.p.Save {
			return errors.New("save permission required")
		}
		if err := b.ctx.Err(); err != nil {
			return err
		}
		v, err := b.a.WriteContent(b.ctx, b.base, b.write)
		if b.savingLighting && err == nil {
			v = Args{"saved": true}
		}
		b.result = v
		return err
	}
	if b.action != "" {
		if b.action == "navigation.overlay" && !b.live {
			_, state, err := b.navigationFrame(b.ctx, b.params)
			if err == nil {
				b.workspace.overlay = state
				b.result = state
			}
			return err
		}
		v, err := b.a.Invoke(b.ctx, b.action, b.params)
		b.result = v
		return err
	}
	if b.discard != "" {
		delete(b.variants, b.discard)
		return nil
	}
	// A script can place several terrains or accept a much older preview.
	// Compare each source at the point the Stage edit leaves the batch.
	if err := b.terrainSources.check(b); err != nil {
		return err
	}
	if b.preview != "" {
		b.variants[b.preview] = variation{b.base, b.doc, b.source, rand.Text(), b.terrainSources}
		return nil
	}
	if b.dirty || b.save || b.frame {
		if err := b.a.Apply(b.ctx, b.base, b.doc, b.save, b.frame); err != nil {
			return err
		}
		delete(b.variants, b.accept)
	}
	return nil
}
func (b *batch) Details() Args {
	d := Args{}
	if len(b.animationMissing) != 0 {
		d["missingTargets"] = b.animationMissing
	}
	if b.result != nil {
		d["action"] = b.result
	}
	if b.dirty {
		d["changes"] = authoring.Changes(b.base, b.doc)
	}
	if b.preview != "" {
		d["variation"] = b.preview
	}
	if b.save {
		d["saved"] = b.doc.Name
	}
	return d
}

type Offline struct {
	OneShot    bool       // CLI invocations cannot retain background jobs.
	currentMu  sync.Mutex // A background export rechecks project identity before publish.
	Current    *Document
	undo, redo []*Document
}

func (o *Offline) Snapshot(context.Context) (*Document, error) { return o.Current, nil }
func (o *Offline) Apply(ctx context.Context, before, after *Document, save, frame bool) error {
	if frame {
		return errors.New("viewport requires a live editor")
	}
	if err := mcp.BeginCommit(ctx); err != nil {
		return err
	}
	if save {
		if err := after.Save(); err != nil {
			return err
		}
	}
	if !reflect.DeepEqual(before.Stage, after.Stage) {
		o.undo = append(o.undo, before)
		if len(o.undo) > 32 {
			o.undo[0] = nil
			o.undo = o.undo[1:]
		}
		o.redo = nil
	}
	o.currentMu.Lock()
	defer o.currentMu.Unlock()
	o.Current = after
	return nil
}
func (o *Offline) CheckProjectWrite(ctx context.Context, before *Document) error {
	o.currentMu.Lock()
	defer o.currentMu.Unlock()
	if o.Current != before {
		return errors.New("project changed during script")
	}
	return ctx.Err()
}

func (o *Offline) WriteContent(ctx context.Context, before *Document, write ContentWrite) (Args, error) {
	if err := o.CheckProjectWrite(ctx, before); err != nil {
		return nil, err
	}
	v, err := write(ctx, before)
	if err != nil {
		return nil, err
	}
	if err := before.RefreshDebug(); err != nil {
		return nil, err
	}
	return v, nil
}

func (o *Offline) Invoke(_ context.Context, k string, _ Args) (any, error) {
	from, to := &o.undo, &o.redo
	switch k {
	case "history.undo":
	case "history.redo":
		from, to = to, from
	default:
		return nil, fmt.Errorf("%s requires a live editor", k)
	}
	if len(*from) == 0 {
		return nil, errors.New("empty history")
	}
	*to = append(*to, o.Current)
	i := len(*from) - 1
	o.currentMu.Lock()
	defer o.currentMu.Unlock()
	ppu, display := o.Current.ProjectPPU, o.Current.ProjectDisplay
	o.Current = (*from)[i]
	o.Current.ProjectPPU, o.Current.ProjectDisplay = ppu, display
	*from = (*from)[:i]
	return true, nil
}
