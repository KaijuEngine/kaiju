package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/automation/components"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/project"
)

// A document method supplies a single descriptor for dispatch, discoverability,
// access checks and Lua. Use Bind for operations taking one options table.
// Only Edit operations participate in stage history and three-way merges.
type method struct {
	session.Operation
	run func(*batch, string, Args) (any, error)
}

func table(name string, effect session.Effect, usage string, run func(*batch, string, Args) (any, error)) method {
	return method{session.Operation{Name: name, Effect: effect, Usage: usage, Bind: true}, run}
}

var documentMethods = []method{
	table("rvt.open", session.Read, "kaiju.rvt.open{path='Content/Valley.rvt'} reads settings and revision. Supply an ID instead of a path or omit both for defaults. settings.writerMode selects auto, gpu or cpu. settings.adaptive enables up to 512 virtual tiles per side. settings.compression requests block compression.", rvtCall),
	table("rvt.save", session.Save, "local r=kaiju.rvt.open() r.path='Content/Valley.rvt' r.settings.writerMode='auto' r.settings.compression=true return kaiju.rvt.save(r). Compressed tiles round odd borders up to the next even texel. Reopen to inspect saved settings. Preserve the opened ID and revision for edits. Save separately from Stage edits.", rvtCall),
	table("rvt.fit", session.Edit, "kaiju.rvt.fit{id='Valley volume',selection={'Meadow','Cliff'},padding=1} updates the RVTVolume component to contain selected Stage meshes and descendants. Use terrain='Terrain root' instead of selection to fit a published terrain.", rvtCall),
	table("compression.inspect", session.Read, "kaiju.compression.inspect{target='web',id=textureID} returns inherited fields, sources, inferred usage and warnings. Use a texture ID or folder path. Supports offset and limit. Targets are web, android, ios, windows, linux and darwin.", compressionOp),
	table("compression.analyze", session.Read, "kaiju.compression.analyze{target='web',async=true} evaluates candidates without saving. Omit async for a synchronous report.", compressionOp),
	table("compression.status", session.Read, "kaiju.compression.status{jobId=id} returns progress or a page of ranked results.", compressionOp),
	table("compression.cancel", session.Read, "kaiju.compression.cancel{jobId=id} stops this session's texture analysis.", compressionOp),
	table("compression.compare", session.Read, "kaiju.compression.compare{target='web',id=textureID} reports encoded bytes, GPU estimates and preview capture arguments.", compressionOp),
	table("compression.plan", session.Read, "kaiju.compression.plan{target='web',changes={{scope='Content/Art',target='web',set={resolution='1024'}}}} previews settings. Scope is project, folder or texture ID. Use 'all' for general values and 'inherit' to reset. Set quality (auto, compact, lossless), priority (auto, download, memory, performance), resolution (original, 256, 512, 1024, 2048, 4096, 8192), usage (auto, color, normal, mask, ui, data, mutable), format (auto, raster, blocks), mips (full, base) or project web delivery (universal, specialized).", compressionOp),
	table("compression.apply", session.Save, "kaiju.compression.apply{target='web',revision=plan.revision,changes=plan.changes} saves one approved batch. Repeat the reviewed changes and target.", compressionOp),
	table("project.android_render", session.Read, "kaiju.project.android_render() returns the project's Android render percent. Zero means native.", func(b *batch, _ string, _ Args) (any, error) {
		return Args{"percent": b.doc.ProjectDisplay.AndroidRenderPercent}, nil
	}),
	table("project.set_android_render", session.Save, "kaiju.project.set_android_render{percent=50} saves the Android Vulkan render scale for the scene, effects and UI. Use 25 through 100 or zero for native. Rebuild the game to apply.", func(b *batch, _ string, a Args) (any, error) {
		if err := b.independent(); err != nil {
			return nil, err
		}
		b.write = func(ctx context.Context, d *Document) (Args, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return d.SetAndroidRender(a)
		}
		return true, nil
	}),
	table("project.ppu", session.Read, "kaiju.project.ppu() returns the project pixelsPerUnit used by textures without an override.", func(b *batch, _ string, _ Args) (any, error) {
		return Args{"pixelsPerUnit": b.doc.PixelsPerUnit()}, nil
	}),
	table("project.set_ppu", session.Save, "kaiju.project.set_ppu{pixelsPerUnit=32} saves the positive project default independently of Stage edits.", func(b *batch, _ string, a Args) (any, error) {
		if err := b.independent(); err != nil {
			return nil, err
		}
		b.write = func(ctx context.Context, d *Document) (Args, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return d.SetProjectPPU(a)
		}
		return true, nil
	}),
	table("project.validate", session.Read, "kaiju.project.validate() checks all project materials, sources, Stage assignments, component schemas and references. Uses the active Stage snapshot. Inspect valid, issues, optional warnings and sourceRoundTrips.", func(b *batch, _ string, _ Args) (any, error) {
		return b.doc.ValidateProject(b.ctx)
	}),
	table("sdk.search", session.Read, "kaiju.sdk.search{query='dynamic mesh',limit=10} ranks exported Go declarations by symbol, import path, signature and Go documentation in the project's active SDK. Use a returned symbol with sdk.describe.", sdkLookup),
	table("sdk.describe", session.Read, "kaiju.sdk.describe{symbol='rendering.MeshCache.DynamicMesh'} returns the game SDK signature, Go comment including documented examples, members and module-relative source location. Qualify ambiguous names with the import path.", sdkLookup),
	table("stage.bounds", session.Read, "kaiju.stage.bounds{id='Arch'} measures world-space min, max, center and size for layout review. Includes meshes and sprite quads, including children unless descendants=false. Use the center as capture lookAt.", func(b *batch, _ string, a Args) (any, error) {
		return b.doc.StageBounds(a)
	}),
	table("stage.plan_collision", session.Read, "kaiju.stage.plan_collision{id='Counter'} previews local mesh bounds as a box collider. Returns components, existing and locked. Optional padding per side, descendants (default true for empty nodes).", collisionBounds),
	table("stage.generate_collision", session.Edit, "kaiju.stage.generate_collision{id='Counter'} fits a rigidbody box. Same options as stage.plan_collision. Use replace=true to refit an existing shape.", collisionBounds),
	table("stage.references", session.Read, "kaiju.stage.references{} reports roles, target IDs and issues. Create with s:create('reference',{fields={Role='Player',Target=e.id}}). Many=true for lists. Optional Component and Trigger constraints.", inspectReferences),

	table("input.controls", session.Read, "kaiju.input.controls() lists keyboard keys, gamepad buttons, axes, gestures and device count.", inputActions),
	table("input.current", session.Read, "kaiju.input.current() returns saved project actions, path and revision. New projects start with no actions. Rebuild after changing the embedded map.", inputActions),
	table("input.validate", session.Read, "kaiju.input.validate{actions=kaiju.input.current().actions} returns valid and optional error. Bind key, button, axis or gesture (optional momentum for continuous gestures) with optional scale, gamepad device and axis deadzone. Action repeatDelay and repeatInterval use seconds.", inputActions),
	table("input.save", session.Save, "kaiju.input.save{revision=current.revision,actions=current.actions} replaces the project input map on commit. Use input.current and input.validate first. Read action.revision after save.", inputActions),

	table("assets.plan_import", session.Read, "kaiju.assets.plan_import{source='Imports/box.obj',path='Content/Models/box.obj'} checks project sources and destination without writing. Add metadata=true for GLB/glTF kaiju.* extras, roles and component counts.", importAsset),
	table("assets.import", session.Save, "kaiju.assets.import{source='Imports/box.obj',path='Content/Models/box.obj',revision=plan.revision} queues import. metadata=true validates Blender extras. Read action.id after commit.", importAsset),
	table("assets.plan_reimport", session.Read, "kaiju.assets.plan_reimport{id=model,source='Imports/Bank.glb'} previews changes and Stage instances. Optional remap={newkey='oldkey'}, material=sharedID. Omit source to reuse saved export. metadata=true reviews extras for future placements.", modelReimport),
	table("assets.reimport", session.Save, "kaiju.assets.reimport{id=model,source='Imports/Bank.glb',revision=plan.revision} replaces only the reviewed GLB/glTF source. Repeat all options from plan_reimport.", modelReimport),
	table("assets.place_model", session.Edit, "kaiju.assets.place_model{id=model,name='Bank',position=vec3(),material=sharedID} creates editable Stage entities from an imported hierarchy, including GLBs generated by KaijuMeshSet.Serialize. Use scene=0 for the first glTF scene (default: authored scene). Stage imports editable cameras and punctual lights. Use variant='Blue' for a named glTF material variant, or material for one shared override. Optional linked=true shares identical primitives. metadata=true maps kaiju.role, kaiju.many and kaiju.collision.autoBounds. Returns root and instance IDs.", placeModel),
	table("assets.move", session.Save, "kaiju.assets.move{id=asset.id,folder='Content/World'} moves a Terrain asset into a Content folder, preserving its Content ID and published Stage links. Run separately. Read action.path after commit.", organizeTerrainAsset),
	table("assets.rename", session.Save, "kaiju.assets.rename{id=asset.id,name='Cliffs'} renames a Terrain asset without an extension. Keeps its Content ID and published Stage links. Run separately. Read action.path after commit.", organizeTerrainAsset),
	table("assets.always_package", session.Read, "kaiju.assets.always_package() lists explicit release roots with their rules and warnings.", func(b *batch, _ string, _ Args) (any, error) { return b.doc.AlwaysPackage() }),
	table("assets.set_always_package", session.Save, "kaiju.assets.set_always_package{id=asset.id,enabled=true} sets an individual rule. Pass folder='Content/UI' instead of id for a recursive rule.", func(b *batch, _ string, a Args) (any, error) {
		if err := b.independent(); err != nil {
			return nil, err
		}
		b.write = func(ctx context.Context, d *Document) (Args, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return d.SetAlwaysPackage(a)
		}
		return true, nil
	}),
	table("assets.set_texture_filter", session.Save, "kaiju.assets.set_texture_filter{id=asset.id,mode='Nearest'} saves Linear, Nearest or Inherit for a texture file. assets.get reports filterMode, inheritedFilter and filter.", setTextureFilter),
	table("assets.set_virtual_texture", session.Save, "kaiju.assets.set_virtual_texture{id=asset.id,mode='srgb'} enables streaming pages on an imported texture. Choose srgb for color, linear for data, normal for tangent normals, off to disable. For a name.1001.ext tile set choose udim-srgb, udim-linear or udim-normal. Rebuilds dependent Material Studio shaders and preserves the ordinary texture. Read assets.get(id).virtualTexture, texture.meta{id=id}.udim and action.updatedMaterials.", setVirtualTexture),

	table("texture.meta", session.Read, "kaiju.texture.meta{id=asset.id} (or path='Content/hero.png') returns dimensions, isSprite, effective pixelsPerUnit, pixelsPerUnitOverride, inheritsPixelsPerUnit, nineSlice, sprites and animations.", textureOp),
	table("texture.plan_detect", session.Read, "kaiju.texture.plan_detect{id=asset.id,mode='alpha',mergeDistance=0,minSize=2} previews auto-detected sprite boxes without saving. Use mode='color' with autoCorner=true or bgColor='#ff00ff' and tolerance=12.", textureOp),
	table("texture.detect_sprites", session.Save, "kaiju.texture.detect_sprites{id=asset.id,mode='alpha'} auto-detects sprites and saves them to .kaiju.json (preserving existing names/pivots/nine-slices unless replace=true).", textureOp),
	table("texture.slice_grid", session.Save, "kaiju.texture.slice_grid{id=asset.id,cols=4,rows=2,skipEmpty=true} slices a texture into a uniform grid (cols/rows or cellWidth/cellHeight, optional offsetX/Y, paddingX/Y) and saves.", textureOp),
	table("texture.set_meta", session.Save, "kaiju.texture.set_meta{id=asset.id,isSprite=true,pixelsPerUnit=32,nineSlice={left=8,top=8,right=8,bottom=8,displayScale=0.44,preserveTransparency=true}} updates texture sprite/nine-slice metadata. For whole-texture UI backgrounds, displayScale sizes corners (default 1) and preserveTransparency skips the fill under multiply (default false). Set pixelsPerUnit=0 to inherit project PPU. Pass spriteKey to set per-sprite nineSlice, or nineSlice=false to clear.", textureOp),
	table("texture.upsert_sprite", session.Save, "kaiju.texture.upsert_sprite{id=asset.id,key='idle_0',name='Idle 0',x=0,y=0,width=32,height=32,pivot={0.5,1}} adds or updates a sprite box.", textureOp),
	table("texture.delete_sprites", session.Save, "kaiju.texture.delete_sprites{id=asset.id,keys={'sprite_0','sprite_1'}} deletes one or more sprite boxes and prunes invalid animation frames.", textureOp),
	table("texture.combine_sprites", session.Save, "kaiju.texture.combine_sprites{id=asset.id,keys={'part_a','part_b'}} merges 2+ sprites into one encompassing box and repoints animation frames.", textureOp),
	table("texture.set_animation", session.Save, "kaiju.texture.set_animation{id=asset.id,name='walk',fps=12,loop='loop',frames={'sprite_0','sprite_1'}} creates or updates a sprite animation clip. Frames accept key strings or {spriteKey,hold} tables.", textureOp),
	table("texture.delete_animation", session.Save, "kaiju.texture.delete_animation{id=asset.id,name='walk'} deletes a named sprite animation clip.", textureOp),

	table("animation.list", session.Read, "kaiju.animation.list{query='Player',limit=10} lists transform timelines.", animate),
	table("animation.get", session.Read, "kaiju.animation.get{id=e.id} returns the entity timeline.", animate),
	table("animation.morphs", session.Read, "kaiju.animation.morphs{id=meshID} lists each submesh's target names, one-based indices and default weights.", animate),
	table("animation.clips", session.Read, "kaiju.animation.clips{id=meshID} lists imported mesh animation clips.", animate),
	table("animation.sample", session.Read, "kaiju.animation.sample{id=e.id,time=0.5} returns the pose at a time in seconds.", animate),
	table("animation.create", session.Edit, "kaiju.animation.create{id=e.id,name='Move',mode='pingpong',autoplay=true,keyframes={{time=0,position=vec3()},{time=1,position=vec3(2,0,0)}}}", animate),
	table("animation.set", session.Edit, "kaiju.animation.set{id=e.id,mode='loop',speed=2,autoplay=true,duration=3}. Modes are once, loop and pingpong.", animate),
	table("animation.keyframe", session.Edit, "kaiju.animation.keyframe{id=e.id,time=1,position=vec3(1,2,3),interpolation='linear'}. Set position, rotation or scale.", animate),
	table("animation.remove_keyframe", session.Edit, "kaiju.animation.remove_keyframe{id=e.id,time=1}", animate),
	table("animation.seek", session.Edit, "kaiju.animation.seek{id=e.id,time=0.5} applies a sampled pose to the stage.", animate),
	table("animation.delete", session.Edit, "kaiju.animation.delete{id=e.id} removes the timeline.", animate),

	table("ui.create", session.Draft, `kaiju.ui.create{path="Content/UI/Hud.kui",source='<kui version="1"><body key="root"></body></kui>'} creates a private native draft. Omit source for a blank screen. HTML/CSS also accepted via html or css.`, layout),
	table("ui.open", session.Draft, "kaiju.ui.open{path='Content/UI/Hud.kui'} opens a script-local draft by path or asset id.", layout),
	table("ui.inspect", session.Read, "kaiju.ui.inspect{path='Content/UI/Hud.kui',key='root'} inspects a saved layout. Omit path for the open draft.", layout),
	table("ui.source", session.Read, "kaiju.ui.source{} returns the draft source or pass path to read a saved layout.", layout),
	table("ui.replace", session.Draft, "kaiju.ui.replace{html=source} or kaiju.ui.replace{css=source}", layout),
	table("ui.append", session.Draft, "kaiju.ui.append{parent='hud',tag='span',id='score',text='0'}", layout),
	table("ui.set", session.Draft, "kaiju.ui.set{id='score',text='10',style={color='#ffffff'}}. Use attrs for HTML attributes.", layout),
	table("ui.remove", session.Draft, "kaiju.ui.remove{id='score'} deletes an element from the draft.", layout),
	table("ui.validate", session.Draft, "kaiju.ui.validate{data={Score=10}} checks the current draft before saving or previewing.", layout),
	table("ui.save", session.Save, "kaiju.ui.save{} queues the draft for writing. Read action.id after commit.", layout),
}

