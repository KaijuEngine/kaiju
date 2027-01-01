/******************************************************************************/
/* gltf.go                                                                    */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package loaders

import (
	"cmp"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/gltf"
	"kaijuengine.com/rendering/loaders/gltfcodec"
	"kaijuengine.com/rendering/loaders/load_result"
)

type fullGLTF struct {
	path     string
	glTF     gltf.GLTF
	bins     [][]byte
	textures map[int32][]byte
}

type GLTFLoadOptions struct {
	// Scene selects a zero-based scene. Nil uses the default or first scene.
	Scene *int
	// AllScenes retains every mesh for asset databases with stable submesh keys.
	AllScenes bool
	Workers   int
}

func (o GLTFLoadOptions) workerCount() int {
	if o.Workers > 0 {
		return o.Workers
	}
	return max(1, runtime.GOMAXPROCS(0))
}

type gltfPrimitiveTask struct {
	Index          int
	NodeIndex      int
	MeshIndex      int
	PrimitiveIndex int
	NodeName       string
	Key            string
}

type gltfPrimitiveResult struct {
	Topology          string
	Task              gltfPrimitiveTask
	Verts             []rendering.Vertex
	MorphTargets      []load_result.MorphTarget
	AdditionalWeights [][]load_result.InfluenceSet
	Indices           []uint32
	Textures          map[string]string
	TextureBytes      map[string][]byte
	Err               error
}

type gltfAccessorView struct {
	accessor       *gltf.Accessor
	view           *gltf.BufferView
	data           []byte
	start          int
	stride         int
	componentSize  int
	componentCount int
	elementSize    int
}

func readFileGLB(file string, assetDB assets.Database) (fullGLTF, error) {
	defer tracing.NewRegion("loaders.readFileGLB").End()
	const headSize = 12
	const chunkHeadSize = 8
	g := fullGLTF{path: file}
	data, err := assetDB.Read(file)
	if err != nil {
		return g, err
	}
	if len(data) < headSize {
		return g, errors.New("invalid glb file")
	}
	magic := data[:4]
	// version := binary.LittleEndian.Uint32(data[4:8])
	// length := binary.LittleEndian.Uint32(data[8:12])
	if string(magic) != "glTF" {
		return g, errors.New("invalid glb file")
	}
	jsonData := data[headSize:]
	if len(jsonData) < 8 {
		return g, errors.New("invalid glb file")
	}
	chunkLen := binary.LittleEndian.Uint32(jsonData[:4])
	chunkType := jsonData[4:8]
	if string(chunkType) != "JSON" {
		return g, errors.New("invalid glb file")
	}
	if uint64(chunkLen)+chunkHeadSize > uint64(len(jsonData)) {
		return g, errors.New("invalid glb JSON length")
	}
	jsonData = jsonData[:chunkHeadSize+chunkLen]
	jsonStr := string(jsonData[chunkHeadSize:])
	g.glTF, err = gltf.LoadGLTF(jsonStr)
	if err != nil {
		return g, err
	}
	g.glTF.Asset.FilePath = file
	bins := data[headSize+len(jsonData):]
	if len(bins) == 0 && len(g.glTF.Buffers) == 0 {
		return g, nil
	}
	if len(bins) < chunkHeadSize {
		return g, errors.New("invalid glb file")
	}
	chunkLen = binary.LittleEndian.Uint32(bins[:4])
	chunkType = bins[4:8]
	if string(chunkType) != "BIN\000" {
		return g, errors.New("invalid glb file")
	}
	if uint64(chunkLen)+chunkHeadSize > uint64(len(bins)) {
		return g, errors.New("invalid glb BIN length")
	}
	bins = bins[chunkHeadSize : chunkHeadSize+chunkLen]
	return gltfReadBuffers(g, jsonStr, bins, assetDB)
}

func readFileGLTF(file string, assetDB assets.Database) (fullGLTF, error) {
	defer tracing.NewRegion("loaders.readFileGLTF").End()
	g := fullGLTF{path: file}
	str, err := assetDB.ReadText(file)
	if err != nil {
		return g, err
	}
	g.glTF, err = gltf.LoadGLTF(str)
	if err != nil {
		return g, err
	}
	g.glTF.Asset.FilePath = file
	return gltfReadBuffers(g, str, nil, assetDB)
}

func gltfReadBuffers(g fullGLTF, source string, bin []byte, assetDB assets.Database) (fullGLTF, error) {
	var err error
	g.bins = make([][]byte, len(g.glTF.Buffers))
	g.textures = make(map[int32][]byte)
	root := filepath.Dir(g.path)
	meshopt := slices.ContainsFunc(g.glTF.ExtensionsUsed, gltfcodec.IsMeshopt)
	for i, path := range g.glTF.Buffers {
		if path.ByteLength < 0 {
			return g, fmt.Errorf("invalid length for buffer %d", i)
		}
		if path.URI == "" {
			// Meshopt can reference a virtual fallback buffer without storage.
			// Its views are replaced before any accessor reads them.
			if meshopt && (i != 0 || bin == nil) {
				continue
			}
			if int(path.ByteLength) > len(bin) {
				return g, fmt.Errorf("buffer %d exceeds glb BIN chunk", i)
			}
			g.bins[i] = bin[:path.ByteLength]
			bin = bin[path.ByteLength:]
			continue
		}
		if strings.HasPrefix(path.URI, "data:") {
			header, body, ok := strings.Cut(path.URI, ",")
			if !ok || !strings.HasSuffix(header, ";base64") {
				return g, fmt.Errorf("invalid data URI for buffer %d", i)
			}
			g.bins[i], err = base64.StdEncoding.DecodeString(body)
			if err != nil {
				return g, err
			}
			continue
		}
		relative, err := url.PathUnescape(path.URI)
		if err != nil {
			return g, err
		}
		uri := filepath.Join(root, relative)
		if !assetDB.Exists(uri) {
			return g, errors.New("bin file (" + uri + ") does not exist")
		}
		g.bins[i], err = assetDB.Read(uri)
		if err != nil {
			return g, err
		}
	}
	if slices.ContainsFunc(g.glTF.ExtensionsUsed, gltfcodec.IsGeometryCodec) {
		// Keep the ordinary typed loader fast. Only compressed documents
		// need a writable JSON tree for rewriting accessor references.
		var doc map[string]any
		dec := json.NewDecoder(strings.NewReader(source))
		dec.UseNumber()
		if err = dec.Decode(&doc); err != nil {
			return g, err
		}
		if err = gltfcodec.DecodeGeometry(doc, &g.bins); err != nil {
			return g, err
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			return g, err
		}
		g.glTF, err = gltf.LoadGLTF(string(raw))
		if err != nil {
			return g, err
		}
		g.glTF.Asset.FilePath = g.path
	}
	if err = gltfExtractEmbeddedTextures(&g); err != nil {
		return g, err
	}
	return g, nil
}

