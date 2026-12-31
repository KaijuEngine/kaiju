package content_database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/loaders"
	"kaijuengine.com/rendering/loaders/gltf"
	"kaijuengine.com/rendering/loaders/load_result"
)

// ModelNode is a static Blender object or collection (exported as an empty).
// A multi-material object has one child per glTF primitive.
type ModelNode struct {
	Camera                    *load_result.Camera
	Light                     *load_result.PunctualLight
	Name, Key, Material       string
	Position, Rotation, Scale matrix.Vec3
	// Properties contains only kaiju.* node extras when metadata is requested.
	Properties map[string]any
	Children   []ModelNode
}

// ModelLayout reads local transforms from the exported hierarchy. Static
// linked duplicates may share a mesh buffer while retaining separate poses.
func ModelLayout(root *pfs.FileSystem, cc CachedContent, linked bool) ([]ModelNode, error) {
	return ReadModelLayout(root, cc, linked, false)
}

// ReadModelLayout optionally retains tagged empties, including role markers.
func ReadModelLayout(root *pfs.FileSystem, cc CachedContent, linked, metadata bool) ([]ModelNode, error) {
	return ReadModelLayoutContext(context.Background(), root, cc, linked, metadata)
}

func ReadModelLayoutContext(ctx context.Context, root *pfs.FileSystem, cc CachedContent, linked, metadata bool) ([]ModelNode, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return ReadModelScene(ctx, root, cc, linked, metadata, nil)
}

// ReadModelScene selects the default scene when scene is nil.
func ReadModelScene(ctx context.Context, root *pfs.FileSystem, cc CachedContent, linked, metadata bool, scene *int) ([]ModelNode, error) {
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
	return modelSceneLayout(ctx, raw, cc.Path, cc.Config.Mesh, linked, metadata, scene, func(uri string) ([]byte, error) {
		name := filepath.ToSlash(meshFastExternalURIPath(cc.Path, uri))
		if !inContent(name) || !strings.EqualFold(path.Ext(name), ".bin") || ValidateSourcePath(root, name) != nil {
			return nil, errors.New("invalid external instance buffer")
		}
		info, err := root.Stat(name)
		if err != nil {
			return nil, err
		}
		if info.Size() > importBudget {
			return nil, errors.New("instance buffer exceeds 256 MiB")
		}
		return root.ReadFile(name)
	})
}

// MetadataLayout inspects the exact input bytes covered by the import revision.
// Before conversion there are no saved material assignments or key overrides.
func (p *ProjectImport) MetadataLayout() ([]ModelNode, error) {
	return p.MetadataLayoutContext(context.Background())
}

func (p *ProjectImport) MetadataLayoutContext(ctx context.Context) ([]ModelNode, error) {
	return modelSceneLayout(ctx, p.inputs[p.Path], p.Path, nil, false, true, nil, func(uri string) ([]byte, error) {
		name := filepath.ToSlash(meshFastExternalURIPath(p.Path, uri))
		data, ok := p.inputs[name]
		if !ok {
			return nil, fmt.Errorf("missing instance buffer %q", name)
		}
		return data, nil
	})
}