var previewLayout = table("ui.preview", session.Command, "kaiju.ui.preview{data={Score=10}} publishes a private preview. Capture target ui after commit. Use ui.resume to continue .kui work.", layout)

func animate(b *batch, name string, a Args) (any, error) { return b.doc.Animation(name, a) }

func collisionBounds(b *batch, name string, a Args) (any, error) {
	return b.doc.GenerateCollision(a, name == "stage.generate_collision")
}

func placeModel(b *batch, _ string, a Args) (any, error) { return b.doc.PlaceModelContext(b.ctx, a) }

func modelReimport(b *batch, name string, a Args) (any, error) {
	if name == "assets.plan_reimport" {
		return b.doc.ModelReimport(b.ctx, a, false)
	}
	if err := b.independent(); err != nil {
		return nil, err
	}
	b.write = func(ctx context.Context, d *Document) (Args, error) { return d.ModelReimport(ctx, a, true) }
	return true, nil
}

func inspectReferences(b *batch, _ string, _ Args) (any, error) {
	return project.CheckStageReferences(b.doc.Stage.ToMinimized()), nil
}

func (b *batch) loadSchemas() error {
	if b.schemas == nil && b.schemaErr == nil {
		b.schemas, b.schemaErr = b.doc.ComponentBindings(b.ctx)
	}
	return b.schemaErr
}