func gltfExtractEmbeddedTextures(g *fullGLTF) error {
	for i := range g.glTF.Images {
		img := &g.glTF.Images[i]
		if img.BufferView != nil {
			if *img.BufferView < 0 || int(*img.BufferView) >= len(g.glTF.BufferViews) {
				return fmt.Errorf("image %d references invalid bufferView %d", i, *img.BufferView)
			}
			view := g.glTF.BufferViews[*img.BufferView]
			if view.Buffer < 0 || int(view.Buffer) >= len(g.bins) {
				return fmt.Errorf("image %d bufferView references invalid buffer %d", i, view.Buffer)
			}
			bin := g.bins[view.Buffer]
			end := int64(view.ByteOffset) + int64(view.ByteLength)
			if view.ByteOffset < 0 || view.ByteLength < 0 || end > int64(len(bin)) {
				return fmt.Errorf("image %d bufferView exceeds buffer bounds", i)
			}
			g.textures[int32(i)] = bin[view.ByteOffset:end]
		} else if strings.HasPrefix(img.URI, "data:") {
			header, payload, ok := strings.Cut(img.URI, ",")
			if !ok {
				return fmt.Errorf("invalid data URI for image %d", i)
			}
			var err error
			if strings.HasSuffix(header, ";base64") {
				g.textures[int32(i)], err = base64.StdEncoding.DecodeString(payload)
			} else {
				payload, err = url.PathUnescape(payload)
				g.textures[int32(i)] = []byte(payload)
			}
			if err != nil {
				return fmt.Errorf("invalid data URI for image %d: %w", i, err)
			}
		}
	}
	// A core source is the fallback for readers without Basis support.
	// Leave the encoded levels intact for device-specific transcoding.
	for i := range g.glTF.Textures {
		t := &g.glTF.Textures[i]
		if basis := t.Extensions.BasisU; basis != nil {
			if basis.Source == nil || *basis.Source < 0 || int(*basis.Source) >= len(g.glTF.Images) {
				return fmt.Errorf("texture %d has invalid KHR_texture_basisu source", i)
			}
			t.Source = *basis.Source
			if raw, ok := g.textures[t.Source]; ok {
				if _, _, _, err := gltfcodec.BasisInfo(raw); err != nil {
					return fmt.Errorf("KHR_texture_basisu image %d: %w", t.Source, err)
				}
			}
		}
	}
	return nil
}

func GLTF(path string, assetDB assets.Database) (load_result.Result, error) {
	defer tracing.NewRegion("loaders.GLTF").End()
	return GLTFWithOptions(path, assetDB, GLTFLoadOptions{})
}

func GLTFWithOptions(path string, assetDB assets.Database, opts GLTFLoadOptions) (load_result.Result, error) {
	defer tracing.NewRegion("loaders.GLTFWithOptions").End()
	if !assetDB.Exists(path) {
		return load_result.Result{}, errors.New("file does not exist")
	} else if filepath.Ext(path) == ".glb" {
		if g, err := readFileGLB(path, assetDB); err != nil {
			return load_result.Result{}, err
		} else {
			return gltfParse(&g, opts)
		}
	} else if filepath.Ext(path) == ".gltf" {
		if g, err := readFileGLTF(path, assetDB); err != nil {
			return load_result.Result{}, err
		} else {
			return gltfParse(&g, opts)
		}
	} else {
		return load_result.Result{}, errors.New("invalid file extension")
	}
}

