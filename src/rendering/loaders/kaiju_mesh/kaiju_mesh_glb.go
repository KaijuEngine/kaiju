/******************************************************************************/
/* kaiju_mesh_glb.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package kaiju_mesh

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"path"
	"slices"
	"sort"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	meshloaders "kaijuengine.com/rendering/loaders"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

const (
	glbJSONChunkType = 0x4e4f534a
	glbBINChunkType  = 0x004e4942

	glbArrayBufferTarget        = 34962
	glbElementArrayBufferTarget = 34963

	glbComponentUnsignedShort = 5123
	glbComponentUnsignedInt   = 5125
	glbComponentFloat         = 5126

	glbTypeScalar = "SCALAR"
	glbTypeVec2   = "VEC2"
	glbTypeVec3   = "VEC3"
	glbTypeVec4   = "VEC4"
	glbTypeMat4   = "MAT4"
)

var glbMagic = [4]byte{'g', 'l', 'T', 'F'}

type glbAsset struct {
	Generator string `json:"generator,omitempty"`
	Version   string `json:"version"`
}

type glbScene struct {
	Name  string `json:"name,omitempty"`
	Nodes []int  `json:"nodes,omitempty"`
}

type glbNode struct {
	Extensions  map[string]any `json:"extensions,omitempty"`
	Matrix      *matrix.Mat4   `json:"matrix,omitempty"`
	Name        string         `json:"name,omitempty"`
	Children    []int          `json:"children,omitempty"`
	Mesh        *int           `json:"mesh,omitempty"`
	Skin        *int           `json:"skin,omitempty"`
	Rotation    []float32      `json:"rotation,omitempty"`
	Scale       []float32      `json:"scale,omitempty"`
	Translation []float32      `json:"translation,omitempty"`
}

type glbPrimitive struct {
	Attributes map[string]int `json:"attributes"`
	Indices    int            `json:"indices"`
	Material   *int           `json:"material,omitempty"`
	Mode       int            `json:"mode"`
	Targets    []glbTarget    `json:"targets,omitempty"`
}

type glbTarget map[string]int

type glbMesh struct {
	Name       string         `json:"name,omitempty"`
	Primitives []glbPrimitive `json:"primitives"`
	Weights    []float32      `json:"weights,omitempty"`
	Extras     any            `json:"extras,omitempty"`
}

type glbTextureID struct {
	Index int `json:"index"`
}

type glbPBRMetallicRoughness struct {
	BaseColorTexture         *glbTextureID `json:"baseColorTexture,omitempty"`
	MetallicRoughnessTexture *glbTextureID `json:"metallicRoughnessTexture,omitempty"`
	BaseColorFactor          []float32     `json:"baseColorFactor,omitempty"`
	MetallicFactor           float32       `json:"metallicFactor,omitempty"`
	RoughnessFactor          float32       `json:"roughnessFactor,omitempty"`
}

type glbMaterial struct {
	Name                 string                  `json:"name,omitempty"`
	NormalTexture        *glbTextureID           `json:"normalTexture,omitempty"`
	OcclusionTexture     *glbTextureID           `json:"occlusionTexture,omitempty"`
	EmissiveTexture      *glbTextureID           `json:"emissiveTexture,omitempty"`
	PBRMetallicRoughness glbPBRMetallicRoughness `json:"pbrMetallicRoughness,omitempty"`
}

type glbTexture struct {
	Source int `json:"source"`
}

type glbImage struct {
	Name string `json:"name,omitempty"`
	URI  string `json:"uri,omitempty"`
}

type glbAccessor struct {
	Normalized    bool      `json:"normalized,omitempty"`
	BufferView    int       `json:"bufferView"`
	ByteOffset    int       `json:"byteOffset,omitempty"`
	ComponentType int       `json:"componentType"`
	Count         int       `json:"count"`
	Max           []float32 `json:"max,omitempty"`
	Min           []float32 `json:"min,omitempty"`
	Type          string    `json:"type"`
}

type glbBufferView struct {
	Buffer     int `json:"buffer"`
	ByteLength int `json:"byteLength"`
	ByteOffset int `json:"byteOffset,omitempty"`
	ByteStride int `json:"byteStride,omitempty"`
	Target     int `json:"target,omitempty"`
}

type glbBuffer struct {
	ByteLength int `json:"byteLength"`
}

type glbSkin struct {
	Name                string `json:"name,omitempty"`
	InverseBindMatrices int    `json:"inverseBindMatrices"`
	Joints              []int  `json:"joints"`
}

type glbAnimationChannelTarget struct {
	Node int    `json:"node"`
	Path string `json:"path"`
}

type glbAnimationChannel struct {
	Sampler int                       `json:"sampler"`
	Target  glbAnimationChannelTarget `json:"target"`
}

type glbAnimationSampler struct {
	Input         int    `json:"input"`
	Interpolation string `json:"interpolation,omitempty"`
	Output        int    `json:"output"`
}

type glbAnimation struct {
	Name     string                `json:"name,omitempty"`
	Channels []glbAnimationChannel `json:"channels,omitempty"`
	Samplers []glbAnimationSampler `json:"samplers,omitempty"`
}

type glbDocument struct {
	ExtensionsUsed     []string        `json:"extensionsUsed,omitempty"`
	ExtensionsRequired []string        `json:"extensionsRequired,omitempty"`
	Asset              glbAsset        `json:"asset"`
	Scene              int             `json:"scene"`
	Scenes             []glbScene      `json:"scenes,omitempty"`
	Nodes              []glbNode       `json:"nodes,omitempty"`
	Animations         []glbAnimation  `json:"animations,omitempty"`
	Materials          []glbMaterial   `json:"materials,omitempty"`
	Meshes             []glbMesh       `json:"meshes,omitempty"`
	Skins              []glbSkin       `json:"skins,omitempty"`
	Textures           []glbTexture    `json:"textures,omitempty"`
	Images             []glbImage      `json:"images,omitempty"`
	Accessors          []glbAccessor   `json:"accessors,omitempty"`
	BufferViews        []glbBufferView `json:"bufferViews,omitempty"`
	Buffers            []glbBuffer     `json:"buffers,omitempty"`
	Extras             *glbExtras      `json:"extras,omitempty"`
}

type glbExtras struct {
	Kaiju glbKaijuExtras `json:"kaiju"`
}

type glbKaijuExtras struct {
	Version int                 `json:"version"`
	Blobs   *glbBlobRefs        `json:"blobs,omitempty"`
	Meshes  []glbKaijuMeshExtra `json:"meshes,omitempty"`
}

type glbBlobRefs struct {
	TriangleBVH         *glbBlobRef `json:"triangleBVH,omitempty"`
	VirtualizedGeometry *glbBlobRef `json:"virtualizedGeometry,omitempty"`
}

type glbBlobRef struct {
	BufferView *int   `json:"bufferView,omitempty"`
	Format     string `json:"format,omitempty"`
}

type glbKaijuMeshExtra struct {
	MaterialVariants map[string]string `json:"materialVariants,omitempty"`
	Key              string            `json:"key,omitempty"`
	Name             string            `json:"name,omitempty"`
	Mesh             int               `json:"mesh"`
	Node             int               `json:"node"`
	Material         string            `json:"material,omitempty"`
	Blobs            *glbBlobRefs      `json:"blobs,omitempty"`
}

type glbWriter struct {
	doc glbDocument
	bin []byte
}

type singleAssetDatabase struct {
	key  string
	data []byte
}

func (singleAssetDatabase) Cache(string, []byte)                                 {}
func (singleAssetDatabase) CacheRemove(string)                                   {}
func (singleAssetDatabase) CacheClear()                                          {}
func (singleAssetDatabase) Close()                                               {}
func (singleAssetDatabase) PostWindowCreate(assets.PostWindowCreateHandle) error { return nil }

func (d singleAssetDatabase) Exists(key string) bool { return key == d.key }

func (d singleAssetDatabase) Read(key string) ([]byte, error) {
	if key != d.key {
		return nil, fmt.Errorf("asset %q not found", key)
	}
	return d.data, nil
}

func (d singleAssetDatabase) ReadText(key string) (string, error) {
	data, err := d.Read(key)
	return string(data), err
}

func IsGLB(data []byte) bool {
	return len(data) >= 4 && bytes.Equal(data[:4], glbMagic[:])
}

func serializeGLB(k KaijuMesh, options SerializeOptions) ([]byte, error) {
	if k.Key == "" {
		k.Key = "mesh"
	}
	return serializeGLBSet(KaijuMeshSet{Name: k.Name, Meshes: []KaijuMesh{k}}, options)
}

func serializeGLBSet(set KaijuMeshSet, options SerializeOptions) ([]byte, error) {
	if len(set.Meshes) == 0 {
		return nil, errors.New("kaiju glb serialization requires at least one mesh")
	}
	w := glbWriter{
		doc: glbDocument{
			Asset: glbAsset{
				Generator: "Kaiju Engine",
				Version:   "2.0",
			},
			Scene: 0,
		},
	}
	w.doc.Buffers = []glbBuffer{{}}
	skinIndices, err := w.buildSkeletonNodes(set.Meshes)
	if err != nil {
		return nil, err
	}
	extras := glbKaijuExtras{
		Version: 1,
		Meshes:  make([]glbKaijuMeshExtra, 0, len(set.Meshes)),
	}
	for i := range set.Meshes {
		mesh := set.Meshes[i]
		if mesh.Key == "" {
			mesh.Key = fmt.Sprintf("mesh_%d", i)
		}
		if len(mesh.Verts) == 0 {
			return nil, errors.New("kaiju glb serialization requires vertices")
		}
		if len(mesh.Indexes) == 0 {
			return nil, errors.New("kaiju glb serialization requires indexes")
		}
		primitive, err := w.meshPrimitive(mesh, options)
		if err != nil {
			return nil, err
		}
		meshIdx := len(w.doc.Meshes)
		record := glbMesh{
			Name:       mesh.Name,
			Primitives: []glbPrimitive{primitive},
		}
		if len(mesh.MorphTargets) > 0 {
			names := make([]string, len(mesh.MorphTargets))
			hasNames := false
			record.Weights = make([]float32, len(mesh.MorphTargets))
			for i, t := range mesh.MorphTargets {
				names[i] = t.Name
				hasNames = hasNames || t.Name != ""
				record.Weights[i] = float32(t.DefaultWeight)
			}
			if hasNames {
				record.Extras = map[string][]string{"targetNames": names}
			}
		}
		w.doc.Meshes = append(w.doc.Meshes, record)
		nodeIdx := len(w.doc.Nodes)
		node := glbNode{
			Name: meshNodeName(mesh),
			Mesh: ptrInt(meshIdx),
		}
		node.Skin = skinIndices[i]
		if err := w.addAnimations(mesh, nodeIdx); err != nil {
			return nil, err
		}
		applyNodeTransform(&node, mesh.Node)
		if mesh.Node.Instances != nil {
			if err := w.addMeshInstances(&node, mesh.Node.Instances); err != nil {
				return nil, err
			}
		}
		w.doc.Nodes = append(w.doc.Nodes, node)
		extra := glbKaijuMeshExtra{
			Key:              mesh.Key,
			Name:             mesh.Name,
			Mesh:             meshIdx,
			Node:             nodeIdx,
			Material:         mesh.Material,
			MaterialVariants: mesh.MaterialVariants,
		}
		if mesh.VirtualizedGeometry != nil {
			view := w.addBufferView(mesh.VirtualizedGeometry.Encode(), 0)
			extra.Blobs = &glbBlobRefs{VirtualizedGeometry: &glbBlobRef{BufferView: &view, Format: vg.BlobFormat}}
		}
		extras.Meshes = append(extras.Meshes, extra)
	}
	w.doc.Animations = slices.DeleteFunc(w.doc.Animations, func(a glbAnimation) bool { return len(a.Channels) == 0 })
	w.doc.Extras = &glbExtras{Kaiju: extras}
	w.doc.Scenes = []glbScene{{
		Name:  "Scene",
		Nodes: glbRootNodes(w.doc.Nodes),
	}}
	w.doc.Buffers[0].ByteLength = len(w.bin)
	jsonBytes, err := json.Marshal(w.doc)
	if err != nil {
		return nil, err
	}
	return encodeGLB(jsonBytes, w.bin), nil
}

func (w *glbWriter) meshPrimitive(k KaijuMesh, options SerializeOptions) (glbPrimitive, error) {
	attrs := map[string]int{}
	attrs["POSITION"] = w.addVec3Accessor(vertexVec3Bytes(k.Verts, func(v rendering.Vertex) matrix.Vec3 {
		return v.Position
	}), glbArrayBufferTarget, k.Verts, func(v rendering.Vertex) matrix.Vec3 {
		return v.Position
	})
	attrs["NORMAL"] = w.addVec3Accessor(vertexVec3Bytes(k.Verts, func(v rendering.Vertex) matrix.Vec3 {
		return v.Normal
	}), glbArrayBufferTarget, k.Verts, func(v rendering.Vertex) matrix.Vec3 {
		return v.Normal
	})
	attrs["TANGENT"] = w.addAccessor(
		w.addBufferView(vertexVec4Bytes(k.Verts, func(v rendering.Vertex) matrix.Vec4 {
			return v.Tangent
		}), glbArrayBufferTarget),
		glbComponentFloat, len(k.Verts), glbTypeVec4, nil, nil)
	attrs["TEXCOORD_0"] = w.addAccessor(
		w.addBufferView(vertexVec2Bytes(k.Verts, func(v rendering.Vertex) matrix.Vec2 {
			return v.UV0
		}), glbArrayBufferTarget),
		glbComponentFloat, len(k.Verts), glbTypeVec2, nil, nil)
	if k.HasUV1 {
		attrs["TEXCOORD_1"] = w.addAccessor(w.addBufferView(vertexVec2Bytes(k.Verts, func(v rendering.Vertex) matrix.Vec2 {
			return v.UV1()
		}), glbArrayBufferTarget), glbComponentFloat, len(k.Verts), glbTypeVec2, nil, nil)
	}
	attrs["COLOR_0"] = w.addAccessor(
		w.addBufferView(vertexColorBytes(k.Verts), glbArrayBufferTarget),
		glbComponentFloat, len(k.Verts), glbTypeVec4, nil, nil)
	if shouldWriteSkinAttributes(k) {
		jointBytes, err := vertexJointBytes(k.Verts)
		if err != nil {
			return glbPrimitive{}, err
		}
		attrs["JOINTS_0"] = w.addAccessor(
			w.addBufferView(jointBytes, glbArrayBufferTarget),
			glbComponentUnsignedShort, len(k.Verts), glbTypeVec4, nil, nil)
		attrs["WEIGHTS_0"] = w.addAccessor(
			w.addBufferView(vertexVec4Bytes(k.Verts, func(v rendering.Vertex) matrix.Vec4 {
				return v.JointWeights
			}), glbArrayBufferTarget),
			glbComponentFloat, len(k.Verts), glbTypeVec4, nil, nil)
	}
	for s, set := range k.AdditionalWeights {
		if len(set) != len(k.Verts) {
			return glbPrimitive{}, fmt.Errorf("wrong vertex count in WEIGHTS_%d", s+1)
		}
		ids, weights := make([]byte, 0, len(set)*8), make([]byte, 0, len(set)*16)
		for _, v := range set {
			for i, id := range v.IDs {
				if id < 0 || id > math.MaxUint16 {
					return glbPrimitive{}, fmt.Errorf("joint id %d out of range", id)
				}
				ids = appendU16(ids, uint16(id))
				weights = appendF32(weights, float32(v.Weights[i]))
			}
		}
		attrs[fmt.Sprintf("JOINTS_%d", s+1)] = w.addAccessor(w.addBufferView(ids, glbArrayBufferTarget), glbComponentUnsignedShort, len(set), glbTypeVec4, nil, nil)
		attrs[fmt.Sprintf("WEIGHTS_%d", s+1)] = w.addAccessor(w.addBufferView(weights, glbArrayBufferTarget), glbComponentFloat, len(set), glbTypeVec4, nil, nil)
	}
	indices := w.addAccessor(
		w.addBufferView(indexBytes(k.Indexes), glbElementArrayBufferTarget),
		glbComponentUnsignedInt, len(k.Indexes), glbTypeScalar, nil, nil)
	primitive := glbPrimitive{
		Attributes: attrs,
		Indices:    indices,
		Mode:       4,
	}
	switch k.Topology {
	case "Points":
		primitive.Mode = 0
	case "Lines":
		primitive.Mode = 1
	case "":
	default:
		return glbPrimitive{}, fmt.Errorf("invalid mesh topology %q", k.Topology)
	}
	if len(k.MorphTargets) > 0 {
		for i, t := range k.MorphTargets {
			if err := rendering.ValidateMorphTarget(t, len(k.Verts)); err != nil {
				return glbPrimitive{}, fmt.Errorf("morph target %d: %w", i, err)
			}
			target := glbTarget{}
			if t.Positions != nil {
				target["POSITION"] = w.addMorphAccessor(t.Positions)
			}
			if t.Normals != nil {
				target["NORMAL"] = w.addMorphAccessor(t.Normals)
			}
			if t.Tangents != nil {
				target["TANGENT"] = w.addMorphAccessor(t.Tangents)
			}
			for set, uv := range [][]matrix.Vec2{t.UV0, t.UV1} {
				if uv == nil {
					continue
				}
				if set == 1 && !k.HasUV1 {
					return glbPrimitive{}, fmt.Errorf("morph target %d has no base TEXCOORD_1", i)
				}
				data := make([]byte, 0, len(uv)*8)
				for _, d := range uv {
					data = appendF32(data, float32(d[0]))
					data = appendF32(data, float32(d[1]))
				}
				target[fmt.Sprintf("TEXCOORD_%d", set)] = w.addAccessor(w.addBufferView(data, glbArrayBufferTarget),
					glbComponentFloat, len(uv), glbTypeVec2, nil, nil)
			}
			primitive.Targets = append(primitive.Targets, target)
		}
	} else if !k.HasUV1 && shouldWriteMorphTarget(k.Verts) {
		targetAccessor := w.addVec3Accessor(vertexVec3Bytes(k.Verts, func(v rendering.Vertex) matrix.Vec3 {
			return v.MorphTarget
		}), glbArrayBufferTarget, k.Verts, func(v rendering.Vertex) matrix.Vec3 {
			return v.MorphTarget
		})
		primitive.Targets = []glbTarget{{"POSITION": targetAccessor}}
	}
	if material := w.addMaterial(k, options); material != nil {
		primitive.Material = material
	}
	return primitive, nil
}

func (w *glbWriter) addMorphAccessor(deltas []matrix.Vec3) int {
	data := make([]byte, 0, len(deltas)*12)
	lo, hi := deltas[0], deltas[0]
	for _, d := range deltas {
		lo, hi = matrix.Vec3Min(lo, d), matrix.Vec3Max(hi, d)
		for _, v := range d {
			data = appendF32(data, float32(v))
		}
	}
	return w.addAccessor(w.addBufferView(data, glbArrayBufferTarget), glbComponentFloat, len(deltas),
		glbTypeVec3, vec3JSON(lo), vec3JSON(hi))
}

// All primitives share the source node ID space, but each skin owns its
// ordered palette and inverse binds. Never apply a sibling's skin to a prop.
func (w *glbWriter) buildSkeletonNodes(meshes []KaijuMesh) ([]*int, error) {
	maxNode := -1
	indices := make([]*int, len(meshes))
	for _, k := range meshes {
		for _, j := range k.Joints {
			maxNode = max(maxNode, int(j.Id), int(j.Parent))
		}
		for _, anim := range k.Animations {
			for _, frame := range anim.Frames {
				for _, b := range frame.Bones {
					if b.PathType != AnimPathWeights {
						maxNode = max(maxNode, b.NodeIndex)
					}
				}
			}
		}
	}
	w.doc.Nodes = make([]glbNode, maxNode+1)
	for i := range w.doc.Nodes {
		w.doc.Nodes[i].Name = fmt.Sprintf("Node_%d", i)
	}
	for i, k := range meshes {
		if len(k.Joints) == 0 {
			continue
		}
		for p := 0; p < i; p++ {
			if k.SkinName == meshes[p].SkinName && slices.Equal(k.Joints, meshes[p].Joints) {
				indices[i] = indices[p]
				break
			}
		}
		if indices[i] != nil {
			continue
		}
		var invBind []byte
		var slots []int
		for _, j := range k.Joints {
			if j.Id < 0 {
				return nil, fmt.Errorf("negative joint ID %d", j.Id)
			}
			node := &w.doc.Nodes[j.Id]
			node.Name = j.Name
			node.Translation = vec3JSON(j.Position)
			node.Scale = vec3JSON(j.Scale)
			node.Rotation = quatXYZWJSON(matrix.QuaternionFromEuler(j.Rotation))
			if j.Parent >= 0 {
				parent := &w.doc.Nodes[j.Parent]
				parent.Children = appendUniqueInt(parent.Children, int(j.Id))
			}
			if !j.Helper {
				slots = append(slots, int(j.Id))
				for _, v := range j.Skin {
					invBind = appendF32(invBind, float32(v))
				}
			}
		}
		if len(slots) == 0 {
			return nil, errors.New("empty skin palette")
		}
		ibm := w.addAccessor(w.addBufferView(invBind, 0), glbComponentFloat, len(slots), glbTypeMat4, nil, nil)
		indices[i] = ptrInt(len(w.doc.Skins))
		w.doc.Skins = append(w.doc.Skins, glbSkin{Name: k.SkinName, InverseBindMatrices: ibm, Joints: slots})
	}
	return indices, nil
}

func (w *glbWriter) addAnimations(k KaijuMesh, meshNode int) error {
	for i := range k.Animations {
		anim := &k.Animations[i]
		if i == len(w.doc.Animations) {
			w.doc.Animations = append(w.doc.Animations, glbAnimation{Name: anim.Name})
		}
		out := &w.doc.Animations[i]
		tracks := anim.Tracks()
		sort.Slice(tracks, func(a, b int) bool {
			if tracks[a].NodeIndex == tracks[b].NodeIndex {
				return tracks[a].PathType < tracks[b].PathType
			}
			return tracks[a].NodeIndex < tracks[b].NodeIndex
		})
		for _, track := range tracks {
			if track.PathType == AnimPathWeights {
				track.NodeIndex = meshNode
			}
			path, accessorType := animationPathString(track.PathType)
			if slices.ContainsFunc(out.Channels, func(c glbAnimationChannel) bool { return c.Target.Node == track.NodeIndex && c.Target.Path == path }) {
				continue
			}
			if path == "" {
				continue
			}
			keys := track.Keys
			mode := animationInterpolationString(keys[0].Bone.Interpolation)
			count := len(keys)
			if mode == "CUBICSPLINE" {
				if count < 2 {
					return fmt.Errorf("animation %q node %d %s needs at least two cubic keys", anim.Name, track.NodeIndex, path)
				}
				count *= 3
			}
			if track.PathType == AnimPathWeights {
				count *= len(k.MorphTargets)
			}
			timeBytes := make([]byte, 0, len(keys)*4)
			valueBytes := make([]byte, 0, count*16)
			previous := float32(-1)
			for _, key := range keys {
				t := float32(key.Time)
				if !(t >= 0 && t > previous) || matrix.IsInf(t, 0) {
					return fmt.Errorf("animation %q node %d %s has invalid key time %g", anim.Name, track.NodeIndex, path, t)
				}
				previous = t
				timeBytes = appendF32(timeBytes, t)
				bone := key.Bone
				if animationInterpolationString(bone.Interpolation) != mode {
					return fmt.Errorf("animation %q node %d %s mixes interpolation modes", anim.Name, track.NodeIndex, path)
				}
				if track.PathType == AnimPathWeights {
					weights := bone.Weights
					if weights == nil || len(k.MorphTargets) == 0 {
						return fmt.Errorf("animation %q lacks morph weights", anim.Name)
					}
					parts := [][]matrix.Float{weights.Values}
					if mode == "CUBICSPLINE" {
						parts = [][]matrix.Float{weights.In, weights.Values, weights.Out}
					}
					for _, part := range parts {
						if len(part) != len(k.MorphTargets) {
							return fmt.Errorf("animation %q has wrong morph weight count", anim.Name)
						}
						for _, v := range part {
							valueBytes = appendF32(valueBytes, float32(v))
						}
					}
				} else if mode == "CUBICSPLINE" {
					if bone.Tangents == nil {
						return fmt.Errorf("animation %q lacks cubic tangents, reimport the source mesh", anim.Name)
					}
					valueBytes = appendAnimationValue(valueBytes, track.PathType, bone.Tangents.In)
					valueBytes = appendAnimationValue(valueBytes, track.PathType, bone.Data)
					valueBytes = appendAnimationValue(valueBytes, track.PathType, bone.Tangents.Out)
				} else {
					valueBytes = appendAnimationValue(valueBytes, track.PathType, bone.Data)
				}
			}
			input := w.addAccessor(w.addBufferView(timeBytes, 0),
				glbComponentFloat, len(keys), glbTypeScalar, []float32{float32(keys[0].Time)}, []float32{previous})
			output := w.addAccessor(w.addBufferView(valueBytes, 0),
				glbComponentFloat, count, accessorType, nil, nil)
			sampler := len(out.Samplers)
			out.Samplers = append(out.Samplers, glbAnimationSampler{Input: input, Interpolation: mode, Output: output})
			out.Channels = append(out.Channels, glbAnimationChannel{
				Sampler: sampler,
				Target:  glbAnimationChannelTarget{Node: track.NodeIndex, Path: path},
			})
		}

	}
	return nil
}

func appendAnimationValue(dst []byte, path AnimationPathType, value matrix.Vec4) []byte {
	n := 3
	if path == AnimPathRotation {
		q := matrix.Quaternion(value)
		value = matrix.Vec4{q.X(), q.Y(), q.Z(), q.W()}
		n = 4
	}
	for _, x := range value[:n] {
		dst = appendF32(dst, float32(x))
	}
	return dst
}

func (w *glbWriter) addMaterial(k KaijuMesh, options SerializeOptions) *int {
	textureURIs := k.Textures
	if len(options.TextureURIs) > 0 {
		textureURIs = options.TextureURIs
	}
	if perMesh := options.MeshTextureURIs[k.Key]; len(perMesh) > 0 {
		textureURIs = perMesh
	}
	if len(textureURIs) == 0 {
		return nil
	}
	textureID := func(slot string) *glbTextureID {
		uri := textureURIs[slot]
		if uri == "" {
			return nil
		}
		image := len(w.doc.Images)
		w.doc.Images = append(w.doc.Images, glbImage{Name: slot, URI: uri})
		texture := len(w.doc.Textures)
		w.doc.Textures = append(w.doc.Textures, glbTexture{Source: image})
		return &glbTextureID{Index: texture}
	}
	mat := glbMaterial{
		Name: "Kaiju Material",
		PBRMetallicRoughness: glbPBRMetallicRoughness{
			BaseColorFactor: []float32{1, 1, 1, 1},
			RoughnessFactor: 1,
		},
	}
	mat.PBRMetallicRoughness.BaseColorTexture = textureID("baseColor")
	mat.PBRMetallicRoughness.MetallicRoughnessTexture = textureID("metallicRoughness")
	mat.NormalTexture = textureID("normal")
	mat.OcclusionTexture = textureID("occlusion")
	mat.EmissiveTexture = textureID("emissive")
	if mat.PBRMetallicRoughness.BaseColorTexture == nil &&
		mat.PBRMetallicRoughness.MetallicRoughnessTexture == nil &&
		mat.NormalTexture == nil &&
		mat.OcclusionTexture == nil &&
		mat.EmissiveTexture == nil {
		return nil
	}
	idx := len(w.doc.Materials)
	w.doc.Materials = append(w.doc.Materials, mat)
	return &idx
}

func (w *glbWriter) addVec3Accessor(data []byte, target int, verts []rendering.Vertex, value func(rendering.Vertex) matrix.Vec3) int {
	minV, maxV := vertexVec3MinMax(verts, value)
	return w.addAccessor(w.addBufferView(data, target), glbComponentFloat, len(verts),
		glbTypeVec3, vec3JSON(minV), vec3JSON(maxV))
}

func (w *glbWriter) addBufferView(data []byte, target int) int {
	w.alignBin()
	offset := len(w.bin)
	w.bin = append(w.bin, data...)
	view := glbBufferView{
		Buffer:     0,
		ByteOffset: offset,
		ByteLength: len(data),
		Target:     target,
	}
	idx := len(w.doc.BufferViews)
	w.doc.BufferViews = append(w.doc.BufferViews, view)
	return idx
}

func (w *glbWriter) addAccessor(view, componentType, count int, accessorType string, minV, maxV []float32) int {
	idx := len(w.doc.Accessors)
	w.doc.Accessors = append(w.doc.Accessors, glbAccessor{
		BufferView:    view,
		ComponentType: componentType,
		Count:         count,
		Min:           minV,
		Max:           maxV,
		Type:          accessorType,
	})
	return idx
}

func (w *glbWriter) alignBin() {
	for len(w.bin)%4 != 0 {
		w.bin = append(w.bin, 0)
	}
}

func deserializeGLB(data []byte) (KaijuMesh, error) {
	set, err := deserializeGLBSet(data)
	if err != nil {
		return KaijuMesh{}, err
	}
	if len(set.Meshes) == 0 {
		return KaijuMesh{}, errors.New("glb contains no meshes")
	}
	return set.Meshes[0], nil
}

func deserializeGLBSet(data []byte) (KaijuMeshSet, error) {
	db := singleAssetDatabase{key: "mesh.glb", data: data}
	res, err := meshloaders.GLTFWithOptions("mesh.glb", db, meshloaders.GLTFLoadOptions{AllScenes: true})
	if err != nil {
		return KaijuMeshSet{}, err
	}
	// This private decode result has no other owner.
	meshes := convertMeshes(res, true)
	if len(meshes) == 0 {
		return KaijuMeshSet{}, errors.New("glb contains no meshes")
	}
	_, doc, bin, err := decodeGLB(data)
	if err != nil {
		return KaijuMeshSet{}, err
	}
	if err = applyGLBExtrasToMeshes(&doc, bin, meshes); err != nil {
		return KaijuMeshSet{}, err
	}
	if meshes[0].BVH == nil {
		if bvh, err := glbTriangleBVH(&doc, bin); err != nil {
			return KaijuMeshSet{}, err
		} else if bvh != nil {
			meshes[0].BVH = bvh
		}
	}
	return KaijuMeshSet{Meshes: meshes}, nil
}

func encodeGLB(jsonBytes, bin []byte) []byte {
	jsonBytes = appendPadded(jsonBytes, ' ')
	bin = appendPadded(bin, 0)
	totalLen := 12 + 8 + len(jsonBytes) + 8 + len(bin)
	out := make([]byte, 0, totalLen)
	out = append(out, glbMagic[:]...)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(totalLen))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jsonBytes)))
	out = binary.LittleEndian.AppendUint32(out, glbJSONChunkType)
	out = append(out, jsonBytes...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = binary.LittleEndian.AppendUint32(out, glbBINChunkType)
	out = append(out, bin...)
	return out
}

// GLBReferencesAsset checks dependency metadata without loading vertex buffers.
func GLBReferencesAsset(data []byte, id string) (bool, error) {
	_, doc, _, err := decodeGLB(data)
	if err != nil {
		return false, err
	}
	for _, image := range doc.Images {
		if path.Base(image.URI) == id {
			return true, nil
		}
	}
	if doc.Extras != nil {
		for _, mesh := range doc.Extras.Kaiju.Meshes {
			for _, variant := range mesh.MaterialVariants {
				if variant == id {
					return true, nil
				}
			}
			if mesh.Material == id {
				return true, nil
			}
		}
	}
	return false, nil
}

func decodeGLB(data []byte) ([]byte, glbDocument, []byte, error) {
	if len(data) < 20 || !IsGLB(data) {
		return nil, glbDocument{}, nil, errors.New("invalid glb file")
	}
	if version := binary.LittleEndian.Uint32(data[4:8]); version != 2 {
		return nil, glbDocument{}, nil, fmt.Errorf("unsupported glb version %d", version)
	}
	if length := binary.LittleEndian.Uint32(data[8:12]); int(length) > len(data) {
		return nil, glbDocument{}, nil, errors.New("glb length exceeds data")
	}
	pos := 12
	jsonLen := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
	jsonType := binary.LittleEndian.Uint32(data[pos+4 : pos+8])
	pos += 8
	if jsonType != glbJSONChunkType || pos+jsonLen > len(data) {
		return nil, glbDocument{}, nil, errors.New("invalid glb JSON chunk")
	}
	jsonBytes := bytes.TrimRight(data[pos:pos+jsonLen], " ")
	pos += jsonLen
	if pos+8 > len(data) {
		return jsonBytes, glbDocument{}, nil, errors.New("missing glb BIN chunk")
	}
	binLen := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
	binType := binary.LittleEndian.Uint32(data[pos+4 : pos+8])
	pos += 8
	if binType != glbBINChunkType || pos+binLen > len(data) {
		return nil, glbDocument{}, nil, errors.New("invalid glb BIN chunk")
	}
	var doc glbDocument
	if err := json.Unmarshal(jsonBytes, &doc); err != nil {
		return nil, glbDocument{}, nil, err
	}
	return jsonBytes, doc, data[pos : pos+binLen], nil
}

func glbTriangleBVH(doc *glbDocument, bin []byte) (*geometry.TriangleBVH, error) {
	if doc.Extras == nil || doc.Extras.Kaiju.Blobs == nil ||
		doc.Extras.Kaiju.Blobs.TriangleBVH == nil ||
		doc.Extras.Kaiju.Blobs.TriangleBVH.BufferView == nil {
		return nil, nil
	}
	ref := doc.Extras.Kaiju.Blobs.TriangleBVH
	if ref.Format != "kaiju.triangle_bvh.le.v1" {
		return nil, fmt.Errorf("unsupported triangle BVH blob format %q", ref.Format)
	}
	idx := *ref.BufferView
	if idx < 0 || idx >= len(doc.BufferViews) {
		return nil, fmt.Errorf("invalid triangle BVH bufferView %d", idx)
	}
	view := doc.BufferViews[idx]
	end := view.ByteOffset + view.ByteLength
	if view.ByteOffset < 0 || view.ByteLength < 0 || end > len(bin) {
		return nil, errors.New("triangle BVH bufferView exceeds BIN chunk")
	}
	return deserializeTriangleBVHBlob(bin[view.ByteOffset:end])
}

func glbTriangleBVHRef(ref *glbBlobRef, doc *glbDocument, bin []byte) (*geometry.TriangleBVH, error) {
	if ref == nil || ref.BufferView == nil {
		return nil, nil
	}
	if ref.Format != "kaiju.triangle_bvh.le.v1" {
		return nil, fmt.Errorf("unsupported triangle BVH blob format %q", ref.Format)
	}
	idx := *ref.BufferView
	if idx < 0 || idx >= len(doc.BufferViews) {
		return nil, fmt.Errorf("invalid triangle BVH bufferView %d", idx)
	}
	view := doc.BufferViews[idx]
	end := view.ByteOffset + view.ByteLength
	if view.ByteOffset < 0 || view.ByteLength < 0 || end > len(bin) {
		return nil, errors.New("triangle BVH bufferView exceeds BIN chunk")
	}
	return deserializeTriangleBVHBlob(bin[view.ByteOffset:end])
}

func readVirtualizedGeometry(ref *glbBlobRef, doc *glbDocument, bin []byte, vertices int) (*vg.Hierarchy, error) {
	if ref.Format != vg.BlobFormat || ref.BufferView == nil || *ref.BufferView < 0 || *ref.BufferView >= len(doc.BufferViews) {
		return nil, errors.New("unsupported Virtualized Geometry blob or missing buffer view")
	}
	view := doc.BufferViews[*ref.BufferView]
	if view.Buffer != 0 || view.ByteOffset < 0 || view.ByteLength < 0 || view.ByteOffset > len(bin)-view.ByteLength {
		return nil, errors.New("Virtualized Geometry buffer view exceeds BIN chunk")
	}
	return vg.Decode(bin[view.ByteOffset:view.ByteOffset+view.ByteLength], vertices)
}

func applyGLBExtrasToMeshes(doc *glbDocument, bin []byte, meshes []KaijuMesh) error {
	if doc.Extras == nil {
		return nil
	}
	for i := range doc.Extras.Kaiju.Meshes {
		extra := &doc.Extras.Kaiju.Meshes[i]
		if extra.Mesh < 0 || extra.Mesh >= len(meshes) {
			continue
		}
		mesh := &meshes[extra.Mesh]
		if extra.Key != "" {
			mesh.Key = extra.Key
		}
		if extra.Name != "" {
			mesh.Name = extra.Name
		} else if extra.Mesh < len(doc.Meshes) && doc.Meshes[extra.Mesh].Name != "" {
			mesh.Name = doc.Meshes[extra.Mesh].Name
		}
		mesh.Material = extra.Material
		mesh.MaterialVariants = extra.MaterialVariants
		if extra.Node >= 0 && extra.Node < len(doc.Nodes) {
			instances := mesh.Node.Instances
			mesh.Node = kaijuNodeFromGLB(doc.Nodes[extra.Node])
			mesh.Node.Instances = instances
		}
		if extra.Blobs != nil && extra.Blobs.TriangleBVH != nil {
			bvh, err := glbTriangleBVHRef(extra.Blobs.TriangleBVH, doc, bin)
			if err != nil {
				return err
			}
			mesh.BVH = bvh
		}
		if extra.Blobs != nil && extra.Blobs.VirtualizedGeometry != nil {
			h, err := readVirtualizedGeometry(extra.Blobs.VirtualizedGeometry, doc, bin, len(mesh.Verts))
			if err != nil {
				slog.Warn("Virtualized Geometry unavailable, using original mesh", "key", mesh.Key, "error", err)
			}
			mesh.VirtualizedGeometry = h
		}
	}
	used := make(map[string]int, len(meshes))
	for i := range meshes {
		if meshes[i].Key == "" {
			meshes[i].Key = stableMeshKey(meshes[i].Name, i, used)
		} else {
			used[meshes[i].Key]++
		}
		if meshes[i].Name == "" && i < len(doc.Meshes) {
			meshes[i].Name = doc.Meshes[i].Name
		}
	}
	return nil
}

func meshNodeName(mesh KaijuMesh) string {
	if mesh.Node.Name != "" {
		return mesh.Node.Name
	}
	return mesh.Name
}

func applyNodeTransform(node *glbNode, transform KaijuMeshNode) {
	if !matrix.Vec3Approx(transform.Position, matrix.Vec3Zero()) {
		node.Translation = vec3JSON(transform.Position)
	}
	if !matrix.Vec3Approx(transform.Scale, matrix.Vec3Zero()) &&
		!matrix.Vec3Approx(transform.Scale, matrix.Vec3One()) {
		node.Scale = vec3JSON(transform.Scale)
	}
	if !matrix.Vec3Approx(transform.Rotation, matrix.Vec3Zero()) {
		node.Rotation = quatXYZWJSON(matrix.QuaternionFromEuler(transform.Rotation))
	}
}

func kaijuNodeFromGLB(node glbNode) KaijuMeshNode {
	out := KaijuMeshNode{
		Name:  node.Name,
		Scale: matrix.Vec3One(),
	}
	if m := node.Matrix; m != nil {
		out.Position = m.ExtractPosition()
		out.Scale = m.ExtractScale()
		out.Rotation = m.ExtractRotation().ToEuler()
		return out
	}
	if node.Translation != nil && len(node.Translation) >= 3 {
		out.Position = matrix.Vec3{
			matrix.Float(node.Translation[0]),
			matrix.Float(node.Translation[1]),
			matrix.Float(node.Translation[2]),
		}
	}
	if node.Scale != nil && len(node.Scale) >= 3 {
		out.Scale = matrix.Vec3{
			matrix.Float(node.Scale[0]),
			matrix.Float(node.Scale[1]),
			matrix.Float(node.Scale[2]),
		}
	}
	if node.Rotation != nil && len(node.Rotation) >= 4 {
		out.Rotation = matrix.QuaternionFromXYZW([4]matrix.Float{
			matrix.Float(node.Rotation[0]),
			matrix.Float(node.Rotation[1]),
			matrix.Float(node.Rotation[2]),
			matrix.Float(node.Rotation[3]),
		}).ToEuler()
	}
	return out
}

func appendPadded(data []byte, pad byte) []byte {
	out := make([]byte, len(data), len(data)+3)
	copy(out, data)
	for len(out)%4 != 0 {
		out = append(out, pad)
	}
	return out
}

func appendF32(out []byte, v float32) []byte {
	return binary.LittleEndian.AppendUint32(out, math.Float32bits(v))
}

func appendU16(out []byte, v uint16) []byte {
	return binary.LittleEndian.AppendUint16(out, v)
}

func indexBytes(indexes []uint32) []byte {
	out := make([]byte, 0, len(indexes)*4)
	for _, idx := range indexes {
		out = binary.LittleEndian.AppendUint32(out, idx)
	}
	return out
}

func vertexVec2Bytes(verts []rendering.Vertex, value func(rendering.Vertex) matrix.Vec2) []byte {
	out := make([]byte, 0, len(verts)*2*4)
	for _, vert := range verts {
		v := value(vert)
		out = appendF32(out, float32(v.X()))
		out = appendF32(out, float32(v.Y()))
	}
	return out
}

func vertexVec3Bytes(verts []rendering.Vertex, value func(rendering.Vertex) matrix.Vec3) []byte {
	out := make([]byte, 0, len(verts)*3*4)
	for _, vert := range verts {
		v := value(vert)
		out = appendF32(out, float32(v.X()))
		out = appendF32(out, float32(v.Y()))
		out = appendF32(out, float32(v.Z()))
	}
	return out
}

func vertexVec4Bytes(verts []rendering.Vertex, value func(rendering.Vertex) matrix.Vec4) []byte {
	out := make([]byte, 0, len(verts)*4*4)
	for _, vert := range verts {
		v := value(vert)
		out = appendF32(out, float32(v.X()))
		out = appendF32(out, float32(v.Y()))
		out = appendF32(out, float32(v.Z()))
		out = appendF32(out, float32(v.W()))
	}
	return out
}

func vertexColorBytes(verts []rendering.Vertex) []byte {
	out := make([]byte, 0, len(verts)*4*4)
	for _, vert := range verts {
		out = appendF32(out, float32(vert.Color.R()))
		out = appendF32(out, float32(vert.Color.G()))
		out = appendF32(out, float32(vert.Color.B()))
		out = appendF32(out, float32(vert.Color.A()))
	}
	return out
}

func vertexJointBytes(verts []rendering.Vertex) ([]byte, error) {
	out := make([]byte, 0, len(verts)*4*2)
	for _, vert := range verts {
		for _, id := range vert.JointIds {
			if id < 0 || id > math.MaxUint16 {
				return nil, fmt.Errorf("joint id %d exceeds glTF UNSIGNED_SHORT", id)
			}
			out = appendU16(out, uint16(id))
		}
	}
	return out, nil
}

func vertexVec3MinMax(verts []rendering.Vertex, value func(rendering.Vertex) matrix.Vec3) (matrix.Vec3, matrix.Vec3) {
	minV := value(verts[0])
	maxV := minV
	for i := 1; i < len(verts); i++ {
		v := value(verts[i])
		minV = matrix.Vec3Min(minV, v)
		maxV = matrix.Vec3Max(maxV, v)
	}
	return minV, maxV
}

func shouldWriteSkinAttributes(k KaijuMesh) bool {
	if len(k.Joints) > 0 {
		return true
	}
	for i := range k.Verts {
		if !matrix.Vec4Approx(k.Verts[i].JointWeights, matrix.Vec4Zero()) {
			return true
		}
		for _, id := range k.Verts[i].JointIds {
			if id != 0 {
				return true
			}
		}
	}
	return false
}

func shouldWriteMorphTarget(verts []rendering.Vertex) bool {
	for i := range verts {
		if !matrix.Vec3Approx(verts[i].MorphTarget, matrix.Vec3Zero()) &&
			!matrix.Vec3Approx(verts[i].MorphTarget, verts[i].Position) {
			return true
		}
	}
	return false
}

func vec3JSON(v matrix.Vec3) []float32 {
	return []float32{float32(v.X()), float32(v.Y()), float32(v.Z())}
}

func quatXYZWJSON(q matrix.Quaternion) []float32 {
	return []float32{float32(q.X()), float32(q.Y()), float32(q.Z()), float32(q.W())}
}

func appendUniqueInt(values []int, value int) []int {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func glbSceneNodes(nodes []glbNode, meshNode int) []int {
	hasParent := make([]bool, len(nodes))
	for i := range nodes {
		for _, child := range nodes[i].Children {
			if child >= 0 && child < len(hasParent) {
				hasParent[child] = true
			}
		}
	}
	out := make([]int, 0, len(nodes))
	for i := range nodes {
		if i != meshNode && !hasParent[i] &&
			(nodes[i].Name != "" || len(nodes[i].Children) > 0) {
			out = appendUniqueInt(out, i)
		}
	}
	return appendUniqueInt(out, meshNode)
}

func glbRootNodes(nodes []glbNode) []int {
	hasParent := make([]bool, len(nodes))
	for i := range nodes {
		for _, child := range nodes[i].Children {
			if child >= 0 && child < len(hasParent) {
				hasParent[child] = true
			}
		}
	}
	out := make([]int, 0, len(nodes))
	for i := range nodes {
		if !hasParent[i] {
			out = append(out, i)
		}
	}
	return out
}

func ptrInt(v int) *int { return &v }

func animationPathString(path AnimationPathType) (string, string) {
	switch path {
	case AnimPathWeights:
		return "weights", glbTypeScalar
	case AnimPathTranslation:
		return "translation", glbTypeVec3
	case AnimPathRotation:
		return "rotation", glbTypeVec4
	case AnimPathScale:
		return "scale", glbTypeVec3
	default:
		return "", ""
	}
}

func animationInterpolationString(interpolation AnimationInterpolation) string {
	switch interpolation {
	case AnimInterpolateCubicSpline:
		return "CUBICSPLINE"
	case AnimInterpolateStep:
		return "STEP"
	default:
		return "LINEAR"
	}
}
