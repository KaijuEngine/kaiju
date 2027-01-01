/******************************************************************************/
/* stage_spawner.go                                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"log/slog"
	"strings"
	"weak"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/engine_entity_data/engine_entity_data_effect"
	"kaijuengine.com/engine_entity_data/engine_entity_data_light"
	materialData "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/engine_entity_data/engine_entity_data_motion"
	skinData "kaijuengine.com/engine_entity_data/engine_entity_data_skin_animation"
	"kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/framework"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

func (w *StageWorkspace) attachEntityData(e *editor_stage_manager.StageEntity, g codegen.GeneratedType) *entity_data_binding.EntityDataEntry {
	defer tracing.NewRegion("StageWorkspace.attachEntityData").End()
	m := w.stageView.Manager()
	de := m.AttachEntityData(e, g)
	if g.RegisterKey == skinData.BindingKey() && e.StageData.Mesh != nil {
		de.SetFieldByName("MeshId", content_id.Mesh(e.StageData.Description.Mesh))
		if targets := e.StageData.Mesh.MorphTargets(); len(targets) > 0 {
			de.SetFieldByName("MorphWeights", framework.MorphDefaults(targets))
		}
	}
	data_binding_renderer.Attached(de, weak.Make(w.Host), m, e)
	return de
}

func (w *StageWorkspace) CreateNewCamera() (*editor_stage_manager.StageEntity, bool) {
	defer tracing.NewRegion("StageWorkspace.CreateNewCamera").End()
	cam, ok := w.createDataBoundEntity("Camera", engine_entity_data_camera.BindingKey())
	if ok {
		shouldMakePrimary := true
		for _, e := range w.stageView.Manager().List() {
			if e == cam {
				continue
			}
			if len(e.DataBindingsByKey(engine_entity_data_camera.BindingKey())) > 0 {
				shouldMakePrimary = false
				break
			}
		}
		db := cam.DataBindingsByKey(engine_entity_data_camera.BindingKey())
		if shouldMakePrimary && len(db) > 0 {
			db[0].SetFieldByName("IsMainCamera", true)
		}
	}
	return cam, ok
}

func (w *StageWorkspace) CreateNewEntity() (*editor_stage_manager.StageEntity, bool) {
	defer tracing.NewRegion("StageWorkspace.CreateNewCamera").End()
	e := w.stageView.Manager().AddEntity("Entity", w.stageView.LookAtPoint())
	return e, true
}

func (w *StageWorkspace) CreateNewLight() (*editor_stage_manager.StageEntity, bool) {
	defer tracing.NewRegion("StageWorkspace.CreateNewLight").End()
	return w.createDataBoundEntity("Light", engine_entity_data_light.BindingKey())
}

func (w *StageWorkspace) CreatePrimitive(primitive rendering.PrimitiveMesh) (*editor_stage_manager.StageEntity, bool) {
	defer tracing.NewRegion("StageWorkspace.CreatePrimitive").End()
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	mesh := rendering.NewMeshPrimitive(w.Host.MeshCache(), primitive)
	if mesh == nil {
		slog.Error("failed to create the primitive mesh", "primitive", primitive)
		return nil, false
	}
	mat, err := w.Host.MaterialCache().Material(assets.MaterialDefinitionPBROpaque)
	if err != nil {
		slog.Error("failed to load the primitive material", "error", err)
		return nil, false
	}
	mat = mat.CreateInstance(mat.Textures)
	verts, indexes, ok := rendering.BuiltInMeshData(mesh.Key())
	if !ok {
		slog.Error("failed to find the primitive mesh data", "mesh", mesh.Key())
		return nil, false
	}
	man := w.stageView.Manager()
	e := man.AddEntity(primitiveName(primitive), matrix.Vec3Zero())
	e.StageData.Mesh = mesh
	e.StageData.SnapVertices = editor_stage_manager.SnapVerticesFromMesh(verts)
	e.StageData.Description.Mesh = mesh.Key()
	e.StageData.Description.Material = mat.Id
	e.StageData.ShaderData = shader_data_registry.CreateForShader(mat.Shader)
	km := kaiju_mesh.KaijuMesh{Verts: verts, Indexes: indexes}
	e.StageData.Bvh = km.GenerateBVH(w.Host.Threads(), &e.Transform, e)
	e.Transform.SetPosition(w.stageView.LookAtPoint())
	man.AddBVH(e)
	man.RefitBVH(e)
	w.Host.RunOnMainThread(func() {
		w.Host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			for _, tex := range mat.Textures {
				tex.DelayedCreate(device)
			}
		})
		draw := rendering.Drawing{
			Material:   mat,
			Mesh:       e.StageData.Mesh,
			ShaderData: e.StageData.ShaderData,
			Transform:  &e.Transform,
			ViewCuller: &w.Host.Cameras.Primary,
		}
		w.Host.Drawings.AddDrawing(draw)
		man.AddPickingDrawing(e)
	})
	man.ClearSelection()
	man.SelectEntity(e)
	return e, true
}

func primitiveName(primitive rendering.PrimitiveMesh) string {
	switch primitive {
	case rendering.PrimitiveMeshSphere:
		return "Sphere"
	case rendering.PrimitiveMeshTexturableCube:
		return "Cube"
	case rendering.PrimitiveMeshCapsule:
		return "Capsule"
	case rendering.PrimitiveMeshPlane:
		return "Plane"
	case rendering.PrimitiveMeshCylinder:
		return "Cylinder"
	case rendering.PrimitiveMeshCone:
		return "Cone"
	case rendering.PrimitiveMeshArrow:
		return "Arrow"
	default:
		return "Primitive"
	}
}

func (w *StageWorkspace) createDataBoundEntity(name, bindKey string) (*editor_stage_manager.StageEntity, bool) {
	return w.createDataBoundEntityAt(name, bindKey, w.stageView.LookAtPoint())
}

func (w *StageWorkspace) createDataBoundEntityAt(name, bindKey string, point matrix.Vec3) (*editor_stage_manager.StageEntity, bool) {
	defer tracing.NewRegion("StageWorkspace.createDataBoundEntity").End()
	g, ok := w.ed.Project().EntityDataBinding(bindKey)
	if !ok {
		slog.Error("failed to locate the entity binding data", "key", bindKey)
		return nil, false
	}
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	man := w.stageView.Manager()
	e := man.AddEntity(name, point)
	w.attachEntityData(e, g)
	man.ClearSelection()
	man.SelectEntity(e)
	return e, true
}

// DropImportedSVG uses the OS drop point in client coordinates. The window's
// last mouse sample can still refer to a different pane after a native drag.
func (w *StageWorkspace) DropImportedSVG(cc *content_database.CachedContent, x, y int) {
	if !w.isOpen || w.IsBlurred || w.UiMan.IsUpdateDisabled() || w.live.state != "" ||
		w.stageView == nil || w.stageView.IsManipulatingGizmo() || w.ed == nil {
		return
	}
	width, height, ok := stageWorkspaceWindowSize(w)
	if !ok {
		return
	}
	for _, kind := range editor_stage_view.StageViewportKinds() {
		b := w.stageViewport.viewportBounds(kind)
		if float32(x) < b.left || float32(x) >= b.left+b.width ||
			float32(y) < b.top || float32(y) >= b.top+b.height {
			continue
		}
		w.stageView.FocusViewportKind(kind)
		if w.stageView.Camera().Camera() == nil {
			return
		}
		mouse := hid.NewMouse()
		mouse.SetPosition(float32(x), float32(y), width, height)
		w.spawnContentAtMouse(cc, &mouse)
		return
	}
}

func (w *StageWorkspace) spawnContentAtMouse(cc *content_database.CachedContent, m *hid.Mouse) {
	defer tracing.NewRegion("StageWorkspace.spawnContent").End()
	hit, e := w.contentDropTarget(m)
	cat, ok := content_database.CategoryFromTypeName(cc.Config.Type)
	if !ok {
		slog.Error("failed to find the content category for type",
			"id", cc.Id(), "type", cc.Config.Type)
		return
	}
	switch cat.(type) {
	case content_database.Texture, content_database.SVG:
		w.spawnTexture(cc, hit)
	case content_database.Mesh:
		w.spawnMesh(cc, hit)
	case content_database.Terrain:
		if _, err := editor_workspace.DropMeshTerrain(w.ed, cc, hit); err != nil {
			slog.Error(w.messages().Label("editor.stage.ui.terrain", "Could not place terrain"), "id", cc.Id(), "error", err)
		}
	case content_database.Template:
		w.spawnTemplate(cc, hit)
	case content_database.Material:
		if e != nil {
			w.attachMaterial(cc, e)
		}
	case content_database.Effect:
		w.spawnBoundAsset(cc, hit, engine_entity_data_effect.BindingKey())
	case content_database.Motion:
		w.spawnBoundAsset(cc, hit, engine_entity_data_motion.BindingKey())
	case content_database.RVT:
		w.spawnBoundAsset(cc, hit, materialData.RVTVolumeKey())
	case content_database.Sound, content_database.Music:
		w.spawnAudio(cc, hit)
	default:
		slog.Error("dropping this type of content into the stage is not supported",
			"id", cc.Id(), "type", cc.Config.Type)
	}
}

func (w *StageWorkspace) contentDropTarget(m *hid.Mouse) (matrix.Vec3, *editor_stage_manager.StageEntity) {
	camera := w.stageView.Camera()
	cam := camera.Camera()
	return contentDropTarget(w.stageView.Manager(), camera.RayCast(m), w.stageView.ViewportGridPlane(), matrix.Float(cam.NearPlane()), matrix.Float(cam.FarPlane()))
}

func contentDropTarget(man *editor_stage_manager.StageManager, ray geometry.Ray, grid rendering.GridPlane, near, far matrix.Float) (matrix.Vec3, *editor_stage_manager.StageEntity) {
	// Start beyond the camera so neither enclosing geometry nor a grid
	// passing through the eye places the asset at the ray origin.
	clipped := ray
	near = max(near, 0)
	clipped.Origin = ray.Point(near)
	if hit, e := transform_tools.RaycastStageSurface(man, clipped, far-near); e != nil {
		return hit, e
	}
	normal := matrix.Vec3Up()
	switch grid {
	case rendering.GridXY:
		normal = matrix.Vec3Forward()
	case rendering.GridYZ:
		normal = matrix.Vec3Right()
	}
	if hit, ok := clipped.PlaneHit(matrix.Vec3Zero(), normal); ok && hit.SquareDistance(ray.Origin) <= far*far {
		return hit, nil
	}
	return ray.Point(maxContentDropDistance), nil
}

func (w *StageWorkspace) spawnTemplate(cc *content_database.CachedContent, hit matrix.Vec3) {
	man := w.stageView.Manager()
	e, err := man.SpawnTemplate(w.Host, w.ed.Project(), cc, hit)
	if err != nil {
		slog.Error("failed to spawn the template", "error", err)
		return
	}
	var attachData func(target *editor_stage_manager.StageEntity)
	attachData = func(target *editor_stage_manager.StageEntity) {
		for _, b := range target.DataBindings() {
			data_binding_renderer.Attached(b, weak.Make(w.Host), man, target)
		}
		for i := range target.Children {
			attachData(editor_stage_manager.EntityToStageEntity(target.Children[i]))
		}
	}
	attachData(e)
	// SpawnTemplate selects the root before its binding renderers exist.
	if man.IsSelected(e) {
		data_binding_renderer.Show(weak.Make(w.Host), e)
	}
}

func (w *StageWorkspace) spawnContentAtPosition(cc *content_database.CachedContent, point matrix.Vec3) {
	defer tracing.NewRegion("StageWorkspace.spawnContentAtPosition").End()
	cat, ok := content_database.CategoryFromTypeName(cc.Config.Type)
	if !ok {
		slog.Error("failed to find the content category for type",
			"id", cc.Id(), "type", cc.Config.Type)
		return
	}
	switch cat.(type) {
	case content_database.Texture, content_database.SVG:
		w.spawnTexture(cc, point)
	case content_database.Mesh:
		w.spawnMesh(cc, point)
	case content_database.Template:
		w.spawnTemplate(cc, point)
	case content_database.Stage:
		w.OpenStage(cc.Id())
	case content_database.Terrain:
		w.openTerrain(cc.Id())
	case content_database.Kui:
		w.ed.Events().OnRequestOpenUI.Execute(cc.Id())
	case content_database.Effect:
		w.spawnBoundAsset(cc, point, engine_entity_data_effect.BindingKey())
	case content_database.Motion:
		w.spawnBoundAsset(cc, point, engine_entity_data_motion.BindingKey())
	case content_database.RVT:
		w.spawnBoundAsset(cc, point, materialData.RVTVolumeKey())
	case content_database.Sound, content_database.Music:
		w.spawnAudio(cc, point)
	default:
		slog.Error("double clicking this type of content is not supported",
			"id", cc.Id(), "type", cc.Config.Type)
	}
}

func (w *StageWorkspace) OpenStage(id string) {
	w.requestOpenStage(id, "")
}

// OpenStageReference preserves live edits when navigating within the loaded Stage.
func (w *StageWorkspace) OpenStageReference(id, entity string) {
	if w.stageView.Manager().StageId() == id {
		w.selectReference(entity)
		return
	}
	w.requestOpenStage(id, entity)
}

func (w *StageWorkspace) selectReference(id string) {
	if id == "" {
		return
	}
	man := w.stageView.Manager()
	if e, ok := man.EntityById(id); !ok || e.IsLocked() {
		slog.Warn("Referenced entity missing or locked", "entity", id)
		return
	}
	man.SelectEntityById(id)
}

func (w *StageWorkspace) requestOpenStage(id, entity string) {
	w.StopAudioPreview()
	if w.ed.History().HasPendingChanges() {
		w.ed.BlurInterface()
		confirm_prompt.Show(w.Host, confirm_prompt.Config{
			Title:       w.messages().Label("editor.discard", "Discard changes"),
			Description: w.messages().Label("editor.stage.discardPrompt", "You have unsaved changes to your stage, would you like to discard them and load the selected stage?"),
			ConfirmText: w.messages().Label("editor.yes", "Yes"),
			CancelText:  w.messages().Label("editor.no", "No"),
			OnConfirm: func() {
				w.ed.FocusInterface()
				w.loadStage(id, entity)
			},
			OnCancel: func() { w.ed.FocusInterface() },
		})
	} else {
		w.loadStage(id, entity)
	}
}

// RetryStageRestore is only used while the initial scene is read-only.
// A partial import can have generated history, but no developer edits.
func (w *StageWorkspace) RetryStageRestore(load *editor_stage_manager.BindingLoad) {
	if !load.Active() || load.ImportError() == nil {
		return
	}
	w.ed.History().Clear()
	w.loadStage(w.ed.Project().Settings.EditorSettings.LatestOpenStage, "")
}

func (w *StageWorkspace) loadStage(id, entity string) {
	defer tracing.NewRegion("StageWorkspace.loadStage").End()
	w.stageView.StopInteractiveTool()
	man := w.stageView.Manager()
	if err := man.LoadStage(id, w.Host, w.ed.Cache(), w.ed.Project()); err != nil {
		slog.Error("failed to load the stage", "id", id, "error", err)
		return
	}
	if man.CheckStageReady() == nil {
		for _, e := range man.List() {
			for _, b := range e.DataBindings() {
				data_binding_renderer.Attached(b, weak.Make(w.Host), man, e)
			}
		}
	}
	w.ed.History().Clear()
	w.ed.Project().Settings.EditorSettings.LatestOpenStage = id
	w.ed.Project().Settings.Save(w.ed.ProjectFileSystem())
	w.selectReference(entity)
}

func (w *StageWorkspace) spawnSprite(cc *content_database.CachedContent, spriteKey, clipName string, point matrix.Vec3) {
	defer tracing.NewRegion("StageWorkspace.spawnSprite").End()
	name := cc.Config.Name
	if clipName != "" {
		name = clipName
	} else if spriteKey != "" {
		name = spriteKey
		if cc.Config.Texture != nil {
			if sp, ok := cc.Config.Texture.SpriteByKey(spriteKey); ok && sp.Name != "" {
				name = sp.Name
			}
		}
	}
	e, ok := w.createDataBoundEntityAt(name, engine_entity_data_sprite.BindingKey(), point)
	if !ok {
		return
	}
	binds := e.DataBindingsByKey(engine_entity_data_sprite.BindingKey())
	if len(binds) == 0 {
		return
	}
	b := binds[0]
	b.SetFieldByName("TextureId", content_id.Texture(cc.Id()))
	if spriteKey != "" {
		b.SetFieldByName("SpriteKey", spriteKey)
	}
	if clipName != "" {
		b.SetFieldByName("ClipName", clipName)
	}
	if cc.Config.Texture != nil && cc.Config.Texture.EffectiveNineSlice(spriteKey).HasBorders() {
		b.SetFieldByName("NineSlice", true)
	}
	b.SetFieldByName("AutoPlay", true)
	b.SetFieldByName("Color", matrix.ColorWhite())
	data_binding_renderer.Updated(b, weak.Make(w.Host), e)
}

func (w *StageWorkspace) spawnTexture(cc *content_database.CachedContent, point matrix.Vec3) {
	defer tracing.NewRegion("StageWorkspace.spawnTexture").End()
	if err := cc.ImportError(); err != nil {
		slog.Error("cannot place invalid texture", "path", cc.Path, "error", err)
		return
	}
	if cc.Config.Texture != nil && (cc.Config.Texture.IsSprite || cc.Config.Texture.NineSlice.HasBorders()) {
		w.spawnSprite(cc, "", "", point)
		return
	}
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	is3D := w.stageView.IsView3D()
	isSVG := cc.Config.Type == (content_database.SVG{}).TypeName()
	// The opaque passes discard partial coverage at antialiased edges.
	materialID := assets.MaterialDefinitionUnlit
	switch {
	case is3D && isSVG:
		materialID = assets.MaterialDefinitionBasicTransparent
	case is3D:
		materialID = assets.MaterialDefinitionBasic
	case isSVG:
		materialID = assets.MaterialDefinitionUnlitTransparent
	}
	mat, err := w.Host.MaterialCache().Material(materialID)
	if err != nil {
		slog.Error("failed to find the texture material", "material", materialID, "error", err)
		return
	}
	// Use the same asset identity as saved stages so a reimport refreshes
	// newly dropped entities too, including textures generated from SVG.
	tex, err := w.Host.TextureCache().Texture(cc.Id(), textures.TextureFilterLinear)
	if err != nil {
		slog.Error("failed to create the texture resource", "id", cc.Id(), "error", err)
		return
	}
	mat = mat.CreateInstance([]*rendering.Texture{tex})
	man := w.stageView.Manager()
	e := man.AddEntity(cc.Config.Name, matrix.Vec3Zero())
	var km kaiju_mesh.KaijuMesh
	if is3D {
		e.StageData.Mesh = rendering.NewMeshPlane(w.Host.MeshCache())
		km.Verts, km.Indexes = rendering.MeshPlaneData()
	} else {
		e.StageData.Mesh = rendering.NewMeshQuad(w.Host.MeshCache())
		km.Verts, km.Indexes = rendering.MeshQuadData()
	}
	e.StageData.Description.Mesh = e.StageData.Mesh.Key()
	e.StageData.SnapVertices = editor_stage_manager.SnapVerticesFromMesh(km.Verts)
	e.StageData.Description.Material = mat.Id
	e.StageData.Bvh = km.GenerateBVH(w.Host.Threads(), &e.Transform, e)
	// Set the position after generating the BVH
	e.Transform.SetPosition(point)
	if (!is3D || isSVG) && tex.Width > 0 && tex.Height > 0 {
		short := matrix.Float(min(tex.Width, tex.Height))
		width, height := matrix.Float(tex.Width)/short, matrix.Float(tex.Height)/short
		if is3D {
			e.Transform.SetScale(matrix.NewVec3(width, 1, height))
		} else {
			e.Transform.SetScale(matrix.NewVec3(width, height, 1))
		}
	}
	man.AddBVH(e)
	e.StageData.Description.Textures = []string{cc.Id()}
	if is3D {
		e.StageData.ShaderData = &shader_data_registry.ShaderDataStandard{
			ShaderDataBase: rendering.NewShaderDataBase(),
			Color:          matrix.ColorWhite(),
		}
	} else {
		e.StageData.ShaderData = &shader_data_registry.ShaderDataUnlit{
			ShaderDataBase: rendering.NewShaderDataBase(),
			Color:          matrix.ColorWhite(),
			UVs:            matrix.Vec4{0, 0, 1, 1},
		}
	}
	w.Host.RunOnMainThread(func() {
		w.Host.RunOnRenderThread(func(device *rendering.GPUDevice) {
			tex.DelayedCreate(device)
		})
		draw := rendering.Drawing{
			Material:   mat,
			Mesh:       e.StageData.Mesh,
			ShaderData: e.StageData.ShaderData,
			Transform:  &e.Transform,
			ViewCuller: &w.Host.Cameras.Primary,
		}
		w.Host.Drawings.AddDrawing(draw)
		w.stageView.Manager().AddPickingDrawing(e)
	})
	w.stageView.Manager().ClearSelection()
	w.stageView.Manager().SelectEntity(e)
}

func (w *StageWorkspace) spawnMesh(cc *content_database.CachedContent, point matrix.Vec3) {
	defer tracing.NewRegion("StageWorkspace.spawnMesh").End()
	set, _, ok := w.readMeshSet(cc)
	if !ok {
		return
	}
	for i := range set.Meshes {
		if set.Meshes[i].Node.Instances != nil {
			w.placeHierarchyAt(*cc, false, nil, point)
			return
		}
	}
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	man := w.stageView.Manager()
	if len(set.Meshes) > 1 {
		parent := man.AddEntity(cc.Config.Name, point)
		for i := range set.Meshes {
			mesh := &set.Meshes[i]
			ref := kaiju_mesh.MeshRefString(cc.Id(), mesh.Key)
			name := meshStageName(mesh.Name, mesh.Key)
			matId := meshSubmeshMaterial(cc, mesh.Key)
			child := w.spawnMeshEntity(name, ref, matId, *mesh, matrix.Vec3Zero(), parent, false)
			if child == nil {
				continue
			}
		}
		man.ClearSelection()
		man.SelectEntity(parent)
		return
	}
	if len(set.Meshes) == 0 {
		slog.Error("mesh content did not contain any meshes", "id", cc.Id())
		return
	}
	mesh := &set.Meshes[0]
	matId := meshSubmeshMaterial(cc, mesh.Key)
	w.spawnMeshEntity(cc.Config.Name, cc.Id(), matId, *mesh, point, nil, false)
}

func (w *StageWorkspace) spawnSubmesh(cc *content_database.CachedContent, key string, point matrix.Vec3) {
	defer tracing.NewRegion("StageWorkspace.spawnSubmesh").End()
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	set, _, ok := w.readMeshSet(cc)
	if !ok {
		return
	}
	km, ok := set.MeshByKey(key)
	if !ok {
		slog.Error("failed to find submesh in mesh content", "id", cc.Id(), "key", key)
		return
	}
	ref := kaiju_mesh.MeshRefString(cc.Id(), key)
	w.spawnMeshEntity(meshStageName(km.Name, km.Key), ref, meshSubmeshMaterial(cc, key), km, point, nil, false)
}

func (w *StageWorkspace) readMeshSet(cc *content_database.CachedContent) (kaiju_mesh.KaijuMeshSet, string, bool) {
	path := cc.ContentPath()
	data, err := w.ed.ProjectFileSystem().ReadFile(path)
	if err != nil {
		slog.Error("error reading the mesh file", "path", path)
		return kaiju_mesh.KaijuMeshSet{}, path, false
	}
	set, err := kaiju_mesh.DeserializeSet(data)
	if err != nil {
		slog.Error("failed to deserialize the mesh set", "id", cc.Id(), "error", err)
		return kaiju_mesh.KaijuMeshSet{}, path, false
	}
	return set, path, true
}

func (w *StageWorkspace) spawnMeshEntity(name, meshRef, materialId string, km kaiju_mesh.KaijuMesh, point matrix.Vec3, parent *editor_stage_manager.StageEntity, sourceLocalTransform bool) *editor_stage_manager.StageEntity {
	defer tracing.NewRegion("StageWorkspace.spawnMeshEntity").End()
	mat, err := w.Host.MaterialCache().Material(materialId)
	if err != nil {
		slog.Error("failed to find the mesh material", "id", materialId, "error", err)
		return nil
	}
	if len(mat.Textures) == 0 {
		tex, err := w.Host.TextureCache().Texture(assets.TextureSquare,
			textures.TextureFilterLinear)
		if err != nil {
			slog.Error("failed to create the default texture", "error", err)
			return nil
		}
		mat = mat.CreateInstance([]*rendering.Texture{tex})
	} else {
		mat = mat.CreateInstance(mat.Textures)
	}
	instance := shader_data_registry.CreateForShader(mat.Shader)
	if instance == nil {
		return nil
	}
	man := w.stageView.Manager()
	e := man.AddEntity(name, matrix.Vec3Zero())
	if parent != nil {
		man.SetEntityParent(e, parent)
		if sourceLocalTransform {
			e.Transform.SetLocalPosition(km.Node.Position)
			e.Transform.SetRotation(km.Node.Rotation)
			scale := km.Node.Scale
			if scale == matrix.Vec3Zero() {
				scale = matrix.Vec3One()
			}
			e.Transform.SetScale(scale)
		} else {
			e.Transform.SetLocalPosition(matrix.Vec3Zero())
			e.Transform.SetRotation(matrix.Vec3Zero())
			e.Transform.SetScale(matrix.Vec3One())
		}
	} else {
		e.Transform.SetPosition(point)
	}
	e.StageData.Mesh = w.Host.MeshCache().Instantiate(km.CachedMesh(w.Host.MeshCache(), meshRef), instance.SkinningHeader(), &e.Transform, w.Host.WorkGroup())
	e.StageData.SnapVertices = editor_stage_manager.SnapVerticesFromMesh(km.Verts)
	e.StageData.Description.Mesh = meshRef
	e.StageData.Description.Material = mat.Id
	e.StageData.Bvh = km.GenerateBVH(w.Host.Threads(), &e.Transform, e)
	man.AddBVH(e)
	man.RefitBVH(e)
	e.StageData.ShaderData = instance
	draw := rendering.Drawing{
		Material:   e.StageMaterial(mat),
		Mesh:       e.StageData.Mesh,
		ShaderData: e.StageData.ShaderData,
		Transform:  &e.Transform,
		ViewCuller: &w.Host.Cameras.Primary,
	}
	w.Host.Drawings.AddDrawing(draw)
	man.AddPickingDrawing(e)
	w.setInitialSkinnedPose(e)
	if parent == nil {
		man.ClearSelection()
		man.SelectEntity(e)
	}
	return e
}

func meshSubmeshMaterial(cc *content_database.CachedContent, key string) string {
	if cc.Config.Mesh != nil {
		var first string
		for i := range cc.Config.Mesh.Submeshes {
			submesh := &cc.Config.Mesh.Submeshes[i]
			if submesh.Missing || submesh.Material == "" {
				continue
			}
			if first == "" {
				first = submesh.Material
			}
			if submesh.Key == key && submesh.Material != "" {
				return submesh.Material
			}
		}
		if key == "" && first != "" {
			return first
		}
	}
	return assets.MaterialDefinitionBasic
}

func (w *StageWorkspace) meshDefaultMaterial(meshId string) (string, bool) {
	ref := kaiju_mesh.ParseMeshRef(meshId)
	if ref.Asset == "" {
		return assets.MaterialDefinitionBasic, true
	}
	cc, err := w.ed.Cache().Read(ref.Asset)
	if err != nil || cc.Config.Type != (content_database.Mesh{}).TypeName() {
		return assets.MaterialDefinitionBasic, true
	}
	return meshSubmeshMaterial(&cc, ref.Key), true
}

func shouldAutoApplyMeshMaterial(materialId string) bool {
	return materialId == "" || materialId == assets.MaterialDefinitionBasic
}

func cloneTextureIDs(ids []string) []string {
	if ids == nil {
		return nil
	}
	return append([]string(nil), ids...)
}

func meshStageName(name, key string) string {
	if strings.TrimSpace(name) != "" {
		parts := strings.Split(name, "/")
		return parts[len(parts)-1]
	}
	if strings.TrimSpace(key) != "" {
		return key
	}
	return "Mesh"
}

func (w *StageWorkspace) setEntityMesh(e *editor_stage_manager.StageEntity, meshId string) bool {
	defer tracing.NewRegion("StageWorkspace.setEntityMesh").End()
	if e == nil || meshId == "" {
		return false
	}
	km, mesh, ok := w.meshById(meshId)
	if !ok {
		return false
	}
	oldMaterial := e.StageData.Description.Material
	oldTextures := e.StageData.Description.Textures
	if shouldAutoApplyMeshMaterial(oldMaterial) {
		if matId, ok := w.meshDefaultMaterial(meshId); ok && matId != "" {
			e.StageData.Description.Material = matId
			if matId != assets.MaterialDefinitionBasic {
				e.StageData.Description.Textures = nil
			}
		}
	}
	mat, ok := w.materialForEntity(e)
	if !ok {
		e.StageData.Description.Material, e.StageData.Description.Textures = oldMaterial, oldTextures
		return false
	}
	if e.StageData.Description.Material == "" {
		e.StageData.Description.Material = mat.Id
	}
	oldShaderData := e.StageData.ShaderData
	var newShaderData rendering.DrawInstance
	if oldMaterial == e.StageData.Description.Material {
		newShaderData = rendering.ReflectDuplicateDrawInstance(oldShaderData)
	}
	if newShaderData == nil {
		newShaderData = shader_data_registry.CreateForShader(mat.Shader)
		if newShaderData == nil {
			e.StageData.Description.Material, e.StageData.Description.Textures = oldMaterial, oldTextures
			return false
		}
	} else {
		newShaderData.Base().CancelDestroy()
	}
	if oldShaderData != nil {
		oldShaderData.Destroy()
	}
	man := w.stageView.Manager()
	man.RemoveEntityBVH(e)
	man.ClearPickingDrawing(e)
	e.StageData.Mesh = w.Host.MeshCache().Instantiate(mesh, newShaderData.SkinningHeader(), &e.Transform, w.Host.WorkGroup())
	e.StageData.SnapVertices = editor_stage_manager.SnapVerticesFromMesh(km.Verts)
	e.StageData.Description.Mesh = meshId
	e.StageData.Bvh = km.GenerateBVH(w.Host.Threads(), &e.Transform, e)
	man.AddBVH(e)
	man.RefitBVH(e)
	e.StageData.ShaderData = newShaderData
	man.RefreshSelectionOutline(e)
	if !e.IsActive() {
		e.StageData.ShaderData.Deactivate()
	}
	w.Host.Drawings.AddDrawing(rendering.Drawing{
		Material:   e.StageMaterial(mat),
		Mesh:       e.StageData.Mesh,
		ShaderData: e.StageData.ShaderData,
		Transform:  &e.Transform,
		ViewCuller: &w.Host.Cameras.Primary,
	})
	man.AddPickingDrawing(e)
	w.setInitialSkinnedPose(e)
	return true
}

func (w *StageWorkspace) clearEntityMesh(e *editor_stage_manager.StageEntity) bool {
	defer tracing.NewRegion("StageWorkspace.clearEntityMesh").End()
	if e == nil || e.StageData.Mesh == nil {
		return false
	}
	if e.StageData.ShaderData != nil {
		e.StageData.ShaderData.Destroy()
		e.StageData.ShaderData = nil
	}
	man := w.stageView.Manager()
	man.RemoveEntityBVH(e)
	man.ClearPickingDrawing(e)
	e.StageData.Bvh = nil
	e.StageData.Mesh = nil
	e.StageData.SnapVertices = nil
	e.StageData.Description.Mesh = ""
	e.StageMaterial(nil)
	return true
}

func (w *StageWorkspace) meshById(meshId string) (kaiju_mesh.KaijuMesh, *rendering.Mesh, bool) {
	defer tracing.NewRegion("StageWorkspace.meshById").End()
	km := kaiju_mesh.KaijuMesh{}
	ref := kaiju_mesh.ParseMeshRef(meshId)
	if ref.Key == "" {
		if verts, indexes, builtIn := rendering.BuiltInMeshData(meshId); builtIn {
			km.Verts = verts
			km.Indexes = indexes
		}
	}
	if len(km.Verts) == 0 {
		var err error
		if km, err = kaiju_mesh.ReadMesh(meshId, w.Host); err != nil {
			slog.Error("failed to read the mesh for entity", "id", meshId, "error", err)
			return kaiju_mesh.KaijuMesh{}, nil, false
		}
	}
	mesh := km.CachedMesh(w.Host.MeshCache(), meshId)
	return km, mesh, true
}

func (w *StageWorkspace) materialForEntity(e *editor_stage_manager.StageEntity) (*rendering.Material, bool) {
	defer tracing.NewRegion("StageWorkspace.materialForEntity").End()
	matId := e.StageData.Description.Material
	if matId == "" {
		matId = assets.MaterialDefinitionBasic
	}
	mat, err := w.Host.MaterialCache().Material(matId)
	if err != nil {
		slog.Error("failed to find the entity material", "id", matId, "error", err)
		return nil, false
	}
	texs := make([]*rendering.Texture, 0, len(e.StageData.Description.Textures))
	for slot, texId := range e.StageData.Description.Textures {
		if def, err := mat.VirtualOverride(w.Host.TextureCache(), slot, texId); err != nil {
			slog.Error("loading streaming texture", "error", err)
			return nil, false
		} else if def != nil {
			texs = append(texs, def)
			continue
		}
		tex, err := w.Host.TextureCache().Texture(texId, textures.TextureFilterLinear)
		if err != nil {
			slog.Error("failed to find the entity texture", "id", texId, "error", err)
			continue
		}
		texs = append(texs, tex)
	}
	texs = stages.ResolveTextures(mat, texs)
	if len(texs) == 0 {
		tex, err := w.Host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
		if err != nil {
			slog.Error("failed to create the default texture", "error", err)
			return nil, false
		}
		texs = append(texs, tex)
	}
	return mat.CreateInstance(texs), true
}

func (w *StageWorkspace) setEntityMaterial(e *editor_stage_manager.StageEntity, materialId string, textureIds []string) bool {
	defer tracing.NewRegion("StageWorkspace.setEntityMaterial").End()
	if e == nil {
		return false
	}
	loadMaterialId := materialId
	if loadMaterialId == "" {
		loadMaterialId = assets.MaterialDefinitionBasic
	}
	mat, err := w.Host.MaterialCache().Material(loadMaterialId)
	if err != nil {
		slog.Error("failed to find the entity material", "id", loadMaterialId, "error", err)
		return false
	}
	texs := mat.Textures
	var storeTextureIds []string
	if textureIds != nil {
		texs = make([]*rendering.Texture, 0, len(textureIds))
		for slot, texId := range textureIds {
			if def, err := mat.VirtualOverride(w.Host.TextureCache(), slot, texId); err != nil {
				slog.Error("loading streaming texture", "error", err)
				return false
			} else if def != nil {
				texs = append(texs, def)
				continue
			}
			tex, err := w.Host.TextureCache().Texture(texId, textures.TextureFilterLinear)
			if err != nil {
				slog.Error("failed to find the entity texture", "id", texId, "error", err)
				return false
			}
			texs = append(texs, tex)
		}
		storeTextureIds = cloneTextureIDs(textureIds)
		texs = stages.ResolveTextures(mat, texs)
	}
	if len(texs) == 0 {
		tex, err := w.Host.TextureCache().Texture(assets.TextureSquare, textures.TextureFilterLinear)
		if err != nil {
			slog.Error("failed to create the default texture", "error", err)
			return false
		}
		texs = append(texs, tex)
	}
	mat = mat.CreateInstance(texs)
	var next rendering.DrawInstance
	if e.StageData.Mesh != nil {
		next = editor_stage_manager.NewMaterialDraw(mat.Shader)
		if next == nil {
			return false
		}
	}
	if e.StageData.ShaderData != nil {
		e.StageData.ShaderData.Destroy()
	}
	e.StageData.Description.Material = materialId
	e.StageData.Description.Textures = storeTextureIds
	if e.StageData.Mesh == nil {
		e.StageData.ShaderData = nil
		return true
	}
	e.StageData.ShaderData = next
	w.stageView.Manager().RefreshSelectionOutline(e)
	w.stageView.Manager().ClearPickingDrawing(e)
	if !e.IsActive() {
		e.StageData.ShaderData.Deactivate()
	}
	w.Host.Drawings.AddDrawing(rendering.Drawing{
		Material:   e.StageMaterial(mat),
		Mesh:       e.StageData.Mesh,
		ShaderData: e.StageData.ShaderData,
		Transform:  &e.Transform,
		ViewCuller: &w.Host.Cameras.Primary,
	})
	w.stageView.Manager().AddPickingDrawing(e)
	e.Transform.SetDirty()
	w.setInitialSkinnedPose(e)
	return true
}

func (w *StageWorkspace) spawnBoundAsset(cc *content_database.CachedContent, point matrix.Vec3, bindKey string) {
	defer tracing.NewRegion("StageWorkspace.spawnBoundAsset").End()
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	e, ok := w.createDataBoundEntityAt(cc.Config.Name, bindKey, point)
	if !ok {
		return
	}
	for _, de := range e.DataBindingsByKey(bindKey) {
		if bindKey == materialData.RVTVolumeKey() {
			de.SetFieldByName("Asset", cc.Id())
			defaults := materialData.DefaultRVTVolume()
			de.SetFieldByName("Minimum", defaults.Minimum.Add(point))
			de.SetFieldByName("Maximum", defaults.Maximum.Add(point))
		} else {
			de.SetFieldByName("Id", cc.Id())
		}
		data_binding_renderer.Updated(de, weak.Make(w.Host), e)
	}
	// The entity was selected before its asset ID was assigned.
	if selected := w.detailsUI.selection(); len(selected) == 1 && selected[0] == e {
		w.detailsUI.reload()
	}
}

func (w *StageWorkspace) refreshEffect(id string) {
	data_binding_renderer.ReloadEffects(w.Host, w.stageView.Manager(), content_id.Effect(id))
	if !w.isOpen {
		return
	}
	selected := w.detailsUI.selection()
	if len(selected) != 1 {
		return
	}
	for _, de := range selected[0].DataBindingsByKey(engine_entity_data_effect.BindingKey()) {
		if de.FieldValueByName("Id") == content_id.Effect(id) {
			w.detailsUI.reload()
			return
		}
	}
}

func (w *StageWorkspace) refreshSprite(id string) {
	data_binding_renderer.ReloadSprites(w.Host, w.stageView.Manager(), content_id.Texture(id))
	if !w.isOpen {
		return
	}
	selected := w.detailsUI.selection()
	if len(selected) != 1 {
		return
	}
	for _, de := range selected[0].DataBindingsByKey(engine_entity_data_sprite.BindingKey()) {
		if de.FieldValueByName("TextureId") == content_id.Texture(id) {
			w.detailsUI.reload()
			return
		}
	}
}

func (w *StageWorkspace) attachMaterial(cc *content_database.CachedContent, e *editor_stage_manager.StageEntity) {
	defer tracing.NewRegion("StageWorkspace.attachMaterial").End()
	if e.StageData.ShaderData == nil {
		return
	}
	if e.StageData.PendingMaterialChange {
		slog.Warn("a material is already being compiled to attach to this entity, please wait")
		return
	}
	e.StageData.PendingMaterialChange = true
	previous := e.StageData.ShaderData
	// goroutine
	go func() {
		mat, ok := w.Host.MaterialCache().FindMaterial(cc.Id())
		var err error
		if !ok {
			mat, err = w.Host.MaterialCache().Material(cc.Id())
		}
		// Snapshot the old parameters and swap the draw on the same thread
		// that owns the inspector and undo history.
		w.Host.RunOnMainThread(func() {
			e.StageData.PendingMaterialChange = false
			if err != nil {
				slog.Error("failed to compile the material", "id", cc.Id(), "name", cc.Config.Name, "error", err)
				return
			}
			if e.IsDeleted() || e.StageData.ShaderData != previous || previous.IsDestroyed() {
				return
			}
			e.SetMaterial(mat.CreateInstance(mat.Textures), w.stageView.Manager())
			e.Transform.SetDirty()
			w.setInitialSkinnedPose(e)
			if w.stageView.Manager().IsSelected(e) {
				w.detailsUI.reload()
			}
		})
	}()
}

func (w *StageWorkspace) setInitialSkinnedPose(e *editor_stage_manager.StageEntity) {
	skin := e.StageData.ShaderData.SkinningHeader()
	if skin != nil && !skin.HasBones() && e.StageData.Mesh != nil {
		e.StageData.Mesh.BindCharacter(skin, &e.Transform, w.Host.WorkGroup())
	}
}