func gltfParse(doc *fullGLTF, opts GLTFLoadOptions) (load_result.Result, error) {
	defer tracing.NewRegion("loaders.gltfParse").End()
	workers := opts.workerCount()
	res := load_result.Result{}
	roots, active, sceneErr := doc.glTF.SelectScene(opts.Scene, opts.AllScenes)
	if sceneErr != nil {
		return res, sceneErr
	}
	res.SceneRoots = roots
	for _, scene := range doc.glTF.Scenes {
		res.SceneNames = append(res.SceneNames, scene.Name)
	}
	res.TextureBytes = make(map[string][]byte)
	res.Nodes = make([]load_result.Node, len(doc.glTF.Nodes))
	for i := range res.Nodes {
		res.Nodes[i].Parent = -1
		res.Nodes[i].Attributes = make(map[string]any)
	}
	tasks := make([]gltfPrimitiveTask, 0)
	for i := range doc.glTF.Nodes {
		n := &doc.glTF.Nodes[i]
		res.Nodes[i].Id = int32(i)
		res.Nodes[i].Name = n.Name
		res.Nodes[i].Attributes = n.Extras
		for j := range n.Children {
			cid := n.Children[j]
			if cid < 0 || int(cid) >= len(res.Nodes) {
				return res, fmt.Errorf("node %d references invalid child %d", i, cid)
			}
			res.Nodes[cid].Parent = i
		}
		if err := doc.glTF.ResolveNode(i, &res.Nodes[i]); err != nil {
			return res, err
		}
		res.Nodes[i].InScene = active[i]
		if !active[i] {
			continue
		}
		if n.Extensions.Instances != nil {
			instances, err := GLTFInstances(&doc.glTF, doc.bins, i)
			if err != nil {
				return res, err
			}
			res.Nodes[i].Instances = instances
		}
		if n.Mesh == nil {
			continue
		}
		if int(*n.Mesh) < 0 || int(*n.Mesh) >= len(doc.glTF.Meshes) {
			return res, fmt.Errorf("node %d references invalid mesh %d", i, *n.Mesh)
		}
		m := &doc.glTF.Meshes[*n.Mesh]
		for p := range m.Primitives {
			key := fmt.Sprintf("%s/%s", doc.path, m.Name)
			if p > 0 {
				key += fmt.Sprintf("_%d", p+1)
			}
			tasks = append(tasks, gltfPrimitiveTask{
				Index:          len(tasks),
				NodeIndex:      i,
				MeshIndex:      int(*n.Mesh),
				PrimitiveIndex: p,
				NodeName:       n.Name,
				Key:            key,
			})
		}
	}
	if err := gltfReadSkins(doc, &res); err != nil {
		return res, err
	}
	meshResults := gltfReadPrimitiveTasks(doc, tasks, workers)
	for i := range meshResults {
		if meshResults[i].Err != nil {
			return res, meshResults[i].Err
		}
		for key, bytes := range meshResults[i].TextureBytes {
			res.TextureBytes[key] = bytes
		}
		task := meshResults[i].Task
		res.Add(task.NodeName, task.Key, meshResults[i].Verts,
			meshResults[i].Indices, meshResults[i].Textures, &res.Nodes[task.NodeIndex])
		loadedMesh := &res.Meshes[len(res.Meshes)-1]
		loadedMesh.Topology = meshResults[i].Topology
		sourceName := doc.glTF.Meshes[task.MeshIndex].Name
		loadedMesh.SourceMeshName = &sourceName
		loadedMesh.MorphTargets = meshResults[i].MorphTargets
		_, loadedMesh.HasUV1 = doc.glTF.Meshes[task.MeshIndex].Primitives[task.PrimitiveIndex].Attributes[gltf.TEXCOORD_1]
		loadedMesh.AdditionalWeights = meshResults[i].AdditionalWeights
		if skin := doc.glTF.Nodes[task.NodeIndex].Skin; skin != nil {
			loadedMesh.Skin = &res.Skins[*skin]
		}
		loadedMesh.MaterialAlphaMode, loadedMesh.MaterialAlphaCutoff, loadedMesh.MaterialDoubleSided =
			gltfPrimitiveMaterial(doc, task.MeshIndex, task.PrimitiveIndex)
	}
	var err error
	// Preserve source node indices for skins, but exclude animation channels
	// that belong only to another scene.
	if !opts.AllScenes && len(doc.glTF.Scenes) > 0 {
		clips := slices.Clone(doc.glTF.Animations)
		for i := range clips {
			clips[i].Channels = slices.DeleteFunc(slices.Clone(clips[i].Channels), func(c gltf.AnimationChannel) bool {
				id := c.Target.Node
				return id >= 0 && int(id) < len(active) && !active[id]
			})
		}
		doc.glTF.Animations = slices.DeleteFunc(clips, func(a gltf.Animation) bool { return len(a.Channels) == 0 })
	}
	res.Animations, err = gltfReadAnimations(doc, workers)
	if err != nil {
		return res, err
	}
	for i := range doc.glTF.Animations {
		for j := range doc.glTF.Animations[i].Channels {
			nid := doc.glTF.Animations[i].Channels[j].Target.Node
			if nid < 0 || int(nid) >= len(res.Nodes) {
				return res, fmt.Errorf("animation %d channel %d references invalid node %d", i, j, nid)
			}
			res.Nodes[nid].IsAnimated = true
			p := res.Nodes[nid].Parent
			for p >= 0 {
				res.Nodes[p].IsAnimated = true
				p = res.Nodes[p].Parent
			}
		}
	}
	return res, nil
}

func gltfPrimitiveMaterial(doc *fullGLTF, meshIndex, primitiveIndex int) (string, matrix.Float, bool) {
	const defaultAlphaCutoff = matrix.Float(0.5)
	if meshIndex < 0 || meshIndex >= len(doc.glTF.Meshes) ||
		primitiveIndex < 0 || primitiveIndex >= len(doc.glTF.Meshes[meshIndex].Primitives) {
		return "OPAQUE", defaultAlphaCutoff, false
	}
	materialIndex := doc.glTF.Meshes[meshIndex].Primitives[primitiveIndex].Material
	if materialIndex == nil || *materialIndex < 0 || int(*materialIndex) >= len(doc.glTF.Materials) {
		return "OPAQUE", defaultAlphaCutoff, false
	}
	material := &doc.glTF.Materials[*materialIndex]
	alphaMode := material.AlphaMode
	if alphaMode == "" {
		alphaMode = "OPAQUE"
	}
	alphaCutoff := defaultAlphaCutoff
	if material.AlphaCutoff != nil {
		alphaCutoff = matrix.Float(*material.AlphaCutoff)
	}
	return alphaMode, alphaCutoff, material.DoubleSided
}

func gltfAttr(primitive gltf.Primitive, cmp string) (uint32, bool) {
	defer tracing.NewRegion("loaders.gltfAttr").End()
	idx, ok := primitive.Attributes[cmp]
	return idx, ok
}

func gltfViewBytes(doc *fullGLTF, view *gltf.BufferView) []byte {
	defer tracing.NewRegion("loaders.gltfViewBytes").End()
	return doc.bins[view.Buffer][view.ByteOffset : view.ByteOffset+view.ByteLength]
}

func gltfAccessor(doc *fullGLTF, index int32) (gltfAccessorView, error) {
	if index < 0 || int(index) >= len(doc.glTF.Accessors) {
		return gltfAccessorView{}, fmt.Errorf("invalid accessor index %d", index)
	}
	a := &doc.glTF.Accessors[index]
	if a.Sparse == nil && a.BufferView >= 0 {
		return gltfBufferAccessor(doc, index, a)
	}
	return gltfSparseAccessor(doc, index, a)
}

