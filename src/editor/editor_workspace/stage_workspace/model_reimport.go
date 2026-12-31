package stage_workspace

import (
	"log/slog"
	"path"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func supportsModelLayout(cc db.CachedContent) bool {
	ext := strings.ToLower(path.Ext(cc.Path))
	return cc.Config.Mesh != nil && !cc.Missing && !cc.Virtual && (ext == ".glb" || ext == ".gltf")
}

// Use the same detached plan and component validation as assets.place_model.
func (w *StageWorkspace) placeMetadataModel(cc db.CachedContent) {
	w.placeHierarchy(cc, true, nil)
}

func (w *StageWorkspace) placeModel(cc db.CachedContent) { w.placeHierarchy(cc, false, nil) }

func (w *StageWorkspace) placeHierarchy(cc db.CachedContent, metadata bool, scene *int) {
	w.placeHierarchyAt(cc, metadata, scene, w.stageView.LookAtPoint())
}

func (w *StageWorkspace) placeHierarchyAt(cc db.CachedContent, metadata bool, scene *int, point matrix.Vec3) {
	history := w.ed.History()
	if history.IsInTransaction() {
		return
	}
	man := w.stageView.Manager()
	doc := authoring.Document{Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache(), Stage: man.Snapshot()}
	options := map[string]any{"id": cc.Id(), "position": point, "linked": true, "metadata": metadata}
	if scene != nil {
		options["scene"] = *scene
	}
	placement, err := doc.PlaceModel(options)
	if err != nil {
		slog.Error("planning glTF placement", "error", err)
		return
	}
	history.BeginTransaction()
	if err := man.ApplyStage(w.ed.Project(), doc.Stage); err != nil {
		history.RollbackTransaction()
		slog.Error("placing glTF hierarchy", "error", err)
		return
	}
	man.ClearSelection()
	man.SelectEntityById(placement["id"].(string))
	history.CommitTransaction()
}

// Replace shared geometry at the render-thread boundary. Keep the mesh and
// shader pointers in every drawing, and refit each instance's picking tree.
func (w *StageWorkspace) refreshModel(id string) {
	cc, err := w.ed.Cache().Read(id)
	if err != nil || cc.Missing || cc.Config.Mesh == nil {
		return
	}
	cache := w.Host.MeshCache()
	refs := []string{id}
	for _, s := range cc.Config.Mesh.Submeshes {
		if !s.Missing {
			refs = append(refs, kaiju_mesh.MeshRefString(id, s.Key))
		}
	}
	var set kaiju_mesh.KaijuMeshSet
	changed := map[string]kaiju_mesh.KaijuMesh{}
	for _, ref := range refs {
		if _, ok := cache.FindMesh(ref); !ok {
			continue
		}
		if len(set.Meshes) == 0 {
			loaded, _, ok := w.readMeshSet(&cc)
			if !ok {
				return
			}
			set = loaded
		}
		km, ok := set.MeshByKey(kaiju_mesh.ParseMeshRef(ref).Key)
		if !ok {
			continue
		}
		cache.SetVirtualizedGeometry(ref, km.Verts, km.Indexes, km.VirtualizedGeometry)
		changed[ref] = km
	}
	if len(changed) == 0 {
		return
	}
	man := w.stageView.Manager()
	for _, e := range man.Entities() {
		km, ok := changed[e.StageData.Description.Mesh]
		if !ok || e.IsDeleted() {
			continue
		}
		man.RemoveEntityBVH(e)
		e.StageData.SnapVertices = editor_stage_manager.SnapVerticesFromMesh(km.Verts)
		e.StageData.Bvh = km.GenerateBVH(w.Host.Threads(), &e.Transform, e)
		man.AddBVH(e)
		man.RefitBVH(e)
		man.RefreshSelectionOutline(e)
	}
}
