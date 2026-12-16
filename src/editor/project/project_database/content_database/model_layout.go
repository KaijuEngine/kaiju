package content_database

import (
	"errors"
	"fmt"
	"path"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/matrix"
)

// ModelNode is a static Blender object or collection (exported as an empty).
// A multi-material object has one child per glTF primitive.
type ModelNode struct {
	Name, Key, Material       string
	Position, Rotation, Scale matrix.Vec3
	Children                  []ModelNode
}

// ModelLayout reads local transforms from the exported hierarchy. Static
// linked duplicates may share a mesh buffer while retaining separate poses.
func ModelLayout(root *pfs.FileSystem, cc CachedContent, linked bool) ([]ModelNode, error) {
	if cc.Config.Mesh == nil || cc.Missing || cc.Virtual {
		return nil, errors.New("expected an imported model")
	}
	if err := ValidateSourcePath(root, cc.Path); err != nil {
		return nil, err
	}
	info, err := root.Stat(cc.Path)
	if err != nil {
		return nil, err
	}
	if info.Size() > importBudget {
		return nil, errors.New("model exceeds 256 MiB")
	}
	raw, err := root.ReadFile(cc.Path)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	switch strings.ToLower(path.Ext(cc.Path)) {
	case ".glb":
		doc, _, err = meshFastGLBChunks(raw)
	case ".gltf":
		doc, err = meshFastDecodeJSON(raw)
	default:
		return nil, errors.New("expected an imported GLB or glTF model")
	}
	if err != nil {
		return nil, err
	}
	nodes := meshFastArrayField(doc, "nodes")
	if len(nodes) > 100000 {
		return nil, errors.New("model hierarchy exceeds 100000 nodes")
	}
	parts, err := meshFastGLTFSubmeshes(doc, nil)
	if err != nil {
		return nil, err
	}
	if len(parts) == 0 || len(parts) > 100000 {
		return nil, errors.New("model needs 1 to 100000 parts")
	}
	meshFastGLTFPreserveSubmeshKeys(parts, cc.Config.Mesh)
	settings := map[string]MeshSubmeshConfig{}
	for _, s := range cc.Config.Mesh.Submeshes {
		if !s.Missing {
			settings[s.Key] = s
		}
	}
	if len(settings) != len(parts) {
		return nil, errors.New("model changed, reimport before placement")
	}
	shared := map[primitiveID]string{}
	objects := make([]ModelNode, len(nodes))
	for _, s := range parts {
		config, ok := settings[s.Key]
		if !ok || s.Name != config.Name || s.NodeName != config.NodeName {
			return nil, errors.New("model changed, reimport before placement")
		}
		parent := &objects[s.NodeIndex]
		key := s.Key
		node, _ := meshFastMap(nodes[s.NodeIndex])
		if linked && !s.IsAnimated && node["skin"] == nil {
			if k := shared[s.Primitive]; k != "" {
				key = k
			} else {
				shared[s.Primitive] = key
			}
		}
		parent.Children = append(parent.Children, ModelNode{Name: s.Name, Key: key, Material: config.Material, Scale: matrix.Vec3One()})
	}
	children := make([][]int, len(nodes))
	hasParent := make([]bool, len(nodes))
	for i, raw := range nodes {
		n, ok := meshFastMap(raw)
		if !ok {
			return nil, fmt.Errorf("invalid node %d", i)
		}
		if n["matrix"] != nil {
			return nil, fmt.Errorf("export node %d with TRS transforms instead of a matrix", i)
		}
		obj := &objects[i]
		obj.Name, _ = meshFastStringField(n, "name")
		if obj.Name == "" {
			obj.Name = fmt.Sprintf("Object %d", i+1)
		}
		obj.Position, obj.Rotation, obj.Scale = meshFastGLTFNodeTransform(n)
		if len(obj.Children) == 1 {
			obj.Key, obj.Material = obj.Children[0].Key, obj.Children[0].Material
			obj.Children = nil
		}
		for _, v := range meshFastArrayField(n, "children") {
			j, ok := meshFastInt(v)
			if !ok || j < 0 || j >= len(nodes) || hasParent[j] {
				return nil, fmt.Errorf("invalid child of %q", obj.Name)
			}
			hasParent[j] = true
			children[i] = append(children[i], j)
		}
	}
	visited := 0
	var collect func(int, int) error
	collect = func(i, depth int) error {
		if depth > 126 {
			return errors.New("model hierarchy too deep")
		}
		visited++
		for _, j := range children[i] {
			if err := collect(j, depth+1); err != nil {
				return err
			}
			if objects[j].Key != "" || len(objects[j].Children) > 0 {
				objects[i].Children = append(objects[i].Children, objects[j])
			}
		}
		return nil
	}
	var roots []ModelNode
	for i := range nodes {
		if hasParent[i] {
			continue
		}
		if err := collect(i, 1); err != nil {
			return nil, err
		}
		if objects[i].Key != "" || len(objects[i].Children) > 0 {
			roots = append(roots, objects[i])
		}
	}
	if visited != len(nodes) {
		return nil, errors.New("cycle in model hierarchy")
	}
	return roots, nil
}