func gltfBufferAccessor(doc *fullGLTF, index int32, acc *gltf.Accessor) (gltfAccessorView, error) {
	if acc.BufferView < 0 || int(acc.BufferView) >= len(doc.glTF.BufferViews) {
		return gltfAccessorView{}, fmt.Errorf("accessor %d references invalid buffer view %d", index, acc.BufferView)
	}
	view := &doc.glTF.BufferViews[acc.BufferView]
	if view.Buffer < 0 || int(view.Buffer) >= len(doc.bins) {
		return gltfAccessorView{}, fmt.Errorf("buffer view %d references invalid buffer %d", acc.BufferView, view.Buffer)
	}
	if acc.Count < 0 || view.ByteOffset < 0 || view.ByteLength < 0 || acc.ByteOffset < 0 || view.ByteStride < 0 {
		return gltfAccessorView{}, fmt.Errorf("accessor %d has negative sizing metadata", index)
	}
	componentSize, err := gltfComponentSize(acc.ComponentType)
	if err != nil {
		return gltfAccessorView{}, err
	}
	componentCount, err := gltfAccessorComponentCount(acc.Type)
	if err != nil {
		return gltfAccessorView{}, err
	}
	elementSize := gltfElementSize(acc.Type, componentSize, componentCount)
	stride := elementSize
	if view.ByteStride > 0 {
		stride = int(view.ByteStride)
	}
	if stride < elementSize {
		return gltfAccessorView{}, fmt.Errorf("accessor %d stride %d is smaller than element size %d", index, stride, elementSize)
	}
	data := doc.bins[view.Buffer]
	start := int64(view.ByteOffset) + int64(acc.ByteOffset)
	viewStart := int64(view.ByteOffset)
	viewEnd := viewStart + int64(view.ByteLength)
	if start < viewStart || start > viewEnd || viewEnd > int64(len(data)) {
		return gltfAccessorView{}, fmt.Errorf("accessor %d byte range exceeds buffer", index)
	}
	if acc.Count > 0 {
		lastEnd := start + int64(acc.Count-1)*int64(stride) + int64(elementSize)
		if lastEnd > viewEnd || lastEnd > int64(len(data)) {
			return gltfAccessorView{}, fmt.Errorf("accessor %d element range exceeds buffer view", index)
		}
	}
	return gltfAccessorView{
		accessor:       acc,
		view:           view,
		data:           data,
		start:          int(start),
		stride:         stride,
		componentSize:  componentSize,
		componentCount: componentCount,
		elementSize:    elementSize,
	}, nil
}

func gltfPrimitiveAccessor(doc *fullGLTF, primitive gltf.Primitive, semantic string) (gltfAccessorView, bool, error) {
	idx, ok := gltfAttr(primitive, semantic)
	if !ok {
		return gltfAccessorView{}, false, nil
	}
	acc, err := gltfAccessor(doc, int32(idx))
	return acc, true, err
}

func gltfRequiredPrimitiveAccessor(doc *fullGLTF, primitive gltf.Primitive, semantic string) (gltfAccessorView, error) {
	acc, ok, err := gltfPrimitiveAccessor(doc, primitive, semantic)
	if err != nil {
		return gltfAccessorView{}, err
	}
	if !ok {
		return gltfAccessorView{}, fmt.Errorf("missing required glTF attribute %s", semantic)
	}
	return acc, nil
}

func gltfValidateAccessor(acc gltfAccessorView, componentType gltf.ComponentType, accessorType gltf.AccessorType, name string) error {
	if acc.accessor.ComponentType != componentType || acc.accessor.Type != accessorType {
		return fmt.Errorf("%s accessor must be %s/%d", name, accessorType, componentType)
	}
	return nil
}

func gltfValidateAccessorCount(acc gltfAccessorView, count int32, name string) error {
	if acc.accessor.Count != count {
		return fmt.Errorf("%s accessor count %d does not match position count %d", name, acc.accessor.Count, count)
	}
	return nil
}

func gltfComponentSize(componentType gltf.ComponentType) (int, error) {
	switch componentType {
	case gltf.BYTE, gltf.UNSIGNED_BYTE:
		return 1, nil
	case gltf.SHORT, gltf.UNSIGNED_SHORT:
		return 2, nil
	case gltf.UNSIGNED_INT, gltf.FLOAT:
		return 4, nil
	default:
		return 0, fmt.Errorf("invalid glTF component type %d", componentType)
	}
}

func gltfAccessorComponentCount(accessorType gltf.AccessorType) (int, error) {
	switch accessorType {
	case gltf.SCALAR:
		return 1, nil
	case gltf.VEC2:
		return 2, nil
	case gltf.VEC3:
		return 3, nil
	case gltf.VEC4:
		return 4, nil
	case gltf.MAT2:
		return 4, nil
	case gltf.MAT3:
		return 9, nil
	case gltf.MAT4:
		return 16, nil
	default:
		return 0, fmt.Errorf("invalid glTF accessor type %q", accessorType)
	}
}

func (a gltfAccessorView) componentBytes(element, component int) []byte {
	offset := a.start + element*a.stride + component*a.componentSize
	if a.elementSize != a.componentCount*a.componentSize {
		rows := 2
		if a.accessor.Type == gltf.MAT3 {
			rows = 3
		}
		offset += (component / rows) * (a.elementSize/rows - rows*a.componentSize)
	}
	return a.data[offset : offset+a.componentSize]
}

func (a gltfAccessorView) float(element, component int) matrix.Float {
	bytes := a.componentBytes(element, component)
	return matrix.Float(math.Float32frombits(binary.LittleEndian.Uint32(bytes)))
}

func (a gltfAccessorView) normalizedFloat(element, component int) matrix.Float {
	bytes := a.componentBytes(element, component)
	switch a.accessor.ComponentType {
	case gltf.BYTE:
		return max(matrix.Float(int8(bytes[0]))/127, -1)
	case gltf.UNSIGNED_BYTE:
		return matrix.Float(bytes[0]) / 255
	case gltf.SHORT:
		return max(matrix.Float(int16(binary.LittleEndian.Uint16(bytes)))/32767, -1)
	case gltf.UNSIGNED_SHORT:
		return matrix.Float(binary.LittleEndian.Uint16(bytes)) / 65535
	case gltf.FLOAT:
		return matrix.Float(math.Float32frombits(binary.LittleEndian.Uint32(bytes)))
	default:
		return 0
	}
}

