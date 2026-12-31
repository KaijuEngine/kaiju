package authoring

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/loaders/load_result"
)

var errNoTriangleSurface = errors.New("expected triangle mesh")

// Geometry resolves the persisted mesh key without initializing an engine
// host. Reuse a processed mesh in the live editor. A read-only project can
// load its source geometry directly, without generating import products.
func (d *Document) Geometry(key string) ([]rendering.Vertex, []uint32, error) {
	return d.geometryCached(key, nil)
}

func (d *Document) geometryCached(key string, sets map[string]kaiju_mesh.KaijuMeshSet) ([]rendering.Vertex, []uint32, error) {
	if vertices, indices, ok := rendering.BuiltInMeshData(key); ok {
		return vertices, indices, nil
	}
	mesh, err := d.projectMeshCached(key, sets)
	if err != nil {
		return nil, nil, err
	}
	if mesh.Topology != "" {
		return nil, nil, errNoTriangleSurface
	}
	verts, _ := rendering.BuildSkinBlends(mesh.Verts, mesh.AdditionalWeights, len(mesh.Joints))
	return verts, mesh.Indexes, nil
}

// PreviewGeometry preserves shape keys so a capture can evaluate each
// entity independently while caching the shared source geometry.
func (d *Document) PreviewGeometry(key string) (kaiju_mesh.KaijuMesh, error) {
	if v, i, ok := rendering.BuiltInMeshData(key); ok {
		return kaiju_mesh.KaijuMesh{Verts: v, Indexes: i}, nil
	}
	return d.projectMesh(key)
}

func (d *Document) projectMesh(key string) (kaiju_mesh.KaijuMesh, error) {
	return d.projectMeshCached(key, nil)
}

// PreviewMesh resolves an editor project reference against the live content
// index. A freshly imported product may not be present in the host's asset
// database yet. Share the canonical cache key and geometry hierarchy with Stage.
func (d *Document) PreviewMesh(cache *rendering.MeshCache, key string) (*rendering.Mesh, error) {
	if primitive, _, ok := d.TerrainPrimitive(key); ok {
		if found, ok := cache.FindMesh(primitive); ok {
			return found, nil
		}
		verts, indices, _ := rendering.BuiltInMeshData(primitive)
		return cache.Mesh(primitive, verts, indices), nil
	}
	ref := kaiju_mesh.ParseMeshRef(key)
	cc, err := d.asset(ref.Asset, "Mesh")
	if err != nil {
		return nil, err
	}
	key = kaiju_mesh.MeshRefString(cc.Id(), ref.Key)
	if found, ok := cache.FindMesh(key); ok {
		return found, nil
	}
	mesh, err := d.projectMesh(key)
	if err != nil {
		return nil, err
	}
	return mesh.CachedMesh(cache, key), nil
}

func (d *Document) projectMeshCached(key string, cache map[string]kaiju_mesh.KaijuMeshSet) (kaiju_mesh.KaijuMesh, error) {
	ref := kaiju_mesh.ParseMeshRef(key)
	cc, err := d.asset(ref.Asset, "Mesh")
	if err != nil {
		return kaiju_mesh.KaijuMesh{}, err
	}
	if d.Files == nil {
		return kaiju_mesh.KaijuMesh{}, errors.New("mesh requires a project filesystem")
	}
	set, cached := cache[cc.Id()]
	if !cached {
		set, err = d.meshSet(cc)
		if err != nil {
			return kaiju_mesh.KaijuMesh{}, fmt.Errorf("load mesh %s: %w", cc.Path, err)
		}
		if cache != nil {
			cache[cc.Id()] = set
		}
	}
	mesh, ok := set.MeshByKey(ref.Key)
	if !ok && cc.Config.Mesh != nil {
		// Imported assets can retain an older key after a re-import.
		for _, sub := range cc.Config.Mesh.Submeshes {
			if sub.Missing || sub.Key != ref.Key {
				continue
			}
			for _, candidate := range set.Meshes {
				if sub.NodeName != "" && sub.NodeName == candidate.Node.Name || sub.Name != "" && sub.Name == candidate.Name {
					mesh, ok = candidate, true
					break
				}
			}
			break
		}
	}
	if !ok {
		return kaiju_mesh.KaijuMesh{}, fmt.Errorf("mesh %q not found in %q", ref.Key, cc.Path)
	}
	if len(mesh.Indexes) == 0 || mesh.Topology == "" && len(mesh.Indexes)%3 != 0 {
		return kaiju_mesh.KaijuMesh{}, errors.New("expected triangle mesh")
	}
	for _, idx := range mesh.Indexes {
		if uint64(idx) >= uint64(len(mesh.Verts)) {
			return kaiju_mesh.KaijuMesh{}, errors.New("mesh index out of bounds")
		}
	}
	return mesh, nil
}

func (d *Document) meshSet(cc db.CachedContent) (set kaiju_mesh.KaijuMeshSet, err error) {
	// Legacy loaders can panic on truncated buffers. Keep a malformed asset
	// from terminating a session and discard all partially decoded data.
	defer func() {
		if recovered := recover(); recovered != nil {
			set = kaiju_mesh.KaijuMeshSet{}
			err = fmt.Errorf("invalid mesh data: %v", recovered)
		}
	}()
	if cc.Product != "" {
		raw, err := d.Files.ReadFile(cc.Product)
		if err != nil {
			return set, err
		}
		return kaiju_mesh.DeserializeSet(raw)
	}
	root, err := d.Files.OpenRoot(path.Dir(cc.Path))
	if err != nil {
		return set, err
	}
	filename := path.Base(cc.Path)
	adb := meshFiles{root, filename}
	defer adb.Close()
	var loaded load_result.Result
	switch strings.ToLower(path.Ext(filename)) {
	case ".gltf", ".glb":
		loaded, err = loaders.GLTFWithOptions(filename, adb, loaders.GLTFLoadOptions{Workers: 1, AllScenes: true})
	case ".obj":
		loaded, err = loaders.OBJ(filename, adb)
	case ".fbx":
		loaded, err = loaders.FBX(filename, adb)
	default:
		return set, fmt.Errorf("unsupported mesh source %q", filename)
	}
	if err != nil {
		return set, err
	}
	return kaiju_mesh.LoadedResultToKaijuMeshSet(cc.Config.Name, loaded), nil
}

// Companion buffers may only come from the model's own directory tree.
// Keep os.Root in the read path even for names taken from indexed projects.
type meshFiles struct {
	root   *os.Root
	source string
}

func (m meshFiles) Exists(name string) bool {
	if name != m.source && (!strings.EqualFold(path.Ext(m.source), ".gltf") || !strings.EqualFold(path.Ext(name), ".bin")) {
		return false
	}
	if !filepath.IsLocal(name) {
		return false
	}
	info, err := m.root.Lstat(name)
	return err == nil && info.Mode().IsRegular()
}
func (m meshFiles) Read(name string) ([]byte, error) {
	if !m.Exists(name) {
		return nil, os.ErrNotExist
	}
	return m.root.ReadFile(name)
}
func (m meshFiles) ReadText(name string) (string, error) {
	b, err := m.Read(name)
	return string(b), err
}
func (m meshFiles) Close()                                             { m.root.Close() }
func (meshFiles) PostWindowCreate(assets.PostWindowCreateHandle) error { return nil }
func (meshFiles) Cache(string, []byte)                                 {}
func (meshFiles) CacheRemove(string)                                   {}
func (meshFiles) CacheClear()                                          {}