func modelLayout(ctx context.Context, raw []byte, filename string, mesh *MeshConfig, linked, metadata bool) ([]ModelNode, error) {
	return modelSceneLayout(ctx, raw, filename, mesh, linked, metadata, nil, func(uri string) ([]byte, error) {
		return nil, fmt.Errorf("external buffer %q unavailable", uri)
	})
}
func modelSceneLayout(ctx context.Context, raw []byte, filename string, mesh *MeshConfig, linked, metadata bool, scene *int, readURI func(string) ([]byte, error)) ([]ModelNode, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var doc map[string]any
	var bin []byte
	var err error
	switch strings.ToLower(path.Ext(filename)) {
	case ".glb":
		doc, bin, err = meshFastGLBChunks(raw)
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
	graph, err := modelScene(doc)
	if err != nil {
		return nil, err
	}
	sceneRoots, active, err := graph.SelectScene(scene, false)
	if err != nil {
		return nil, err
	}
	parts, err := meshSceneParts(doc, nil, &graph)
	if err != nil {
		return nil, err
	}
	if len(parts) > 100000 {
		return nil, errors.New("model exceeds 100000 parts")
	}
	settings := map[string]MeshSubmeshConfig{}
	if mesh != nil {
		meshFastGLTFPreserveSubmeshKeys(parts, mesh)
		for _, s := range mesh.Submeshes {
			if !s.Missing {
				settings[s.Key] = s
			}
		}
		if len(settings) != len(parts) {
			return nil, errors.New("model changed, reimport before placement")
		}
	}
	shared := map[primitiveID]string{}
	objects := make([]ModelNode, len(nodes))
	for _, s := range parts {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		config, ok := settings[s.Key]
		if mesh != nil && (!ok || s.Name != config.Name || s.NodeName != config.NodeName) {
			return nil, errors.New("model changed, reimport before placement")
		}
		if !active[s.NodeIndex] {
			continue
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

	var buffers [][]byte
	expanded := 0
	for i, raw := range nodes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, ok := meshFastMap(raw)
		if !ok {
			return nil, fmt.Errorf("invalid node %d", i)
		}
		obj := &objects[i]
		var resolved load_result.Node
		if err := graph.ResolveNode(i, &resolved); err != nil {
			return nil, err
		}
		obj.Position, obj.Rotation, obj.Scale = resolved.Position, resolved.Rotation.ToEuler(), resolved.Scale
		obj.Camera, obj.Light = resolved.Camera, resolved.Light
		if metadata {
			extras, _ := meshFastMap(n["extras"])
			for k, v := range extras {
				if field, ok := strings.CutPrefix(k, "kaiju."); ok {
					if obj.Properties == nil {
						obj.Properties = map[string]any{}
					}
					obj.Properties[field] = v
				}
			}
		}
		obj.Name, _ = meshFastStringField(n, "name")
		if obj.Name == "" {
			obj.Name = fmt.Sprintf("Object %d", i+1)
		}

		if graph.Nodes[i].Extensions.Instances != nil && active[i] {
			if graph.Accessors == nil {
				buffers, err = meshFastResolveGLTFBuffers(doc, bin, readURI)
				if err != nil {
					return nil, err
				}
				if err = instanceAccessors(doc, &graph); err != nil {
					return nil, err
				}
			}
			batch, err := loaders.GLTFInstances(&graph, buffers, i)
			if err != nil {
				return nil, err
			}
			// Only the mesh is instanced. Children, camera, metadata and light
			// remain on the original parent. All copies use identical mesh and
			// material keys so Kaiju can batch them in one GPU instance group.
			parts := obj.Children
			if len(parts) == 0 || len(batch.Transforms) > (100000-expanded)/len(parts) {
				return nil, errors.New("invalid or oversized instance hierarchy")
			}
			expanded += len(batch.Transforms) * len(parts)
			obj.Children = make([]ModelNode, len(batch.Transforms))
			for j, t := range batch.Transforms {
				child := &obj.Children[j]
				child.Name = fmt.Sprintf("%s %d", obj.Name, j+1)
				child.Position, child.Rotation, child.Scale = t.Position, t.Rotation.ToEuler(), t.Scale
				if len(parts) == 1 {
					child.Key, child.Material = parts[0].Key, parts[0].Material
				} else {
					child.Children = slices.Clone(parts)
				}
			}
		} else if len(obj.Children) == 1 {
			obj.Key, obj.Material = obj.Children[0].Key, obj.Children[0].Material
			obj.Children = nil
		}
	}
	var collect func(int, int) error
	collect = func(i, depth int) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if depth > 126 {
			return errors.New("model hierarchy too deep")
		}

		for _, child := range graph.Nodes[i].Children {
			j := int(child)
			if err := collect(j, depth+1); err != nil {
				return err
			}
			if objects[j].visible() {
				objects[i].Children = append(objects[i].Children, objects[j])
			}
		}
		return nil
	}
	var roots []ModelNode
	for _, root := range sceneRoots {
		i := int(root)
		if err := collect(i, 1); err != nil {
			return nil, err
		}
		if objects[i].visible() {
			roots = append(roots, objects[i])
		}
	}
	return roots, nil
}
func (n ModelNode) visible() bool {
	return n.Key != "" || n.Camera != nil || n.Light != nil || len(n.Children) > 0 || len(n.Properties) > 0
}

// The usual hierarchy read skips the accessor tables entirely.
func instanceAccessors(doc map[string]any, graph *gltf.GLTF) error {
	raw, err := json.Marshal(map[string]any{"accessors": doc["accessors"], "bufferViews": doc["bufferViews"]})
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, graph)
}

func validateInstanceBatches(doc map[string]any, buffers [][]byte) error {
	for _, value := range meshFastArrayField(doc, "nodes") {
		node, _ := meshFastMap(value)
		if gltfExtension(node, "EXT_mesh_gpu_instancing") == nil {
			continue
		}
		graph, err := modelScene(doc)
		if err != nil {
			return err
		}
		if err := instanceAccessors(doc, &graph); err != nil {
			return err
		}
		for i, n := range graph.Nodes {
			if n.Extensions.Instances != nil {
				if _, err := loaders.GLTFInstances(&graph, buffers, i); err != nil {
					return err
				}
			}
		}
		break
	}
	return nil
}