func (a gltfAccessorView) int32(element, component int) int32 {
	bytes := a.componentBytes(element, component)
	switch a.accessor.ComponentType {
	case gltf.BYTE:
		return int32(int8(bytes[0]))
	case gltf.UNSIGNED_BYTE:
		return int32(bytes[0])
	case gltf.SHORT:
		return int32(int16(binary.LittleEndian.Uint16(bytes)))
	case gltf.UNSIGNED_SHORT:
		return int32(binary.LittleEndian.Uint16(bytes))
	case gltf.UNSIGNED_INT:
		return int32(binary.LittleEndian.Uint32(bytes))
	default:
		return 0
	}
}

func (a gltfAccessorView) uint32(element, component int) uint32 {
	bytes := a.componentBytes(element, component)
	switch a.accessor.ComponentType {
	case gltf.BYTE, gltf.UNSIGNED_BYTE:
		return uint32(bytes[0])
	case gltf.SHORT, gltf.UNSIGNED_SHORT:
		return uint32(binary.LittleEndian.Uint16(bytes))
	case gltf.UNSIGNED_INT:
		return binary.LittleEndian.Uint32(bytes)
	default:
		return 0
	}
}

func gltfParallelFor(count, workers, minItemsPerWorker int, work func(from, to int)) {
	if count <= 0 {
		return
	}
	if workers <= 1 || count < minItemsPerWorker {
		work(0, count)
		return
	}
	workerCount := min(workers, count/minItemsPerWorker)
	if workerCount <= 1 {
		work(0, count)
		return
	}
	group := sync.WaitGroup{}
	group.Add(workerCount)
	for i := 0; i < workerCount; i++ {
		from := i * count / workerCount
		to := (i + 1) * count / workerCount
		go func() {
			defer group.Done()
			work(from, to)
		}()
	}
	group.Wait()
}

func gltfReadPrimitiveTasks(doc *fullGLTF, tasks []gltfPrimitiveTask, workers int) []gltfPrimitiveResult {
	results := make([]gltfPrimitiveResult, len(tasks))
	if len(tasks) == 0 {
		return results
	}
	workers = max(1, workers)
	taskWorkers := min(workers, len(tasks))
	chunkWorkers := max(1, workers/taskWorkers)
	if taskWorkers <= 1 {
		for i := range tasks {
			results[i] = gltfReadPrimitiveTask(doc, tasks[i], workers)
		}
		return results
	}
	jobs := make(chan int)
	group := sync.WaitGroup{}
	group.Add(taskWorkers)
	for range taskWorkers {
		go func() {
			defer group.Done()
			for idx := range jobs {
				results[idx] = gltfReadPrimitiveTask(doc, tasks[idx], chunkWorkers)
			}
		}()
	}
	for i := range tasks {
		jobs <- i
	}
	close(jobs)
	group.Wait()
	return results
}

func gltfReadPrimitiveTask(doc *fullGLTF, task gltfPrimitiveTask, workers int) gltfPrimitiveResult {
	mesh := &doc.glTF.Meshes[task.MeshIndex]
	prim := &mesh.Primitives[task.PrimitiveIndex]
	mode := 4
	if prim.Mode != nil {
		mode = int(*prim.Mode)
	}
	topology, err := gltf.Topology(mode)
	if err != nil {
		return gltfPrimitiveResult{Task: task, Err: err}
	}
	verts, err := gltfReadMeshVerts(mesh, doc, task.PrimitiveIndex, workers)
	if err != nil {
		return gltfPrimitiveResult{Task: task, Err: err}
	}
	indices, err := gltfReadMeshIndices(doc, prim.Indices, len(verts), workers)
	if err != nil {
		return gltfPrimitiveResult{Task: task, Err: err}
	}
	indices, err = gltf.ListIndices(mode, indices)
	if err != nil {
		return gltfPrimitiveResult{Task: task, Err: err}
	}
	extra, err := gltfReadInfluences(doc, task, verts)
	if err != nil {
		return gltfPrimitiveResult{Task: task, Err: err}
	}
	targets, err := gltfReadMeshMorphTargets(doc, task, verts, workers)
	if err != nil {
		return gltfPrimitiveResult{Task: task, Err: err}
	}
	if _, hasNormals := prim.Attributes[gltf.NORMAL]; !hasNormals && topology == "" {
		if prim.Indices != nil || mode != 4 {
			for s, set := range extra {
				flat := make([]load_result.InfluenceSet, len(indices))
				for j, k := range indices {
					flat[j] = set[k]
				}
				extra[s] = flat
			}
			for i := range targets {
				t := &targets[i]
				t.Positions = gltfExpandDeltas(t.Positions, indices)
				t.Normals = gltfExpandDeltas(t.Normals, indices)
				t.Tangents = gltfExpandDeltas(t.Tangents, indices)
				t.UV0 = gltfExpandDeltas(t.UV0, indices)
				t.UV1 = gltfExpandDeltas(t.UV1, indices)
			}
		}
		verts = gltfApplyFlatNormals(verts, indices, prim.Indices != nil || mode != 4)
	}
	if _, ok := prim.Attributes[gltf.TANGENT]; !ok && topology == "" {
		gltfGenerateTangents(doc, prim, verts, indices)
	}
	textures, textureBytes := gltfReadMeshTextures(mesh, doc, task.PrimitiveIndex)
	return gltfPrimitiveResult{
		Task:              task,
		Topology:          topology,
		Verts:             verts,
		MorphTargets:      targets,
		AdditionalWeights: extra,
		Indices:           indices,
		Textures:          textures,
		TextureBytes:      textureBytes,
	}
}

func gltfTextureKey(doc *fullGLTF, imageIdx int32, texType string) (string, bool) {
	if imageIdx < 0 || int(imageIdx) >= len(doc.glTF.Images) {
		return "", false
	}
	if _, ok := doc.textures[imageIdx]; ok {
		return "embedded_" + strconv.FormatInt(int64(imageIdx), 10) + "_" + texType, true
	}
	img := doc.glTF.Images[imageIdx]
	if img.URI == "" {
		return "", false
	}
	uri, err := url.PathUnescape(img.URI)
	if err != nil {
		uri = img.URI
	}
	return filepath.ToSlash(filepath.Join(filepath.Dir(doc.path), uri)), false
}

