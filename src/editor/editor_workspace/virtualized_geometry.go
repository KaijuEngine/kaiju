package editor_workspace

import (
	"errors"
	"fmt"
	"strings"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
)

// RebuildVirtualizedGeometry runs after a policy change has been saved. An
// empty ID targets meshes inheriting the project setting. Use discovery so
// unaffected products are reused and the next scan sees the new fingerprints.
func RebuildVirtualizedGeometry(ed WorkspaceEditorInterface, assetID string) error {
	return rebuildGeometry(ed, func(cc content_database.CachedContent) bool {
		if assetID != "" {
			return cc.Id() == assetID
		}
		return cc.VirtualizedGeometryMode() == "" && !cc.Missing
	})
}

// RebuildFolderGeometry compares the previous cache snapshot to the new
// manifest tree. A nested override can shield a whole subtree from the edit.
func RebuildFolderGeometry(ed WorkspaceEditorInterface, dir string) error {
	before := make(map[string]string)
	for _, cc := range ed.Cache().ListByType(content_database.Mesh{}.TypeName()) {
		if !cc.Virtual && strings.HasPrefix(cc.Path, dir+"/") {
			before[cc.Id()] = cc.VirtualizedGeometryMode()
		}
	}
	return rebuildGeometry(ed, func(cc content_database.CachedContent) bool {
		mode, ok := before[cc.Id()]
		return ok && mode != cc.VirtualizedGeometryMode()
	})
}

func rebuildGeometry(ed WorkspaceEditorInterface, affected func(content_database.CachedContent) bool) error {
	cache := ed.Cache()
	if err := cache.Build(ed.ProjectFileSystem()); err != nil {
		return err
	}
	host := ed.Host()
	var errs []error
	for _, cc := range cache.ListByType(content_database.Mesh{}.TypeName()) {
		if cc.Virtual || !affected(cc) {
			continue
		}
		if cc.Missing {
			errs = append(errs, fmt.Errorf("could not rebuild %s", cc.Path))
			continue
		}
		// Skip decoding potentially large products unless a stage or another
		// workspace already has at least one of the meshes loaded.
		_, live := host.MeshCache().FindMesh(cc.Id())
		if config := cc.Config.Mesh; !live && config != nil {
			for _, sub := range config.Submeshes {
				if _, live = host.MeshCache().FindMesh(kaiju_mesh.MeshRefString(cc.Id(), sub.Key)); live {
					break
				}
			}
		}
		if live {
			if err := kaiju_mesh.RefreshVirtualizedGeometry(host, cc.Id()); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", cc.Path, err))
			}
		}
	}
	return errors.Join(errs...)
}
