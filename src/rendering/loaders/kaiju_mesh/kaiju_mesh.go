/******************************************************************************/
/* kaiju_mesh.go                                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package kaiju_mesh

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"runtime"
	"slices"
	"strings"
	"sync"

	"kaijuengine.com/debug"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/concurrent"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/load_result"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type AnimationPathType = int
type AnimationInterpolation = int
type InfluenceSet = load_result.InfluenceSet
type MorphTarget = load_result.MorphTarget

const (
	AnimPathInvalid AnimationPathType = iota - 1
	AnimPathTranslation
	AnimPathRotation
	AnimPathScale
	AnimPathWeights
)

const (
	AnimInterpolateInvalid AnimationInterpolation = iota - 1
	AnimInterpolateLinear
	AnimInterpolateStep
	AnimInterpolateCubicSpline
)

// KaijuMesh is a base primitive representing a single mesh. This is the
// archived format of the authored meshes. Typically this structure is created
// by loading in a mesh using something like [loaders.GLTF] and then converting
// the result of that using [LoadedResultToKaijuMesh]. From this point, it is
// typically serialized and stored into the content database. When reading a
// mesh from the content database, it will return a KaijuMesh.
type KaijuMesh struct {
	Topology            string
	HasUV1              bool
	MaterialVariants    map[string]string
	SkinName            string
	AdditionalWeights   [][]InfluenceSet
	Key                 string
	Name                string
	Node                KaijuMeshNode
	Material            string
	Verts               []rendering.Vertex
	MorphTargets        []MorphTarget
	Indexes             []uint32
	VirtualizedGeometry *vg.Hierarchy
	Textures            map[string]string
	BVH                 *geometry.TriangleBVH
	Animations          []KaijuMeshAnimation
	Joints              []KaijuMeshJoint
}

type KaijuMeshNode struct {
	Instances *load_result.MeshInstances
	Name      string
	Position  matrix.Vec3
	Rotation  matrix.Vec3
	Scale     matrix.Vec3
}

type KaijuMeshSet struct {
	Name   string
	Meshes []KaijuMesh
}

type SerializeOptions struct {
	TextureURIs     map[string]string
	MeshTextureURIs map[string]map[string]string
}

type MeshRef struct {
	Asset string
	Key   string
}

// LoadedResultToKaijuMesh will take in a [load_result.Result] and convert every
// mesh contained within the structure to our built in version known as
// [KaijuMesh]. This is typically used for the editor, but games/applications
// may find some use for it.
func LoadedResultToKaijuMesh(res load_result.Result) []KaijuMesh {
	return convertMeshes(res, false)
}

func convertMeshes(res load_result.Result, takeOwnership bool) []KaijuMesh {
	defer tracing.NewRegion("kaiju_mesh.LoadedResultToKaijuMesh").End()
	out := make([]KaijuMesh, len(res.Meshes))
	keys := meshKeysForResult(res)
	build := func(meshIndex int) {
		m := &res.Meshes[meshIndex]
		verts, indexes := m.Verts, m.Indexes
		targets := m.MorphTargets
		extra := m.AdditionalWeights
		joints := res.Joints
		var skinName string
		if m.Skin != nil {
			joints = m.Skin.Joints
			skinName = m.Skin.Name
		} else if len(res.Skins) > 0 {
			joints = nil
		}
		if !takeOwnership {
			verts, indexes = slices.Clone(verts), slices.Clone(indexes)
			extra = slices.Clone(extra)
			for i := range extra {
				extra[i] = slices.Clone(extra[i])
			}
			targets = slices.Clone(targets)
			for i := range targets {
				t := &targets[i]
				t.Positions = slices.Clone(t.Positions)
				t.Normals = slices.Clone(t.Normals)
				t.Tangents = slices.Clone(t.Tangents)
				t.UV0 = slices.Clone(t.UV0)
				t.UV1 = slices.Clone(t.UV1)
			}
		}
		out[meshIndex] = KaijuMesh{
			HasUV1:            m.HasUV1,
			Key:               keys[meshIndex],
			Name:              m.MeshName,
			Node:              meshNodeFromLoadResult(m.Node),
			Topology:          m.Topology,
			Verts:             verts,
			MorphTargets:      targets,
			SkinName:          skinName,
			AdditionalWeights: extra,
			Indexes:           indexes,
			Textures:          cloneStringMap(m.Textures),
			Animations:        make([]KaijuMeshAnimation, len(res.Animations)),
			Joints:            make([]KaijuMeshJoint, len(joints)),
		}
		if m.Node != nil && m.Node.Instances != nil {
			instances := m.Node.Instances
			if !takeOwnership {
				dup := *instances
				dup.Transforms = slices.Clone(instances.Transforms)
				if instances.Attributes != nil {
					dup.Attributes = make(map[string]load_result.InstanceAttribute, len(instances.Attributes))
					for name, attr := range instances.Attributes {
						attr.Data = slices.Clone(attr.Data)
						dup.Attributes[name] = attr
					}
				}
				instances = &dup
			}
			out[meshIndex].Node.Instances = instances
		}
		for jointIndex := range joints {
			jointFromLoadResult(&out[meshIndex].Joints[jointIndex], &res, &joints[jointIndex])
		}
		for animIndex := range res.Animations {
			anim := &out[meshIndex].Animations[animIndex]
			anim.fromLoadResult(&res.Animations[animIndex])
			// A mesh carries only its own weight track. Keep frame intervals from
			// other nodes so all parts of a clip loop on the same clock.
			for i := range anim.Frames {
				frame := &anim.Frames[i]
				frame.Bones = slices.DeleteFunc(frame.Bones, func(b AnimBone) bool {
					return b.PathType == AnimPathWeights && (m.Node == nil || int(m.Node.Id) != b.NodeIndex)
				})
			}
		}
	}
	workers := min(runtime.GOMAXPROCS(0), len(res.Meshes))
	if workers <= 1 {
		for i := range res.Meshes {
			build(i)
		}
	} else {
		jobs := make(chan int)
		group := sync.WaitGroup{}
		group.Add(workers)
		for range workers {
			go func() {
				defer group.Done()
				for idx := range jobs {
					build(idx)
				}
			}()
		}
		for i := range res.Meshes {
			jobs <- i
		}
		close(jobs)
		group.Wait()
	}
	debug.Ensure(len(out) == len(res.Meshes))
	return out
}

func LoadedResultToKaijuMeshSet(name string, res load_result.Result) KaijuMeshSet {
	defer tracing.NewRegion("kaiju_mesh.LoadedResultToKaijuMeshSet").End()
	return KaijuMeshSet{
		Name:   name,
		Meshes: LoadedResultToKaijuMesh(res),
	}
}

// Serialize will convert a [KaijuMesh] into a byte array for saving to the
// database or later use.
func (k KaijuMesh) Serialize() ([]byte, error) {
	defer tracing.NewRegion("KaijuMesh.Serialize").End()
	return k.SerializeWithOptions(SerializeOptions{})
}

func (k KaijuMesh) SerializeWithOptions(options SerializeOptions) ([]byte, error) {
	defer tracing.NewRegion("KaijuMesh.SerializeWithOptions").End()
	return serializeGLB(k, options)
}

func (s KaijuMeshSet) Serialize() ([]byte, error) {
	defer tracing.NewRegion("KaijuMeshSet.Serialize").End()
	return s.SerializeWithOptions(SerializeOptions{})
}

func (s KaijuMeshSet) SerializeWithOptions(options SerializeOptions) ([]byte, error) {
	defer tracing.NewRegion("KaijuMeshSet.SerializeWithOptions").End()
	if len(s.Meshes) == 1 {
		return s.Meshes[0].SerializeWithOptions(options)
	}
	return serializeGLBSet(s, options)
}

// Deserialize will construct a [KaijuMesh] from the given array of bytes. This
// supports GLB mesh content and falls back to native/gob for legacy assets.
func Deserialize(data []byte) (KaijuMesh, error) {
	defer tracing.NewRegion("kaiju_mesh.Deserialize").End()
	if IsGLB(data) {
		set, err := deserializeGLBSet(data)
		if err != nil {
			return KaijuMesh{}, err
		}
		if len(set.Meshes) == 0 {
			return KaijuMesh{}, errors.New("mesh set contains no meshes")
		}
		return set.Meshes[0], nil
	}
	if isNativeMesh(data) {
		return deserializeNative(data)
	}
	r := bytes.NewReader(data)
	dec := gob.NewDecoder(r)
	var km KaijuMesh
	err := dec.Decode(&km)
	return km, err
}

func DeserializeSet(data []byte) (KaijuMeshSet, error) {
	defer tracing.NewRegion("kaiju_mesh.DeserializeSet").End()
	if IsGLB(data) {
		return deserializeGLBSet(data)
	}
	km, err := Deserialize(data)
	if err != nil {
		return KaijuMeshSet{}, err
	}
	if km.Key == "" {
		km.Key = "mesh"
	}
	return KaijuMeshSet{Meshes: []KaijuMesh{km}}, nil
}

// MaterialForVariant resolves an imported KHR_materials_variants selection.
// Parts without a matching mapping retain their default material.
func (k KaijuMesh) MaterialForVariant(name string) string {
	if id := k.MaterialVariants[name]; id != "" {
		return id
	}
	return k.Material
}

func (s KaijuMeshSet) MeshByKey(key string) (KaijuMesh, bool) {
	if len(s.Meshes) == 0 {
		return KaijuMesh{}, false
	}
	if key == "" {
		return s.Meshes[0], true
	}
	for i := range s.Meshes {
		if s.Meshes[i].Key == key {
			return s.Meshes[i], true
		}
	}
	return KaijuMesh{}, false
}

func (s KaijuMeshSet) EnsureBVH() {
	for i := range s.Meshes {
		s.Meshes[i].EnsureBVH()
	}
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func meshKeysForResult(res load_result.Result) []string {
	out := make([]string, len(res.Meshes))
	used := make(map[string]int, len(res.Meshes))
	for i := range res.Meshes {
		name := res.Meshes[i].Name
		if res.Meshes[i].Node != nil && res.Meshes[i].Node.Name != "" {
			name = res.Meshes[i].Node.Name
		}
		if name == "" {
			if src := res.Meshes[i].SourceMeshName; src != nil {
				name = *src
			} else {
				name = res.Meshes[i].MeshName
			}
		}
		out[i] = StableMeshKey(name, i, used)
	}
	return out
}

func StableMeshKey(name string, index int, used map[string]int) string {
	return stableMeshKey(name, index, used)
}

func stableMeshKey(name string, index int, used map[string]int) string {
	name = strings.ToLower(strings.TrimSpace(name))
	sb := strings.Builder{}
	lastUnderscore := false
	for _, r := range name {
		isAlphaNum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isAlphaNum {
			sb.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore && sb.Len() > 0 {
			sb.WriteByte('_')
			lastUnderscore = true
		}
	}
	key := strings.Trim(sb.String(), "_")
	if key == "" {
		key = fmt.Sprintf("mesh_%d", index)
	}
	// A generated suffix may also be a real node name (e.g. "Guard 2").
	// Reserve both the base and every emitted key.
	base := key
	for used[key] > 0 {
		used[base]++
		key = fmt.Sprintf("%s_%d", base, used[base])
	}
	used[key] = 1
	return key
}

func meshNodeFromLoadResult(node *load_result.Node) KaijuMeshNode {
	out := KaijuMeshNode{
		Scale: matrix.Vec3One(),
	}
	if node == nil {
		return out
	}
	out.Name = node.Name
	out.Position = node.Position
	out.Rotation = node.Rotation.ToEuler()
	out.Scale = node.Scale
	if out.Scale.IsZero() {
		out.Scale = matrix.Vec3One()
	}
	return out
}

func ReadMesh(ref string, host *engine.Host) (KaijuMesh, error) {
	return new(MeshReader).Read(ref, host)
}

// MeshReader reuses the last decoded model while placing adjacent submeshes.
// Use one per synchronous load so reimports are visible on the next edit.
// Mesh buffers are shared and must be treated as immutable.
type MeshReader struct {
	host  *engine.Host
	asset string
	set   KaijuMeshSet
}

func (r *MeshReader) Read(ref string, host *engine.Host) (KaijuMesh, error) {
	defer tracing.NewRegion("kaiju_mesh.ReadMesh").End()
	meshRef := ParseMeshRef(ref)
	if r.host != host || r.asset != meshRef.Asset || len(r.set.Meshes) == 0 {
		data, err := host.AssetDatabase().Read(meshRef.Asset)
		if err != nil {
			slog.Error("failed to read the mesh", "id", meshRef.Asset, "error", err)
			return KaijuMesh{}, err
		}
		set, err := DeserializeSet(data)
		if err != nil {
			return KaijuMesh{}, err
		}
		r.host, r.asset, r.set = host, meshRef.Asset, set
	}
	if mesh, ok := r.set.MeshByKey(meshRef.Key); ok {
		return mesh, nil
	}
	return KaijuMesh{}, fmt.Errorf("mesh %q not found in %q", meshRef.Key, meshRef.Asset)
}

// RefreshVirtualizedGeometry queues replacement geometry for live instances
// after an editor setting change, keeping their mesh handles intact.
func RefreshVirtualizedGeometry(host *engine.Host, assetID string) error {
	cache := host.MeshCache()
	db := host.AssetDatabase()
	db.CacheRemove(assetID)
	data, err := db.Read(assetID)
	if err != nil {
		return err
	}
	set, err := DeserializeSet(data)
	if err != nil {
		return err
	}
	for i, mesh := range set.Meshes {
		if i == 0 {
			cache.SetVirtualizedGeometry(assetID, mesh.Verts, mesh.Indexes, mesh.VirtualizedGeometry)
		}
		if mesh.Key != "" {
			cache.SetVirtualizedGeometry(MeshRefString(assetID, mesh.Key), mesh.Verts, mesh.Indexes, mesh.VirtualizedGeometry)
		}
	}
	return nil
}

func ParseMeshRef(ref string) MeshRef {
	asset, key, ok := strings.Cut(ref, "#mesh=")
	if !ok {
		return MeshRef{Asset: ref}
	}
	if decoded, err := url.QueryUnescape(key); err == nil {
		key = decoded
	}
	return MeshRef{Asset: asset, Key: key}
}

func MeshRefString(asset, key string) string {
	if key == "" {
		return asset
	}
	return asset + "#mesh=" + url.QueryEscape(key)
}

func (r MeshRef) String() string { return MeshRefString(r.Asset, r.Key) }

func (r MeshRef) IsSubmesh() bool { return r.Key != "" }

func (k *KaijuMesh) EnsureBVH() {
	defer tracing.NewRegion("KaijuMesh.EnsureBVH").End()
	if k.BVH == nil {
		k.BVH = k.GenerateBVHArchive()
	}
}

func (k *KaijuMesh) GenerateBVHArchive() *geometry.TriangleBVH {
	defer tracing.NewRegion("KaijuMesh.GenerateBVHArchive").End()
	if k.Topology != "" || len(k.Indexes) == 0 {
		return nil
	}
	positions := make([]matrix.Vec3, len(k.Verts))
	for i := range k.Verts {
		positions[i] = k.Verts[i].Position
	}
	return geometry.NewIndexedTriangleArchive(positions, k.Indexes)
}

func (k *KaijuMesh) GenerateBVH(threads *concurrent.Threads, transform *matrix.Transform, data any) *geometry.BVH {
	defer tracing.NewRegion("KaijuMesh.GenerateBVH").End()
	bounds, ok := k.bounds()
	if !ok {
		return nil
	}
	return geometry.NewBVH([]geometry.HitObject{bounds}, transform, data)
}

func (k KaijuMesh) bounds() (geometry.AABB, bool) {
	if len(k.Verts) == 0 {
		return geometry.AABB{}, false
	}
	min := k.Verts[0].Position
	max := min
	for i := 1; i < len(k.Verts); i++ {
		pos := k.Verts[i].Position
		min = matrix.Vec3Min(min, pos)
		max = matrix.Vec3Max(max, pos)
	}
	return geometry.AABBFromMinMax(min, max), true
}