func gltfReadMeshVerts(mesh *gltf.Mesh, doc *fullGLTF, primitive int, workers int) ([]rendering.Vertex, error) {
	defer tracing.NewRegion("loaders.gltfReadMeshVerts").End()
	prim := mesh.Primitives[primitive]
	pos, err := gltfRequiredPrimitiveAccessor(doc, prim, gltf.POSITION)
	if err != nil {
		return []rendering.Vertex{}, err
	}
	nml, hasNml, err := gltfPrimitiveAccessor(doc, prim, gltf.NORMAL)
	if err != nil {
		return []rendering.Vertex{}, err
	}
	// glTF ignores supplied tangents when normals are implicitly flat.
	var tan gltfAccessorView
	var hasTan bool
	if hasNml {
		tan, hasTan, err = gltfPrimitiveAccessor(doc, prim, gltf.TANGENT)
		if err != nil {
			return []rendering.Vertex{}, err
		}
	}
	tex0, hasTex0, err := gltfPrimitiveAccessor(doc, prim, gltf.TEXCOORD_0)
	if err != nil {
		return []rendering.Vertex{}, err
	}
	tex1, hasTex1, err := gltfPrimitiveAccessor(doc, prim, gltf.TEXCOORD_1)
	if err != nil {
		return []rendering.Vertex{}, err
	}
	col0, hasCol0, err := gltfPrimitiveAccessor(doc, prim, gltf.COLOR_0)
	if err != nil {
		return []rendering.Vertex{}, err
	}
	vertCount := pos.accessor.Count
	if !(vertCount > 0) {
		return []rendering.Vertex{}, errors.New("vertCount <= 0")
	}
	if err = gltfValidateAttribute(doc, pos.accessor, gltf.POSITION, false); err != nil {
		return []rendering.Vertex{}, err
	}
	if hasNml {
		if err = gltfValidateAttribute(doc, nml.accessor, gltf.NORMAL, false); err != nil {
			return []rendering.Vertex{}, err
		}
		if err = gltfValidateAccessorCount(nml, vertCount, "normal"); err != nil {
			return []rendering.Vertex{}, err
		}
	}
	if hasTan {
		if err = gltfValidateAttribute(doc, tan.accessor, gltf.TANGENT, false); err != nil {
			return []rendering.Vertex{}, err
		}
		if err = gltfValidateAccessorCount(tan, vertCount, "tangent"); err != nil {
			return []rendering.Vertex{}, err
		}
	}
	if hasTex0 {
		if err = gltfValidateAttribute(doc, tex0.accessor, gltf.TEXCOORD_0, false); err != nil {
			return []rendering.Vertex{}, err
		}
		if err = gltfValidateAccessorCount(tex0, vertCount, "texcoord0"); err != nil {
			return []rendering.Vertex{}, err
		}
	}
	if hasTex1 {
		if err = gltfValidateAttribute(doc, tex1.accessor, gltf.TEXCOORD_1, false); err != nil {
			return []rendering.Vertex{}, err
		}
		if err = gltfValidateAccessorCount(tex1, vertCount, "texcoord1"); err != nil {
			return []rendering.Vertex{}, err
		}
	}
	if hasCol0 {
		validComponent := col0.accessor.ComponentType == gltf.FLOAT ||
			col0.accessor.ComponentType == gltf.UNSIGNED_BYTE ||
			col0.accessor.ComponentType == gltf.UNSIGNED_SHORT
		if !validComponent || (col0.accessor.Type != gltf.VEC3 && col0.accessor.Type != gltf.VEC4) {
			return []rendering.Vertex{}, errors.New("COLOR_0 must be FLOAT, normalized UNSIGNED_BYTE, or normalized UNSIGNED_SHORT VEC3/VEC4")
		}
		if col0.accessor.ComponentType != gltf.FLOAT && !col0.accessor.Normalized {
			return []rendering.Vertex{}, errors.New("integer COLOR_0 accessors must be normalized")
		}
		if err = gltfValidateAccessorCount(col0, vertCount, "color0"); err != nil {
			return []rendering.Vertex{}, err
		}
	}
	vertData := make([]rendering.Vertex, vertCount)
	vertColor := matrix.ColorWhite()
	if prim.Material != nil && *prim.Material >= 0 && int(*prim.Material) < len(doc.glTF.Materials) {
		mat := doc.glTF.Materials[*prim.Material]
		// Studio applies the factor in the editable graph, including when
		// a variant replaces the default material on the same geometry.
		extras, _ := doc.glTF.Extras.(map[string]any)
		kaiju, _ := extras["kaiju"].(map[string]any)
		studio, _ := kaiju["studioFactors"].(bool)
		// Projects imported before Studio conversion retain their native
		// material assignments. These still expect the tint on the vertex.
		legacy, _ := kaiju["legacyTint"].(map[string]any)
		if factor := mat.PBRMetallicRoughness.BaseColorFactor; factor != nil {
			if !studio || (len(legacy) > 0 && legacy[fmt.Sprint(*prim.Material)] == true) {
				vertColor = *factor
			}
		}
	}
	gltfParallelFor(int(vertCount), workers, 8192, func(from, to int) {
		for i := from; i < to; i++ {
			vertData[i].Position = pos.attributeVec3(i)
			vertData[i].Color = vertColor
			vertData[i].MorphTarget = vertData[i].Position
			if hasNml {
				vertData[i].Normal = nml.attributeVec3(i)
			}
			if hasTan {
				vertData[i].Tangent = tan.attributeVec3(i).AsVec4WithW(tan.attributeFloat(i, 3))
			} else {
				vertData[i].Tangent = matrix.Vec4Zero()
			}
			if hasTex0 {
				// The sampler wraps after interpolation. Wrapping individual
				// vertices breaks tiled textures and custom UV attributes.
				vertData[i].UV0 = tex0.attributeVec2(i)
			} else {
				vertData[i].UV0 = matrix.Vec2Zero()
			}
			if hasTex1 {
				vertData[i].MorphTarget = matrix.Vec3{tex1.attributeFloat(i, 0), tex1.attributeFloat(i, 1), 0}
			}
			if hasCol0 {
				alpha := matrix.Float(1)
				if col0.componentCount >= 4 {
					alpha = col0.normalizedFloat(i, 3)
				}
				vertData[i].Color = matrix.Color{
					float32(col0.normalizedFloat(i, 0)),
					float32(col0.normalizedFloat(i, 1)),
					float32(col0.normalizedFloat(i, 2)),
					float32(alpha),
				}
			}
		}
	})
	return vertData, nil
}

