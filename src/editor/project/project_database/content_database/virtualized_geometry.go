package content_database

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// VirtualizedGeometryMode resolves the asset and nearest folder override.
// An empty result delegates eligibility to the project settings.
func (cc CachedContent) VirtualizedGeometryMode() string {
	if config := cc.Config.Mesh; config != nil && config.VirtualizedGeometry != "" {
		return config.VirtualizedGeometry
	}
	return cc.Defaults.VirtualizedGeometry
}

func (config *MeshConfig) withSubmeshes(submeshes []MeshSubmeshConfig) *MeshConfig {
	var updated MeshConfig
	if config != nil {
		updated = *config
	}
	updated.Submeshes = submeshes
	return &updated
}

// Read only the cooking settings here so content imports can also run
// outside an open editor project. Older projects inherit the defaults.
func geometrySettings(fs *pfs.FileSystem) vg.Settings {
	config := struct{ VirtualizedGeometry vg.Settings }{vg.DefaultSettings()}
	raw, err := fs.ReadFile(pfs.ProjectConfigFile)
	if err == nil {
		err = json.Unmarshal(raw, &config)
	}
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			slog.Warn("Cannot read Virtualized Geometry settings", "error", err)
		}
		return vg.DefaultSettings()
	}
	return config.VirtualizedGeometry.Normalized()
}

// As in Adventure, keep all copies of shared positions fixed when
// simplifying material sections separately, even at split UV seams.
func sharedPositions(meshes []kaiju_mesh.KaijuMesh) map[matrix.Vec3]bool {
	if len(meshes) < 2 {
		return nil
	}
	owner := make(map[matrix.Vec3]int)
	locked := make(map[matrix.Vec3]bool)
	for i, mesh := range meshes {
		for _, v := range mesh.Verts {
			if prev, ok := owner[v.Position]; ok && prev != i {
				locked[v.Position] = true
			}
			owner[v.Position] = i
		}
	}
	return locked
}

func cookImportedGeometry(data meshImportPostProcData, settings vg.Settings, mode string) error {
	meshes := data.set.Meshes
	eligible := make([]bool, len(meshes))
	total := 0
	for i, m := range meshes {
		alpha := data.meshes[i].MaterialAlphaMode
		if len(m.Indexes) == 0 || meshImportIsAnimated(data, i) || len(m.Joints) != 0 || len(m.Animations) != 0 ||
			(alpha != "" && alpha != "OPAQUE") {
			continue
		}
		eligible[i] = true
		for _, v := range m.Verts {
			if v.JointWeights != (matrix.Vec4{}) || v.MorphTarget != (matrix.Vec3{}) {
				eligible[i] = false
				break
			}
		}
		if eligible[i] {
			total += len(m.Indexes) / 3
		}
	}
	if !settings.Eligible(mode, total) {
		return nil
	}
	locked := sharedPositions(meshes)
	for i, m := range meshes {
		if !eligible[i] {
			continue
		}
		h, err := vg.Build(m.Verts, m.Indexes, locked)
		if err != nil {
			return fmt.Errorf("Virtualized Geometry for %q: %w", m.Name, err)
		}
		meshes[i].VirtualizedGeometry = h
	}
	return nil
}

// Count eligible triangles from accessors before decoding any vertices.
// Small meshes and unsupported sections keep the original fast import path.
func meshGeometryTriangles(doc, node, primitive map[string]any) int {
	if node["skin"] != nil || len(meshFastArrayField(primitive, "targets")) != 0 {
		return 0
	}
	if mode, ok := meshFastIntField(primitive, "mode"); ok && mode != 4 {
		return 0
	}
	attrs, _ := meshFastMap(primitive["attributes"])
	if attrs["JOINTS_0"] != nil || attrs["WEIGHTS_0"] != nil {
		return 0
	}
	if index, ok := meshFastIntField(primitive, "material"); ok {
		materials := meshFastArrayField(doc, "materials")
		if index < 0 || index >= len(materials) {
			return 0
		}
		material, _ := meshFastMap(materials[index])
		if mode, _ := meshFastStringField(material, "alphaMode"); mode != "" && mode != "OPAQUE" {
			return 0
		}
	}
	index, ok := meshFastIntField(primitive, "indices")
	if !ok {
		index, ok = meshFastIntField(attrs, "POSITION")
	}
	accessors := meshFastArrayField(doc, "accessors")
	if !ok || index < 0 || index >= len(accessors) {
		return 0
	}
	accessor, _ := meshFastMap(accessors[index])
	count, _ := meshFastIntField(accessor, "count")
	return max(0, count/3)
}

type primitiveID struct{ mesh, primitive int }

func (data *meshFastGLTFPostProcData) cookGeometry(source []byte, settings vg.Settings, mode string) error {
	total := 0
	for _, sub := range data.submeshes {
		if !sub.IsAnimated {
			total += sub.GeometryTriangles
		}
	}
	if !settings.Eligible(mode, total) {
		return nil
	}
	set, err := kaiju_mesh.DeserializeSet(source)
	if err != nil {
		return fmt.Errorf("reading Virtualized Geometry source: %w", err)
	}
	if len(set.Meshes) != len(data.submeshes) {
		return errors.New("Virtualized Geometry mesh count mismatch")
	}

	// Nodes can instance the same primitive. Count it only once for seam
	// protection and reuse its cooked buffer view across all such nodes.
	unique := make([]kaiju_mesh.KaijuMesh, 0, len(set.Meshes))
	seen := make(map[primitiveID]bool)
	for i, sub := range data.submeshes {
		if !seen[sub.Primitive] {
			seen[sub.Primitive] = true
			unique = append(unique, set.Meshes[i])
		}
	}
	locked := sharedPositions(unique)
	extras, _ := meshFastMap(data.doc["extras"])
	kaiju, _ := meshFastMap(extras["kaiju"])
	sections := meshFastArrayField(kaiju, "meshes")
	views := meshFastArrayField(data.doc, "bufferViews")
	cooked := make(map[primitiveID]int)
	for i, sub := range data.submeshes {
		if sub.IsAnimated || sub.GeometryTriangles == 0 {
			continue
		}
		view, ok := cooked[sub.Primitive]
		if !ok {
			mesh := set.Meshes[i]
			h, err := vg.Build(mesh.Verts, mesh.Indexes, locked)
			if err != nil {
				return fmt.Errorf("Virtualized Geometry for %q: %w", sub.Name, err)
			}
			blob := h.Encode()
			for len(data.bin)%4 != 0 {
				data.bin = append(data.bin, 0)
			}
			view = len(views)
			cooked[sub.Primitive] = view
			views = append(views, map[string]any{"buffer": 0, "byteOffset": len(data.bin), "byteLength": len(blob)})
			data.bin = append(data.bin, blob...)
		}
		extra, _ := meshFastMap(sections[i])
		extra["blobs"] = map[string]any{"virtualizedGeometry": map[string]any{"bufferView": view, "format": vg.BlobFormat}}
	}
	data.doc["bufferViews"] = views
	return nil
}