func inspectComponents(b *batch, name string, a Args) (any, error) {
	if err := b.loadSchemas(); err != nil {
		return nil, err
	}
	return components.Inspect(name, a, b.schemas)
}

// ContentWrite is run only after a successful script, once the adapter
// has revalidated project identity and grants. One write per request avoids
// reporting an atomic stage transaction across separate file formats.
type ContentWrite func(context.Context, *Document) (Args, error)

func (b *batch) independent() error {
	if b.dirty || b.save || b.frame || b.preview != "" {
		return errors.New("run a content operation separately from stage changes or variations")
	}
	return nil
}

func importAsset(b *batch, name string, a Args) (any, error) {
	if name == "assets.plan_import" {
		return b.doc.PlanImportContext(b.ctx, a)
	}
	if err := b.independent(); err != nil {
		return nil, err
	}
	b.write = func(ctx context.Context, d *Document) (Args, error) { return d.ImportAsset(ctx, a) }
	return true, nil
}

func setTextureFilter(b *batch, _ string, a Args) (any, error) {
	if err := b.independent(); err != nil {
		return nil, err
	}
	id, _ := a["id"].(string)
	mode, _ := a["mode"].(string)
	b.write = func(ctx context.Context, d *Document) (Args, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		return d.SetTextureFilter(id, mode)
	}
	return true, nil
}