func gltfReadMeshIndices(doc *fullGLTF, idx *int32, vertCount, workers int) ([]uint32, error) {
	defer tracing.NewRegion("loaders.gltfReadMeshIndices").End()
	if idx == nil {
		// Without indices the vertices are drawn in order.
		sequential := make([]uint32, vertCount)
		for i := range sequential {
			sequential[i] = uint32(i)
		}
		return sequential, nil
	}
	acc, err := gltfAccessor(doc, *idx)
	if err != nil {
		return []uint32{}, err
	}
	if acc.accessor.Type != gltf.SCALAR {
		return []uint32{}, errors.New("index accessor must be SCALAR")
	}
	if acc.accessor.ComponentType != gltf.UNSIGNED_BYTE &&
		acc.accessor.ComponentType != gltf.UNSIGNED_SHORT &&
		acc.accessor.ComponentType != gltf.UNSIGNED_INT {
		return []uint32{}, errors.New("index accessor must use an unsigned integer component type")
	}
	if !(acc.accessor.Count > 0) {
		return []uint32{}, errors.New("indicesCount > 0")
	}
	convertedIndices := make([]uint32, acc.accessor.Count)
	gltfParallelFor(int(acc.accessor.Count), workers, 16384, func(from, to int) {
		for i := from; i < to; i++ {
			convertedIndices[i] = acc.uint32(i, 0)
		}
	})
	for _, index := range convertedIndices {
		if index >= uint32(vertCount) {
			return nil, fmt.Errorf("glTF index %d out of range for %d vertices", index, vertCount)
		}
	}
	return convertedIndices, nil
}

func gltfApplyFlatNormals(verts []rendering.Vertex, indices []uint32, indexed bool) []rendering.Vertex {
	// Non-indexed triangles already own their corners. Indexed triangles
	// need separate copies so adjacent faces can have different normals.
	if indexed {
		flat := make([]rendering.Vertex, len(indices))
		for i, index := range indices {
			flat[i] = verts[index]
			indices[i] = uint32(i)
		}
		verts = flat
	}
	for i := 0; i < len(verts); i += 3 {
		face := verts[i : i+3]
		// VertexFaceNormal's absolute tolerance discards small faces in
		// meter-based glTF assets. Only normalize a finite, nonzero length.
		a := face[1].Position.Subtract(face[0].Position)
		b := face[2].Position.Subtract(face[0].Position)
		cross := a.Cross(b)
		normal := matrix.Vec3Zero()
		if length := cross.Length(); length > 0 && !matrix.IsInf(length, 0) {
			normal = cross.Scale(1 / length)
		}
		for j := range face {
			face[j].Normal = normal
		}
	}
	return verts
}

func gltfReadMeshTextures(mesh *gltf.Mesh, doc *fullGLTF, primitive int) (map[string]string, map[string][]byte) {
	defer tracing.NewRegion("loaders.gltfReadMeshTextures").End()
	textures := make(map[string]string)
	textureBytes := make(map[string][]byte)
	if len(doc.glTF.Materials) == 0 || mesh.Primitives[primitive].Material == nil {
		return textures, textureBytes
	}
	if *mesh.Primitives[primitive].Material < 0 ||
		int(*mesh.Primitives[primitive].Material) >= len(doc.glTF.Materials) {
		return textures, textureBytes
	}
	resolver := func(textureIndex int32, texType string) string {
		if textureIndex < 0 || int(textureIndex) >= len(doc.glTF.Textures) {
			return ""
		}
		srcIdx := doc.glTF.Textures[textureIndex].Source
		key, embedded := gltfTextureKey(doc, srcIdx, texType)
		if embedded {
			textureBytes[key] = doc.textures[srcIdx]
		}
		return key
	}
	addTexture := func(slot string, texture *gltf.TextureId, texType string) {
		if texture == nil {
			return
		}
		key := resolver(texture.Index, texType)
		if key != "" {
			textures[slot] = key
		}
	}
	mat := doc.glTF.Materials[*mesh.Primitives[primitive].Material]
	addTexture("baseColor", mat.PBRMetallicRoughness.BaseColorTexture, "baseColor")
	addTexture("metallicRoughness", mat.PBRMetallicRoughness.MetallicRoughnessTexture, "metallicRoughness")
	addTexture("normal", mat.NormalTexture, "normal")
	addTexture("occlusion", mat.OcclusionTexture, "occlusion")
	addTexture("emissive", mat.EmissiveTexture, "emissive")
	return textures, textureBytes
}

func gltfReadAnimations(doc *fullGLTF, workers int) ([]load_result.Animation, error) {
	defer tracing.NewRegion("loaders.gltfReadAnimations").End()
	anims := make([]load_result.Animation, len(doc.glTF.Animations))
	var firstErr error
	errMutex := sync.Mutex{}
	gltfParallelFor(len(doc.glTF.Animations), workers, 1, func(from, to int) {
		for i := from; i < to; i++ {
			anim, err := gltfReadAnimation(doc, i)
			if err != nil {
				errMutex.Lock()
				if firstErr == nil {
					firstErr = err
				}
				errMutex.Unlock()
				continue
			}
			anims[i] = anim
		}
	})
	if firstErr != nil {
		return nil, firstErr
	}
	return anims, nil
}

