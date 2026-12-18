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
	table("stage.lighting2d", session.Read, "kaiju.stage.lighting2d{point={0,0},layer=0,normal={0,0,1}} reports linear RGB contributions, shadow fraction and sorting layer filtering for each light2d.", light2DOperation),
	table("stage.query2d", session.Read, "kaiju.stage.query2d{point={0,0}} tests Shape 2D regions without simulation. Use point with optional tolerance, min and max for a box, or from and to for a ray segment. Returns count and hits.", shapeOperation),
	table("stage.trace_shape", session.Read, "kaiju.stage.trace_shape{id='Hero',threshold=128,tolerance=1} traces the largest opaque sprite outline. Returns islands, holes, shape and editable fields for shape2d.", shapeOperation),
	table("stage.tile", session.Read, "kaiju.stage.tile{id='Ground',x=-1,y=2} returns occupied, cell, tile definition, chunk, world origin and center.", tileOperation),
	table("stage.tiles", session.Read, "kaiju.stage.tiles{id='Ground'} inspects the grid, tileset, cell count, local bounds, sorting, visibility and locks.", tileOperation),
	table("stage.connected_tiles", session.Read, "kaiju.stage.connected_tiles{id='Ground',x=0,y=0} returns edge-connected matching cells as a relative stamp with from, to and count.", tileOperation),
	table("stage.copy_tiles", session.Read, "kaiju.stage.copy_tiles{id='Ground',from={x=-2,y=0},to={x=1,y=1}} copies a sparse stamp relative to the lower left of an inclusive selection.", tileOperation),
	table("stage.preview_tiles", session.Read, "kaiju.stage.preview_tiles{id='Ground',tile='grass',path={{x=0,y=0},{x=4,y=2}}} checks a stage.paint_tiles stroke without applying it. Returns changed and count.", tileOperation),
	table("stage.paint_tiles", session.Edit, "kaiju.stage.paint_tiles{id='Ground',tile='grass',x=0,y=1} applies one undoable stroke. Supply path={{x=0,y=1},{x=9,y=1}} for a drag. Choose brush, erase, paste, terrain, terrainErase, entity or convert. Supply from and to for rectangle, clear, fill, move, duplicate, replace, line, ellipse, pattern or scatter. Set seed for terrain or scatter, density (1-100) for scatter. Place a tile as a sprite or use template for entity. Convert removes one cell and creates an editable child. Use x,y for a seed or destination. A stamp can replace tile. Rotation is clockwise degrees after flipX and flipY.", tileOperation),
	table("stage.draw_order", session.Read, "kaiju.stage.draw_order{} lists sprites back to front including layer, group, order, Y and worldPosition. Add camera, width and height to inspect displayPosition after parallax and snapping.", compositionOperation),
	table("stage.arrange", session.Edit, "kaiju.stage.arrange{ids={'A','B','C'},operation='distributeX'} aligns left, right, top, bottom, centerX, centerY or distributes equal gaps with distributeX or distributeY. Returns XY moves by entity ID. Measures authored bounds including children.", compositionOperation),
	table("stage.snap", session.Edit, "kaiju.stage.snap{id='A',targets={'B'},edges=true,tolerance=0.1} snaps once. Enable centers, guidesX/Y, grid={1,1}, rotation step degrees or camera with width and height independently. Returns position, rotation and matched guides.", compositionOperation),
	table("stage.framing", session.Read, "kaiju.stage.framing{camera='Frame',width=640,height=360} measures an orthographic camera in the XY plane, including its projected bounds and rendered position.", compositionOperation),
	table("atlas.preview", session.Read, "kaiju.atlas.preview{path='Content/Panels.atlas',inputs={'Content/UI.sprite','sprite-id#region-id'},pageSize=1024,padding=1,extrusion=1} previews packing. Supply path alone to check a repack. Returns definition, spritePath, texturePath, layout changes and revision.", atlasOperation),
	table("atlas.pack", session.Save, "kaiju.atlas.pack{path=path,revision=preview.revision} publishes the atlas and editable sprite. Repeat the preview options. Review removed region IDs before using confirmRemoved=true. Requires save permission.", atlasOperation),
	table("sprite.preview_import", session.Read, "kaiju.sprite.preview_import{path='Content/Hero.sprite',source='Incoming/Hero.psd'} previews PSD layers, Aseprite JSON with an optional texture, or images={...} of project textures. Supply path alone to check for updates. Returns document, changes, warnings and revision.", artworkOperation),
	table("sprite.apply_import", session.Save, "kaiju.sprite.apply_import{path=path,source=source,revision=preview.revision} saves the reviewed import. Pass the same source, texture or images options as sprite.preview_import. Requires save permission.", artworkOperation),
	table("sprite.sample", session.Read, "kaiju.sprite.sample{id=asset,clip='walk',time=0.5} returns frame, region, event, attachments, duration and completion at elapsed seconds.", spriteOperation),
	table("sprite.rig", session.Read, "kaiju.sprite.rig{id=asset,options={clip='wave',time=0.5,parameters={smile=1}}} returns deformed meshes, bones and attachments in pixels. Pass rig to preview unsaved changes. Optional mesh={id='body',region=regionID,columns=4,rows=4,autoWeight=true} returns an edited rig to save. Use layer or region, zero-based paint vertex, bone ID and weight. Options also accept pose, blendClip, blend, additiveClip and additive.", spriteOperation),
	table("sprite.terrain", session.Read, "kaiju.sprite.terrain{id=asset,terrain='grass',neighbors={N='same',E='water'},x=1,y=2,seed=9} previews a tile, matching candidates or a missing-rule message. Unspecified neighbors are empty.", spriteOperation),
	table("sprite.open", session.Read, "kaiju.sprite.open{id='Content/Hero.sprite'} returns the saved document, texture size and revision.", spriteOperation),
	table("sprite.preview", session.Read, "kaiju.sprite.preview{id=asset,slice={mode='grid',cell={32,32}}} previews single, rect, grid or alpha slices, removed IDs and conflicts. Use texture and path instead of id to start a new document.", spriteOperation),
	table("sprite.save", session.Save, "kaiju.sprite.save{texture='Content/Hero.png',path='Content/Hero.sprite',pixelsPerUnit=32,slice={mode='grid',cell={32,32}}} creates a sprite. To edit pass id and revision with slice, regions (including optional borders), layers, variations, clips, rig, tileShapes or tiles. Use clearRig=true with confirmRemoved=true to remove a rig. Review removals with sprite.preview and supply confirmRemoved=true. Optional duplicate, prefix and start.", spriteOperation),
	table("project.validate", session.Read, "kaiju.project.validate() checks all project materials, sources, Stage assignments, component schemas and references. Uses the active Stage snapshot. Inspect valid, issues and sourceRoundTrips.", func(b *batch, _ string, _ Args) (any, error) {
		return b.doc.ValidateProject(b.ctx)
	}),
	table("sdk.search", session.Read, "kaiju.sdk.search{query='dynamic mesh',limit=10} ranks exported Go declarations by symbol, import path, signature and Go documentation in the project's active SDK. Use a returned symbol with sdk.describe.", sdkLookup),
	table("sdk.describe", session.Read, "kaiju.sdk.describe{symbol='rendering.MeshCache.DynamicMesh'} returns the game SDK signature, Go comment including documented examples, members and module-relative source location. Qualify ambiguous names with the import path.", sdkLookup),
	table("stage.bounds", session.Read, "kaiju.stage.bounds{id='Arch'} measures world-space min, max, center and size for layout review. Includes child meshes unless descendants=false. Use the center as capture lookAt.", func(b *batch, _ string, a Args) (any, error) {
		return b.doc.StageBounds(a)
	}),
	table("stage.plan_collision", session.Read, "kaiju.stage.plan_collision{id='Counter'} previews local mesh bounds as a box collider. Returns components, existing and locked. Optional padding per side, descendants (default true for empty nodes).", collisionBounds),
	table("stage.generate_collision", session.Edit, "kaiju.stage.generate_collision{id='Counter'} fits a rigidbody box. Same options as stage.plan_collision. Use replace=true to refit an existing shape.", collisionBounds),
	table("stage.references", session.Read, "kaiju.stage.references{} reports roles, target IDs and issues. Create with s:create('reference',{fields={Role='Player',Target=e.id}}). Many=true for lists. Optional Component and Trigger constraints.", inspectReferences),

	table("input.controls", session.Read, "kaiju.input.controls() lists keyboard keys, gamepad buttons, axes and device count.", inputActions),
	table("input.current", session.Read, "kaiju.input.current() returns saved project actions, path and revision. New projects start with no actions. Rebuild after changing the embedded map.", inputActions),
	table("input.validate", session.Read, "kaiju.input.validate{actions=kaiju.input.current().actions} returns valid and optional error. Bind key, button or axis with optional scale, gamepad device and axis deadzone. Action repeatDelay and repeatInterval use seconds.", inputActions),
	table("input.save", session.Save, "kaiju.input.save{revision=current.revision,actions=current.actions} replaces the project input map on commit. Use input.current and input.validate first. Read action.revision after save.", inputActions),

	table("assets.plan_import", session.Read, "kaiju.assets.plan_import{source='Imports/box.obj',path='Content/Models/box.obj'} checks project sources and destination without writing. Add metadata=true for GLB/glTF kaiju.* extras, roles and component counts.", importAsset),
	table("assets.import", session.Save, "kaiju.assets.import{source='Imports/box.obj',path='Content/Models/box.obj',revision=plan.revision} queues import. metadata=true validates Blender extras. Read action.id after commit.", importAsset),
	table("assets.plan_reimport", session.Read, "kaiju.assets.plan_reimport{id=model,source='Imports/Bank.glb'} previews changes and Stage instances. Optional remap={newkey='oldkey'}, material=sharedID. Omit source to reuse saved export. metadata=true reviews extras for future placements.", modelReimport),
	table("assets.reimport", session.Save, "kaiju.assets.reimport{id=model,source='Imports/Bank.glb',revision=plan.revision} replaces only the reviewed GLB/glTF source. Repeat all options from plan_reimport.", modelReimport),
	table("assets.place_model", session.Edit, "kaiju.assets.place_model{id=model,name='Bank',position=vec3(),material=sharedID} creates editable Stage entities from an imported hierarchy, including GLBs generated by KaijuMeshSet.Serialize. Optional linked=true shares identical primitives. metadata=true maps kaiju.role, kaiju.many and kaiju.collision.autoBounds. Returns root and instance IDs.", placeModel),
	table("assets.set_texture_filter", session.Save, "kaiju.assets.set_texture_filter{id=asset.id,mode='Nearest'} saves Linear, Nearest or Inherit for a texture file. assets.get reports filterMode, inheritedFilter and filter.", setTextureFilter),

	table("animation.sequence", session.Read, "kaiju.animation.sequence{id=owner} returns a sequence document with reusable clips and typed tracks.", animate),
	table("animation.save_sequence", session.Edit, "kaiju.animation.save_sequence{id=owner,document={root='shot',autoplay=true,clips={{id='shot',name='Shot',duration=1,speed=1,mode='once',tracks={{target=actor.id,property='sprite.opacity',keys={{time=0,value=0},{time=1,value=1}}}}}}}} creates or replaces the Stage binding. Targets use stable entity IDs. Omit target for self.", animate),
	table("animation.sample_sequence", session.Read, "kaiju.animation.sample_sequence{id=owner,time=0.5} returns sampled properties without dispatching audio or events.", animate),
	table("animation.remove_sequence", session.Edit, "kaiju.animation.remove_sequence{id=owner} removes the sequence and preserves transform timelines.", animate),
	table("animation.list", session.Read, "kaiju.animation.list{query='Player',limit=10} lists transform timelines.", animate),
	table("animation.get", session.Read, "kaiju.animation.get{id=e.id} returns the entity timeline.", animate),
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
	if b.schemas == nil {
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
	// Project reads and effect edits don't need to clone the Stage.
	if strings.HasPrefix(name, "sdk.") {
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
		if m.Effect == session.Edit && b.doc.Bindings == nil && authoring.NeedsComponentBindings(a) {
			if err := b.loadSchemas(); err != nil {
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