func setVirtualTexture(b *batch, _ string, a Args) (any, error) {
	if err := b.independent(); err != nil {
		return nil, err
	}
	id, _ := a["id"].(string)
	mode, _ := a["mode"].(string)
	if id == "" || mode == "" || len(a) != 2 {
		return nil, errors.New("provide only a texture id and mode (off, srgb, linear, normal, udim-srgb, udim-linear, udim-normal)")
	}
	b.write = func(ctx context.Context, d *Document) (Args, error) {
		return d.SetVirtualTexture(ctx, id, mode)
	}
	return true, nil
}

func textureOp(b *batch, name string, a Args) (any, error) {
	switch name {
	case "texture.meta":
		return b.doc.TextureMeta(a)
	case "texture.plan_detect":
		return b.doc.PlanDetectSprites(a)
	}
	if err := b.independent(); err != nil {
		return nil, err
	}
	b.write = func(ctx context.Context, d *Document) (Args, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		switch name {
		case "texture.detect_sprites":
			return d.DetectSprites(a)
		case "texture.slice_grid":
			return d.SliceSpriteGrid(a)
		case "texture.set_meta":
			return d.SetTextureMeta(a)
		case "texture.upsert_sprite":
			return d.UpsertSprite(a)
		case "texture.delete_sprites":
			return d.DeleteSprites(a)
		case "texture.combine_sprites":
			return d.CombineSprites(a)
		case "texture.set_animation":
			return d.SetSpriteAnimation(a)
		case "texture.delete_animation":
			return d.DeleteSpriteAnimation(a)
		default:
			return nil, fmt.Errorf("unknown texture operation %q", name)
		}
	}
	return true, nil
}