func gltfReadAnimation(doc *fullGLTF, index int) (load_result.Animation, error) {
	a := &doc.glTF.Animations[index]
	frameAt := make(map[matrix.Float]int)
	anim := load_result.Animation{
		Name:   a.Name,
		Frames: make([]load_result.AnimKeyFrame, 0),
	}
	for j := range a.Channels {
		c := a.Channels[j]
		if c.Sampler < 0 || int(c.Sampler) >= len(a.Samplers) {
			return anim, fmt.Errorf("animation %d channel %d references invalid sampler %d", index, j, c.Sampler)
		}
		sampler := &a.Samplers[c.Sampler]
		inAcc, err := gltfAccessor(doc, sampler.Input)
		if err != nil {
			return anim, err
		}
		outAcc, err := gltfAccessor(doc, sampler.Output)
		if err != nil {
			return anim, err
		}
		if err = gltfValidateAccessor(inAcc, gltf.FLOAT, gltf.SCALAR, "animation input"); err != nil {
			return anim, err
		}
		boneTemplate := load_result.AnimBone{
			PathType:      c.Target.Path(),
			Interpolation: sampler.Interpolation(),
			NodeIndex:     int(c.Target.Node),
		}
		width := 1
		switch boneTemplate.PathType {
		case load_result.AnimPathTranslation, load_result.AnimPathScale:
			if err = gltfValidateAccessor(outAcc, gltf.FLOAT, gltf.VEC3, "animation output"); err != nil {
				return anim, err
			}
		case load_result.AnimPathRotation:
			if err = gltfNormalizedOutput(outAcc, gltf.VEC4, "rotation"); err != nil {
				return anim, err
			}
		case load_result.AnimPathWeights:
			if err = gltfNormalizedOutput(outAcc, gltf.SCALAR, "weight"); err != nil {
				return anim, err
			}
			width = gltfTargetCount(doc, c.Target.Node)
			if width == 0 {
				return anim, fmt.Errorf("animation %d channel %d targets a node without morphs", index, j)
			}
		default:
			continue
		}
		if boneTemplate.Interpolation == load_result.AnimInterpolateInvalid {
			return anim, fmt.Errorf("animation %d channel %d has invalid interpolation %q", index, j, sampler.InterpolationStr)
		}
		cubic := boneTemplate.Interpolation == load_result.AnimInterpolateCubicSpline
		want := int64(inAcc.accessor.Count)
		if cubic {
			if want < 2 {
				return anim, fmt.Errorf("animation %d channel %d needs at least two cubic keys", index, j)
			}
			want *= 3
		}
		want *= int64(width)
		if want == 0 || int64(outAcc.accessor.Count) != want {
			return anim, fmt.Errorf("animation %d channel %d has %d output values, expected %d", index, j, outAcc.accessor.Count, want)
		}
		previous := matrix.Float(-1)
		for k := 0; k < int(inAcc.accessor.Count); k++ {
			time := inAcc.float(k, 0)
			if !(time >= 0 && time > previous) || matrix.IsInf(time, 0) {
				return anim, fmt.Errorf("animation %d channel %d has invalid time at key %d", index, j, k)
			}
			previous = time
			bone := boneTemplate
			if bone.PathType == load_result.AnimPathWeights {
				key, err := gltfWeightKey(outAcc, k, width, cubic)
				if err != nil {
					return anim, err
				}
				bone.Weights = key
			} else if cubic {
				// glTF packs three vectors per key, including unused endpoint tangents.
				bone.Tangents = &load_result.AnimTangents{
					In:  gltfAnimationValue(outAcc, 3*k),
					Out: gltfAnimationValue(outAcc, 3*k+2),
				}
				bone.Data = gltfAnimationValue(outAcc, 3*k+1)
				if !finiteAnimationVector(bone.Tangents.In) || !finiteAnimationVector(bone.Tangents.Out) {
					return anim, fmt.Errorf("animation %d channel %d key %d has non-finite tangents", index, j, k)
				}
			} else {
				bone.Data = gltfAnimationValue(outAcc, k)
			}
			if !finiteAnimationVector(bone.Data) {
				return anim, fmt.Errorf("animation %d channel %d key %d has non-finite value", index, j, k)
			}
			frameIndex, ok := frameAt[time]
			if !ok {
				frameIndex = len(anim.Frames)
				frameAt[time] = frameIndex
				anim.Frames = append(anim.Frames, load_result.AnimKeyFrame{Time: float32(time)})
			}
			frame := &anim.Frames[frameIndex]
			frame.Bones = append(frame.Bones, bone)
		}
	}
	if len(anim.Frames) == 0 {
		return anim, nil
	}
	// Frame.Time stores the interval to the next key. Preserve an initial
	// delay even when every channel starts after the clip origin.
	if _, ok := frameAt[0]; !ok {
		anim.Frames = append(anim.Frames, load_result.AnimKeyFrame{})
	}
	slices.SortFunc(anim.Frames, func(a, b load_result.AnimKeyFrame) int {
		return cmp.Compare(a.Time, b.Time)
	})
	for j := range anim.Frames[:len(anim.Frames)-1] {
		anim.Frames[j].Time = anim.Frames[j+1].Time - anim.Frames[j].Time
	}
	anim.Frames[len(anim.Frames)-1].Time = 0
	return anim, nil
}

// Core glTF permits normalized byte and short outputs for rotations and
// weights, independent of KHR_mesh_quantization on the vertex data.
func gltfNormalizedOutput(acc gltfAccessorView, typ gltf.AccessorType, path string) error {
	a := acc.accessor
	if a.Type == typ {
		switch a.ComponentType {
		case gltf.FLOAT:
			if !a.Normalized {
				return nil
			}
		case gltf.BYTE, gltf.UNSIGNED_BYTE, gltf.SHORT, gltf.UNSIGNED_SHORT:
			if a.Normalized {
				return nil
			}
		}
	}
	return fmt.Errorf("%s output must be %s with float or normalized byte/short components", path, typ)
}

func gltfAnimationValue(acc gltfAccessorView, index int) matrix.Vec4 {
	v := matrix.Vec4{acc.normalizedFloat(index, 0), acc.normalizedFloat(index, 1), acc.normalizedFloat(index, 2)}
	if acc.componentCount == 4 {
		v[3] = acc.normalizedFloat(index, 3)
		return matrix.Vec4(matrix.QuaternionFromXYZW(v))
	}
	return v
}

func finiteAnimationVector(v matrix.Vec4) bool {
	for _, x := range v {
		if matrix.IsNaN(x) || matrix.IsInf(x, 0) {
			return false
		}
	}
	return true
}