func layout(b *batch, name string, a Args) (any, error) {
	if b.doc.Files == nil || b.doc.Cache == nil {
		return nil, errors.New("UI authoring needs an open project")
	}
	if b.preview != "" {
		return nil, errors.New("use ui.preview to preview layouts in the editor")
	}
	if name == "ui.save" || name == "ui.preview" {
		if err := b.independent(); err != nil {
			return nil, err
		}
	}
	path, _ := a["path"].(string)
	if name == "ui.open" && path == "" {
		id, _ := a["id"].(string)
		path = b.doc.Cache.SourcePath(id)
	}
	if strings.HasSuffix(path, ".kui") || (path == "" && name != "ui.create" && name != "ui.open" && b.ui.doc != nil) {
		return studioUI(b, name, a)
	}
	v, err := b.layout.Call(b.doc, name, a)
	if err == nil && (name == "ui.create" || name == "ui.open") {
		b.ui = uiDraft{}
	}
	if err != nil {
		return nil, err
	}
	switch name {
	case "ui.save":
		info, _ := v.(Args)
		b.write = func(_ context.Context, d *Document) (Args, error) {
			id, err := b.layout.Save(d)
			if err != nil {
				return nil, err
			}
			result := Args{"id": id, "path": info["path"]}
			if info["new"] == true {
				result["ids"] = []string{id}
			} else {
				result["updated"] = true
			}
			return result, nil
		}
	case "ui.preview":
		return nil, errors.New("native previews require a .kui source")
	}
	return v, nil
}

func (b *batch) documentCall(name string, a Args) (any, error) {
	m, ok := b.methods[name]
	if !ok {
		return nil, fmt.Errorf("unavailable operation %q", name)
	}
	if m.Effect == session.Save && !b.p.Save {
		return nil, errors.New("save permission required")
	}
	// These operations need only the live terrain. In particular, reading
	// its revision before actions.run must not start a Stage transaction.
	switch name {
	case "terrain.current", "terrain.view", "terrain.pick", "terrain.review",
		"terrain.inspector", "terrain.set_tool", "terrain.tool_action", "terrain.trial",
		"terrain.show", "terrain.preview", "terrain.accept", "terrain.discard", "terrain.set_view":
		return m.run(b, name, a)
	}
	// Project reads and effect edits don't need to clone the Stage.
	if strings.HasPrefix(name, "sdk.") || strings.HasPrefix(name, "motion.") {
		return m.run(b, name, a)
	}
	if strings.HasPrefix(name, "vfx.") {
		if b.effect.project == nil {
			var err error
			b.effect.project, err = b.projectSnapshot()
			if err != nil {
				return nil, err
			}
		}
		return m.run(b, name, a)
	}
	if err := b.load(); err != nil {
		return nil, err
	}
	var v any
	var err error
	if m.run == nil {
		projectEdit := m.Effect == session.Edit && authoring.NeedsComponentBindings(a)
		if b.doc.Bindings == nil && (name == "stage.components" || projectEdit) {
			if err := b.loadSchemas(); err != nil {
				// Keep built-ins discoverable with broken project sources. For
				// project-only queries, report the scan failure instead of [].
				if name == "stage.components" && b.ctx.Err() == nil {
					result, callErr := b.doc.Call(name, a)
					rows, _ := result.([]Args)
					if callErr != nil || len(rows) > 0 {
						return rows, callErr
					}
				}
				return nil, err
			}
			// Never persist a headless schema snapshot in history.
			b.doc.Bindings = b.schemas
			defer func() { b.doc.Bindings = nil }()
		}
		v, err = b.doc.Call(name, a)
	} else {
		v, err = m.run(b, name, a)
	}
	if err == nil && m.Effect == session.Edit {
		b.dirty = true
	}
	return v, err
}

func (b *batch) projectSnapshot() (*Document, error) {
	if live, ok := b.a.(interface {
		ProjectSnapshot(context.Context) (*Document, error)
	}); ok {
		return live.ProjectSnapshot(b.ctx)
	}
	return b.a.Snapshot(b.ctx)
}
