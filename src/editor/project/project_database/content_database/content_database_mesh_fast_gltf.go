/******************************************************************************/
/* content_database_mesh_fast_gltf.go                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_database

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring/materialcook"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/gltf"
	"kaijuengine.com/rendering/loaders/gltfcodec"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/loaders/load_result"
)

const (
	fastGLBJSONChunkType = 0x4e4f534a
	fastGLBBINChunkType  = 0x004e4942
)

var fastGLBMagic = [4]byte{'g', 'l', 'T', 'F'}

type meshFastGLTFPostProcData struct {
	doc          map[string]any
	bin          []byte
	submeshes    []meshFastGLTFSubmesh
	imageSources map[int]meshFastGLTFImageSource
	textureBytes map[string][]byte
}

type meshFastGLTFSubmesh struct {
	Topology          string
	LegacyTint        bool
	MaterialVariants  map[string]string
	Key               string
	Name              string
	Material          string
	NodeName          string
	NodeIndex         int
	Position          matrix.Vec3
	Rotation          matrix.Vec3
	Scale             matrix.Vec3
	Textures          map[string]string
	TextureImages     map[string]int
	IsAnimated        bool
	Skinned           bool
	GeometryTriangles int
	GeometryMasked    bool
	Primitive         primitiveID
}

type meshFastGLTFImageSource struct {
	Key      string
	Path     string
	Embedded bool
}

func meshFastImportGLTF(src string) (ProcessedImport, error) {
	doc, buffers, err := meshFastReadGLTFDocument(src)
	if err != nil {
		return ProcessedImport{}, err
	}
	if !meshFastCompressed(doc) {
		if err := validateInstanceBatches(doc, buffers); err != nil {
			return ProcessedImport{}, err
		}
	}
	imageSources, skipBufferViews, textureBytes, err := meshFastGLTFImageSources(doc, buffers, src)
	if err != nil {
		return ProcessedImport{}, err
	}
	for view := range meshFastGLTFKaijuBlobViews(doc) {
		skipBufferViews[view] = true
	}
	submeshes, err := meshFastGLTFSubmeshes(doc, imageSources)
	if err != nil {
		return ProcessedImport{}, err
	}
	if len(submeshes) == 0 && len(meshFastArrayField(doc, "cameras")) == 0 && gltfExtension(doc, "KHR_lights_punctual") == nil {
		return ProcessedImport{}, NoMeshesInFileError{Path: src}
	}
	bin, err := meshFastGLTFImportBIN(src, doc, buffers, skipBufferViews, textureBytes)
	if err != nil {
		return ProcessedImport{}, err
	}
	meshFastGLTFApplyKaijuExtras(doc, submeshes, nil)
	data, err := meshFastEncodeGLB(doc, bin)
	if err != nil {
		return ProcessedImport{}, err
	}
	// Exercise the runtime decoder before publishing a compressed product.
	// In particular, validate instancing accessors after decompression.
	if meshFastCompressed(doc) {
		if _, err := kaiju_mesh.DeserializeSet(data); err != nil {
			return ProcessedImport{}, fmt.Errorf("compressed glTF: %w", err)
		}
	}
	proc := ProcessedImport{
		Variants: []ImportVariant{{
			Name: fileNameNoExt(src),
			Data: data,
		}},
		postProcessData: meshFastGLTFPostProcData{
			doc:          doc,
			bin:          bin,
			submeshes:    submeshes,
			imageSources: imageSources,
			textureBytes: textureBytes,
		},
	}
	for _, source := range imageSources {
		if source.Embedded {
			continue
		}
		proc.Dependencies = klib.AppendUnique(proc.Dependencies, source.Path)
	}
	return proc, nil
}

func meshFastReadGLTFDocument(src string) (map[string]any, [][]byte, error) {
	switch strings.ToLower(filepath.Ext(src)) {
	case ".glb":
		return meshFastReadGLBDocument(src)
	case ".gltf":
		return meshFastReadJSONGLTFDocument(src)
	default:
		return nil, nil, errors.New("invalid glTF file extension")
	}
}

func meshFastReadJSONGLTFDocument(src string) (map[string]any, [][]byte, error) {
	data, err := os.ReadFile(src)
	if err != nil {
		return nil, nil, err
	}
	doc, err := meshFastDecodeJSON(data)
	if err != nil {
		return nil, nil, err
	}
	buffers, err := meshFastReadGLTFBuffers(doc, src, nil)
	return doc, buffers, err
}

func meshFastReadGLBDocument(src string) (map[string]any, [][]byte, error) {
	data, err := os.ReadFile(src)
	if err != nil {
		return nil, nil, err
	}
	doc, binBytes, err := meshFastGLBChunks(data)
	if err != nil {
		return nil, nil, err
	}
	buffers, err := meshFastReadGLTFBuffers(doc, src, binBytes)
	return doc, buffers, err
}

// Extract the document before resolving any referenced buffers. This lets
// rooted importers check the same URI values the converter will use.
func meshFastGLBChunks(data []byte) (map[string]any, []byte, error) {
	if len(data) < 12 || !bytes.Equal(data[:4], fastGLBMagic[:]) {
		return nil, nil, errors.New("invalid glb file")
	}
	if version := binary.LittleEndian.Uint32(data[4:8]); version != 2 {
		return nil, nil, fmt.Errorf("unsupported glb version %d", version)
	}
	totalLen := int(binary.LittleEndian.Uint32(data[8:12]))
	if totalLen > len(data) {
		return nil, nil, errors.New("glb length exceeds data")
	}
	var jsonBytes []byte
	var binBytes []byte
	for pos := 12; pos+8 <= totalLen; {
		chunkLen := int(binary.LittleEndian.Uint32(data[pos : pos+4]))
		chunkType := binary.LittleEndian.Uint32(data[pos+4 : pos+8])
		pos += 8
		if chunkLen < 0 || pos+chunkLen > totalLen {
			return nil, nil, errors.New("invalid glb chunk length")
		}
		chunk := data[pos : pos+chunkLen]
		pos += chunkLen
		switch chunkType {
		case fastGLBJSONChunkType:
			jsonBytes = bytes.TrimRight(chunk, " ")
		case fastGLBBINChunkType:
			binBytes = chunk
		}
	}
	if len(jsonBytes) == 0 {
		return nil, nil, errors.New("missing glb JSON chunk")
	}
	doc, err := meshFastDecodeJSON(jsonBytes)
	if err != nil {
		return nil, nil, err
	}
	return doc, binBytes, nil
}

func meshFastDecodeJSON(data []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	doc := map[string]any{}
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if required, ok := doc["extensionsRequired"]; ok {
		meta, err := json.Marshal(map[string]any{"extensionsRequired": required, "extensionsUsed": doc["extensionsUsed"]})
		if err != nil {
			return nil, err
		}
		if _, err = gltf.LoadGLTF(string(meta)); err != nil {
			return nil, err
		}
	}
	return doc, nil
}

func meshFastReadGLTFBuffers(doc map[string]any, src string, binChunk []byte) ([][]byte, error) {
	return meshFastRawBuffers(doc, binChunk, func(uri string) ([]byte, error) { return meshFastReadURI(src, uri) })
}

func meshFastCompressed(doc map[string]any) bool {
	for _, raw := range meshFastArrayField(doc, "extensionsUsed") {
		if name, _ := raw.(string); gltfcodec.IsGeometryCodec(name) {
			return true
		}
	}
	return false
}

// Layout needs decoded instance attributes. Use only the caller's scoped
// reader for companions so inspection cannot bypass import path validation.
func meshFastResolveGLTFBuffers(doc map[string]any, binChunk []byte, readURI func(string) ([]byte, error)) ([][]byte, error) {
	buffers, err := meshFastRawBuffers(doc, binChunk, readURI)
	if err == nil && meshFastCompressed(doc) {
		err = gltfcodec.DecodeGeometry(doc, &buffers)
	}
	return buffers, err
}

func meshFastRawBuffers(doc map[string]any, binChunk []byte, readURI func(string) ([]byte, error)) ([][]byte, error) {
	bufferValues := meshFastArrayField(doc, "buffers")
	buffers := make([][]byte, len(bufferValues))
	meshopt := slices.ContainsFunc(meshFastArrayField(doc, "extensionsUsed"), func(v any) bool {
		name, _ := v.(string)
		return gltfcodec.IsMeshopt(name)
	})
	binOffset := 0
	for i := range bufferValues {
		buffer, ok := meshFastMap(bufferValues[i])
		if !ok {
			return nil, fmt.Errorf("buffer %d is not an object", i)
		}
		byteLen, _ := meshFastIntField(buffer, "byteLength")
		if byteLen < 0 {
			return nil, fmt.Errorf("buffer %d has negative byteLength", i)
		}
		if uri, ok := meshFastStringField(buffer, "uri"); ok && uri != "" {
			var data []byte
			var err error
			if strings.HasPrefix(uri, "data:") {
				data, err = meshFastDecodeDataURI(uri)
			} else if readURI != nil {
				data, err = readURI(uri)
			} else {
				return nil, fmt.Errorf("missing companion for buffer %d", i)
			}
			if err != nil {
				return nil, err
			}
			if len(data) < byteLen {
				return nil, fmt.Errorf("buffer %d data is shorter than byteLength", i)
			}
			buffers[i] = data[:byteLen]
			continue
		}
		if byteLen == 0 || (meshopt && (i != 0 || binChunk == nil)) {
			buffers[i] = nil
			continue
		}
		if byteLen > len(binChunk)-binOffset {
			return nil, fmt.Errorf("buffer %d exceeds glb BIN chunk", i)
		}
		buffers[i] = binChunk[binOffset : binOffset+byteLen]
		binOffset += byteLen
	}
	return buffers, nil
}

func meshFastReadURI(src, rawURI string) ([]byte, error) {
	if strings.HasPrefix(rawURI, "data:") {
		return meshFastDecodeDataURI(rawURI)
	}
	path := meshFastExternalURIPath(src, rawURI)
	return os.ReadFile(path)
}

func meshFastDecodeDataURI(rawURI string) ([]byte, error) {
	comma := strings.Index(rawURI, ",")
	if comma < 0 {
		return nil, errors.New("invalid data URI")
	}
	meta := rawURI[:comma]
	payload := rawURI[comma+1:]
	if strings.Contains(meta, ";base64") {
		return base64.StdEncoding.DecodeString(payload)
	}
	decoded, err := url.PathUnescape(payload)
	if err != nil {
		return nil, err
	}
	return []byte(decoded), nil
}

func meshFastExternalURIPath(src, rawURI string) string {
	decoded, err := url.PathUnescape(rawURI)
	if err == nil {
		rawURI = decoded
	}
	rawURI = filepath.FromSlash(rawURI)
	if filepath.IsAbs(rawURI) {
		return filepath.Clean(rawURI)
	}
	return filepath.Clean(filepath.Join(filepath.Dir(src), rawURI))
}

func meshFastGLTFImageSources(
	doc map[string]any,
	buffers [][]byte,
	src string,
) (map[int]meshFastGLTFImageSource, map[int]bool, map[string][]byte, error) {
	imageValues := meshFastArrayField(doc, "images")
	sources := make(map[int]meshFastGLTFImageSource, len(imageValues))
	imageBufferViews := make(map[int]bool)
	textureBytes := map[string][]byte{}
	for i := range imageValues {
		image, ok := meshFastMap(imageValues[i])
		if !ok {
			continue
		}
		key := fmt.Sprintf("embedded_%d", i)
		if viewIndex, ok := meshFastIntField(image, "bufferView"); ok {
			data, err := meshFastGLTFBufferViewBytes(doc, buffers, viewIndex)
			if err != nil {
				return nil, nil, nil, err
			}
			imageBufferViews[viewIndex] = true
			textureBytes[key] = slices.Clone(data)
			sources[i] = meshFastGLTFImageSource{Key: key, Embedded: true}
			delete(image, "bufferView")
			delete(image, "mimeType")
			continue
		}
		uri, ok := meshFastStringField(image, "uri")
		if !ok || uri == "" {
			continue
		}
		if strings.HasPrefix(uri, "data:") {
			data, err := meshFastDecodeDataURI(uri)
			if err != nil {
				return nil, nil, nil, err
			}
			textureBytes[key] = data
			sources[i] = meshFastGLTFImageSource{Key: key, Embedded: true}
			delete(image, "uri")
			delete(image, "mimeType")
			continue
		}
		path := meshFastExternalURIPath(src, uri)
		if _, err := os.Stat(path); err != nil {
			return nil, nil, nil, MeshInvalidTextureError{src, uri, path}
		}
		sources[i] = meshFastGLTFImageSource{Key: path, Path: path}
	}
	for i, entry := range meshFastArrayField(doc, "textures") {
		texture, _ := meshFastMap(entry)
		if basis := gltfExtension(texture, "KHR_texture_basisu"); basis != nil {
			index, ok := meshFastIntField(basis, "source")
			source, found := sources[index]
			if !ok || !found {
				return nil, nil, nil, fmt.Errorf("texture %d has invalid KHR_texture_basisu source", i)
			}
			if source.Embedded {
				if _, err := textureData(".ktx2", textureBytes[source.Key]); err != nil {
					return nil, nil, nil, fmt.Errorf("KHR_texture_basisu image %d: %w", index, err)
				}
			}
		}
	}
	return sources, imageBufferViews, textureBytes, nil
}

func meshFastGLTFKaijuBlobViews(doc map[string]any) map[int]bool {
	extras, ok := meshFastMap(doc["extras"])
	if !ok {
		return nil
	}
	kaiju, ok := meshFastMap(extras["kaiju"])
	if !ok {
		return nil
	}
	out := map[int]bool{}
	meshFastGLTFCollectBlobViews(kaiju["blobs"], out)
	for _, value := range meshFastArrayField(kaiju, "meshes") {
		extra, ok := meshFastMap(value)
		if !ok {
			continue
		}
		meshFastGLTFCollectBlobViews(extra["blobs"], out)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func meshFastGLTFCollectBlobViews(blobsValue any, out map[int]bool) {
	blobs, ok := meshFastMap(blobsValue)
	if !ok {
		return
	}
	for _, name := range []string{"triangleBVH", "virtualizedGeometry"} {
		ref, _ := meshFastMap(blobs[name])
		if view, ok := meshFastIntField(ref, "bufferView"); ok && view >= 0 {
			out[view] = true
		}
	}
}

func meshFastGLTFBufferViewBytes(doc map[string]any, buffers [][]byte, viewIndex int) ([]byte, error) {
	viewValues := meshFastArrayField(doc, "bufferViews")
	if viewIndex < 0 || viewIndex >= len(viewValues) {
		return nil, fmt.Errorf("invalid bufferView %d", viewIndex)
	}
	view, ok := meshFastMap(viewValues[viewIndex])
	if !ok {
		return nil, fmt.Errorf("bufferView %d is not an object", viewIndex)
	}
	return meshFastViewRange(view, buffers, viewIndex)
}

func meshFastViewRange(view map[string]any, buffers [][]byte, viewIndex int) ([]byte, error) {
	bufferIndex, _ := meshFastIntField(view, "buffer")
	byteOffset, _ := meshFastIntField(view, "byteOffset")
	byteLength, _ := meshFastIntField(view, "byteLength")
	if bufferIndex < 0 || bufferIndex >= len(buffers) {
		return nil, fmt.Errorf("bufferView %d references invalid buffer %d", viewIndex, bufferIndex)
	}
	if byteOffset < 0 || byteLength < 0 || byteLength > len(buffers[bufferIndex])-byteOffset {
		return nil, fmt.Errorf("bufferView %d exceeds buffer bounds", viewIndex)
	}
	return buffers[bufferIndex][byteOffset : byteOffset+byteLength], nil
}

func meshFastGLTFCompactBuffers(
	doc map[string]any,
	buffers [][]byte,
	skipViews map[int]bool,
) ([]byte, error) {
	viewValues := meshFastArrayField(doc, "bufferViews")
	type compactView struct {
		view   map[string]any
		data   []byte
		offset int
	}
	views := make([]compactView, len(viewValues))
	totalLen := 0
	fallbackSize := 0
	for i := range viewValues {
		view, ok := meshFastMap(viewValues[i])
		if !ok {
			return nil, fmt.Errorf("bufferView %d is not an object", i)
		}
		if skipViews[i] {
			views[i] = compactView{view: view, offset: totalLen}
			continue
		}
		// Retain compressed bytes in the GLB. Only the extension's range
		// points into the BIN chunk. The parent range refers to an unbacked
		// fallback buffer and describes the size after decompression.
		for _, name := range []string{"EXT_meshopt_compression", "KHR_meshopt_compression"} {
			if compressed := gltfExtension(view, name); compressed != nil {
				size, ok := meshFastIntField(view, "byteLength")
				if !ok || size <= 0 || size > 512<<20-fallbackSize {
					return nil, fmt.Errorf("invalid meshopt fallback size at view %d", i)
				}
				view["buffer"], view["byteOffset"] = 1, fallbackSize
				fallbackSize = meshFastAlign4(fallbackSize + size)
				required := meshFastArrayField(doc, "extensionsRequired")
				if !slices.Contains(required, any(name)) {
					doc["extensionsRequired"] = append(required, name)
				}
				view = compressed
				break
			}
		}
		data, err := meshFastViewRange(view, buffers, i)
		if err != nil {
			return nil, err
		}
		totalLen = meshFastAlign4(totalLen)
		views[i] = compactView{view: view, data: data, offset: totalLen}
		totalLen += len(data)
	}
	bin := make([]byte, totalLen)
	for i := range views {
		view := views[i].view
		view["buffer"] = 0
		view["byteOffset"] = views[i].offset
		view["byteLength"] = len(views[i].data)
		if len(views[i].data) > 0 {
			copy(bin[views[i].offset:], views[i].data)
		}
	}
	doc["buffers"] = []any{map[string]any{"byteLength": len(bin)}}
	if fallbackSize > 0 {
		doc["buffers"] = append(doc["buffers"].([]any), map[string]any{"byteLength": fallbackSize})
	}
	return bin, nil
}

func meshFastGLTFImportBIN(
	src string,
	doc map[string]any,
	buffers [][]byte,
	skipBufferViews map[int]bool,
	textureBytes map[string][]byte,
) ([]byte, error) {
	if meshFastGLTFCanReuseGLBBIN(src, doc, buffers, skipBufferViews, textureBytes) {
		bufferValues := meshFastArrayField(doc, "buffers")
		buffer, _ := meshFastMap(bufferValues[0])
		buffer["byteLength"] = len(buffers[0])
		delete(buffer, "uri")
		return buffers[0], nil
	}
	return meshFastGLTFCompactBuffers(doc, buffers, skipBufferViews)
}

func meshFastGLTFCanReuseGLBBIN(
	src string,
	doc map[string]any,
	buffers [][]byte,
	skipBufferViews map[int]bool,
	textureBytes map[string][]byte,
) bool {
	if strings.ToLower(filepath.Ext(src)) != ".glb" || len(buffers) != 1 ||
		len(skipBufferViews) != 0 || len(textureBytes) != 0 {
		return false
	}
	bufferValues := meshFastArrayField(doc, "buffers")
	if len(bufferValues) != 1 {
		return false
	}
	buffer, ok := meshFastMap(bufferValues[0])
	if !ok {
		return false
	}
	if uri, ok := meshFastStringField(buffer, "uri"); ok && uri != "" {
		return false
	}
	for i, value := range meshFastArrayField(doc, "bufferViews") {
		view, ok := meshFastMap(value)
		if !ok {
			return false
		}
		bufferIndex, _ := meshFastIntField(view, "buffer")
		byteOffset, _ := meshFastIntField(view, "byteOffset")
		byteLength, _ := meshFastIntField(view, "byteLength")
		if bufferIndex != 0 || byteOffset < 0 || byteLength < 0 ||
			byteLength > len(buffers[0])-byteOffset {
			return false
		}
		if skipBufferViews[i] {
			return false
		}
	}
	return true
}

func meshFastAlign4(n int) int {
	if rem := n % 4; rem != 0 {
		return n + (4 - rem)
	}
	return n
}

func meshFastGLTFSubmeshes(
	doc map[string]any,
	imageSources map[int]meshFastGLTFImageSource,
) ([]meshFastGLTFSubmesh, error) {
	graph, err := modelScene(doc)
	if err != nil {
		return nil, err
	}
	if _, _, err := graph.SelectScene(nil, true); err != nil {
		return nil, err
	}
	return meshSceneParts(doc, imageSources, &graph)
}

func meshSceneParts(doc map[string]any, imageSources map[int]meshFastGLTFImageSource, graph *gltf.GLTF) ([]meshFastGLTFSubmesh, error) {
	nodes := meshFastArrayField(doc, "nodes")
	meshes := meshFastArrayField(doc, "meshes")
	resolved := make([]load_result.Node, len(nodes))
	for i := range nodes {
		if err := graph.ResolveNode(i, &resolved[i]); err != nil {
			return nil, err
		}
	}
	animated := meshFastGLTFAnimatedNodes(doc)
	usedKeys := map[string]int{}
	out := []meshFastGLTFSubmesh{}
	for nodeIndex := range nodes {
		node, ok := meshFastMap(nodes[nodeIndex])
		if !ok {
			continue
		}
		meshIndex, ok := meshFastIntField(node, "mesh")
		if !ok {
			continue
		}
		if meshIndex < 0 || meshIndex >= len(meshes) {
			return nil, fmt.Errorf("node %d references invalid mesh %d", nodeIndex, meshIndex)
		}
		mesh, ok := meshFastMap(meshes[meshIndex])
		if !ok {
			return nil, fmt.Errorf("mesh %d is not an object", meshIndex)
		}
		primitives := meshFastArrayField(mesh, "primitives")
		nodeName, _ := meshFastStringField(node, "name")
		meshName, _ := meshFastStringField(mesh, "name")
		for primitiveIndex := range primitives {
			primitive, ok := meshFastMap(primitives[primitiveIndex])
			if !ok {
				continue
			}
			keyName := nodeName
			if keyName == "" {
				keyName = meshName
			}
			name := meshName
			if name == "" {
				name = nodeName
			}
			if name == "" {
				name = fmt.Sprintf("mesh_%d", len(out))
			}
			if primitiveIndex > 0 {
				name = fmt.Sprintf("%s_%d", name, primitiveIndex+1)
			}
			textures, textureImages := meshFastGLTFPrimitiveTextures(doc, primitive, imageSources)
			pose := resolved[nodeIndex]
			position, rotation, scale := pose.Position, pose.Rotation.ToEuler(), pose.Scale
			mode := 4
			if _, ok := primitive["mode"]; ok {
				mode, ok = meshFastIntField(primitive, "mode")
				if !ok {
					return nil, fmt.Errorf("invalid primitive mode")
				}
			}
			topology, err := gltf.Topology(mode)
			if err != nil {
				return nil, err
			}
			triangles, masked := meshGeometryTriangles(doc, node, primitive)
			out = append(out, meshFastGLTFSubmesh{
				Topology:          topology,
				Key:               kaiju_mesh.StableMeshKey(keyName, len(out), usedKeys),
				Name:              name,
				NodeName:          nodeName,
				NodeIndex:         nodeIndex,
				Position:          position,
				Rotation:          rotation,
				Scale:             scale,
				Textures:          textures,
				TextureImages:     textureImages,
				IsAnimated:        animated[nodeIndex],
				Skinned:           node["skin"] != nil,
				GeometryTriangles: triangles,
				GeometryMasked:    masked,
				Primitive:         primitiveID{meshIndex, primitiveIndex},
			})
		}
	}
	return out, nil
}

func meshFastGLTFPrimitiveTextures(
	doc map[string]any,
	primitive map[string]any,
	imageSources map[int]meshFastGLTFImageSource,
) (map[string]string, map[string]int) {
	materialIndex, ok := meshFastIntField(primitive, "material")
	if !ok {
		return nil, nil
	}
	materials := meshFastArrayField(doc, "materials")
	if materialIndex < 0 || materialIndex >= len(materials) {
		return nil, nil
	}
	material, ok := meshFastMap(materials[materialIndex])
	if !ok {
		return nil, nil
	}
	textures := map[string]string{}
	textureImages := map[string]int{}
	addTexture := func(slot string, textureInfo any) {
		textureMap, ok := meshFastMap(textureInfo)
		if !ok {
			return
		}
		textureIndex, ok := meshFastIntField(textureMap, "index")
		if !ok {
			return
		}
		imageIndex, ok := meshFastGLTFTextureImage(doc, textureIndex)
		if !ok {
			return
		}
		source, ok := imageSources[imageIndex]
		if !ok {
			return
		}
		textures[slot] = source.Key
		textureImages[slot] = imageIndex
	}
	if pbr, ok := meshFastMap(material["pbrMetallicRoughness"]); ok {
		addTexture("baseColor", pbr["baseColorTexture"])
		addTexture("metallicRoughness", pbr["metallicRoughnessTexture"])
	}
	addTexture("normal", material["normalTexture"])
	addTexture("occlusion", material["occlusionTexture"])
	addTexture("emissive", material["emissiveTexture"])
	if len(textures) == 0 {
		return nil, nil
	}
	return textures, textureImages
}

func meshFastGLTFTextureImage(doc map[string]any, textureIndex int) (int, bool) {
	textures := meshFastArrayField(doc, "textures")
	if textureIndex < 0 || textureIndex >= len(textures) {
		return 0, false
	}
	texture, ok := meshFastMap(textures[textureIndex])
	if !ok {
		return 0, false
	}
	if basis := gltfExtension(texture, "KHR_texture_basisu"); basis != nil {
		return meshFastIntField(basis, "source")
	}
	if source, ok := meshFastIntField(gltfExtension(texture, "EXT_texture_webp"), "source"); ok {
		return source, true
	}
	return meshFastIntField(texture, "source")
}

func meshFastGLTFAnimatedNodes(doc map[string]any) map[int]bool {
	nodes := meshFastArrayField(doc, "nodes")
	parent := make([]int, len(nodes))
	for i := range parent {
		parent[i] = -1
	}
	for i := range nodes {
		node, ok := meshFastMap(nodes[i])
		if !ok {
			continue
		}
		for _, childValue := range meshFastArrayField(node, "children") {
			child, ok := meshFastInt(childValue)
			if ok && child >= 0 && child < len(parent) {
				parent[child] = i
			}
		}
	}
	animated := map[int]bool{}
	for _, animationValue := range meshFastArrayField(doc, "animations") {
		animation, ok := meshFastMap(animationValue)
		if !ok {
			continue
		}
		for _, channelValue := range meshFastArrayField(animation, "channels") {
			channel, ok := meshFastMap(channelValue)
			if !ok {
				continue
			}
			target, ok := meshFastMap(channel["target"])
			if !ok {
				continue
			}
			nodeIndex, ok := meshFastIntField(target, "node")
			if !ok || nodeIndex < 0 || nodeIndex >= len(parent) {
				continue
			}
			for nodeIndex >= 0 && !animated[nodeIndex] {
				animated[nodeIndex] = true
				nodeIndex = parent[nodeIndex]
			}
		}
	}
	return animated
}

// Decode just the scene metadata, leaving large buffers and image URIs out.
func modelScene(doc map[string]any) (gltf.GLTF, error) {
	fields := map[string]any{}
	for _, key := range []string{"scene", "scenes", "nodes", "cameras", "extensions"} {
		fields[key] = doc[key]
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		return gltf.GLTF{}, err
	}
	return gltf.LoadGLTF(string(raw))
}

func writeGLTFProduct(
	data meshFastGLTFPostProcData,
	source []byte,
	res *ImportResult,
	fs *project_file_system.FileSystem,
	cache *Cache,
) error {

	cc, err := cache.Read(res.Id)
	if err != nil {
		return err
	}
	meshFastGLTFPreserveSubmeshKeys(data.submeshes, cc.Config.Mesh)
	if err := meshFastGLTFImportEmbeddedTextures(&data, res, fs, cache); err != nil {
		return err
	}
	textureURIs := make(map[string]map[string]string, len(data.submeshes))
	for i := range data.submeshes {
		uris := meshTextureURIs(data.submeshes[i].Textures, res, fs, cache, cc.Path)
		if len(uris) > 0 {
			textureURIs[data.submeshes[i].Key] = uris
		}
	}
	matchTexture := func(srcPath string) rendering.MaterialTextureData {
		if depId := meshTextureDependencyId(srcPath, res, fs, cache, cc.Path); depId != "" {
			return rendering.MaterialTextureData{Texture: depId, Filter: "Linear"}
		}
		return rendering.MaterialTextureData{}
	}
	materials, err := meshFastGLTFMaterials(data, cc, res, fs, cache, matchTexture)
	if err != nil {
		return err
	}
	for i := range data.submeshes {
		data.submeshes[i].Material = materials[data.submeshes[i].Key]
	}
	imageURIs := meshFastGLTFTextureImageURIs(data, textureURIs, res, fs, cache, cc.Path)
	meshFastGLTFApplyImageURIs(data.doc, imageURIs)
	meshFastGLTFApplyKaijuExtras(data.doc, data.submeshes, materials)
	if slices.ContainsFunc(data.submeshes, func(part meshFastGLTFSubmesh) bool { return part.LegacyTint }) {
		// The initial GLB predates assignment of retained native materials.
		source = nil
	}
	if err := data.cookGeometry(source, geometrySettings(fs), cc.VirtualizedGeometryMode(), cc.Config.Mesh != nil && cc.Config.Mesh.Foliage); err != nil {
		return err
	}
	out, err := meshFastEncodeGLB(data.doc, data.bin)
	if err != nil {
		return err
	}
	if err := atomicWrite(fs, res.ContentPath().String(), out); err != nil {
		return err
	}
	cc.Config.Mesh = cc.Config.Mesh.withSubmeshes(meshFastGLTFConfigSubmeshes(data.submeshes, materials, cc.Config.Mesh))
	cc.Config.Mesh.SceneNames = nil
	for _, raw := range meshFastArrayField(data.doc, "scenes") {
		scene, _ := meshFastMap(raw)
		name, _ := meshFastStringField(scene, "name")
		cc.Config.Mesh.SceneNames = append(cc.Config.Mesh.SceneNames, name)
	}
	if err := WriteConfig(cc.Path, cc.Config, fs); err != nil {
		return err
	}
	cache.IndexCachedContent(cc)
	return nil
}

func meshFastGLTFImportEmbeddedTextures(
	data *meshFastGLTFPostProcData,
	res *ImportResult,
	fs *project_file_system.FileSystem,
	cache *Cache,
) error {
	texKeyToDepId := map[string]string{}
	for key, raw := range data.textureBytes {
		id, err := embeddedTexture(key, raw, res, fs, cache)
		if err != nil {
			return err
		}
		texKeyToDepId[key] = id
	}
	for i := range data.submeshes {
		for slot, texKey := range data.submeshes[i].Textures {
			if depId, ok := texKeyToDepId[texKey]; ok {
				data.submeshes[i].Textures[slot] = depId
			} else if strings.HasPrefix(texKey, "embedded_") {
				data.submeshes[i].Textures[slot] = ""
			}
		}
	}
	for imageIndex, source := range data.imageSources {
		if !source.Embedded {
			continue
		}
		if depId := texKeyToDepId[source.Key]; depId != "" {
			source.Key = depId
			data.imageSources[imageIndex] = source
		}
	}
	return nil
}

type gltfMaterialSource struct {
	id, name string
	data     []byte
}

// Material sources need no derived product. Publish a bounded group under
// the folder lock so a model with thousands of materials doesn't rewrite
// its entire manifest for every individual graph.
func publishGLTFMaterials(sources []gltfMaterialSource, parent CachedContent, res *ImportResult, fs *project_file_system.FileSystem, cache *Cache) error {
	if len(sources) == 0 {
		return nil
	}
	dir := filepath.ToSlash(filepath.Dir(parent.Path))
	key := ManifestPath(dir)
	fs.Lock(key)
	defer fs.Unlock(key)
	m, err := ReadManifest(fs, dir)
	if err != nil {
		return err
	}
	var entries []CachedContent
	defer func() {
		if err != nil {
			for _, cc := range entries {
				fs.Remove(cc.Path)
			}
		}
	}()
	for _, source := range sources {
		var path string
		path, err = createSourceInFolder(fs, dir, source.name, ".material", source.data, m)
		if err != nil {
			return err
		}
		cfg := ContentConfig{ID: source.id, LinkedId: parent.Config.LinkedId}
		cc := sourceEntry(path, cfg, parent.Defaults, Material{})
		m.Files[filepath.Base(path)] = cc.Config
		entries = append(entries, cc)
	}
	if err = WriteManifest(fs, dir, m); err != nil {
		return err
	}
	for _, cc := range entries {
		cache.IndexCachedContent(cc)
		res.Dependencies = append(res.Dependencies, ImportResult{Id: cc.Id(), Category: Material{}, path: cc.Path})
	}
	return nil
}

func meshFastGLTFMaterials(
	data meshFastGLTFPostProcData,
	parent CachedContent,
	res *ImportResult,
	fs *project_file_system.FileSystem,
	cache *Cache,
	matchTexture func(string) rendering.MaterialTextureData,
) (map[string]string, error) {
	var batch materialcook.Batch
	defer batch.Close()
	var sources []gltfMaterialSource
	type binding struct {
		geometry gltfMaterialGeometry
		index    int
	}
	bound := map[binding]string{}
	old := parent.Config.Mesh
	oldByKey := make(map[string]MeshSubmeshConfig)
	if old != nil {
		for i := range old.Submeshes {
			if old.Submeshes[i].Key != "" && old.Submeshes[i].Material != "" {
				oldByKey[old.Submeshes[i].Key] = old.Submeshes[i]
			}
		}
	}
	materials := make(map[string]string, len(data.submeshes))
	imageID := func(index int) string { return matchTexture(data.imageSources[index].Key).Texture }
	for i := range data.submeshes {
		part := &data.submeshes[i]
		previous := oldByKey[part.Key]
		part.LegacyTint = previous.Material != "" && !previous.StudioFactors
		primitive := gltfObject(gltfObject(data.doc, "meshes", part.Primitive.mesh), "primitives", part.Primitive.primitive)
		geometry := gltfMaterialGeometry{topology: part.Topology, skinned: part.Skinned}
		if part.Topology != "" {
			attrs, _ := meshFastMap(primitive["attributes"])
			geometry.noNormals = attrs["NORMAL"] == nil
			geometry.noTangents = attrs["TANGENT"] == nil
		}
		bind := func(index int, existing string) (string, error) {
			mat := gltfObject(data.doc, "materials", index)
			if mat == nil && index != -1 {
				return "", fmt.Errorf("invalid material index %d", index)
			}
			if existing != "" {
				return existing, nil
			}
			signature := binding{geometry, index}
			if id := bound[signature]; id != "" {
				return id, nil
			}
			state, err := gltfStudioMaterial(data.doc, mat, geometry, imageID)
			if err != nil {
				return "", err
			}
			id := newID()
			raw, err := cookGLTFMaterial(&batch, state, id)
			if err != nil {
				return "", fmt.Errorf("building %s: %w", state.Doc.Name, err)
			}
			name := meshImportMaterialName(parent.Config.Name, len(data.submeshes), part.Name)
			raw, err = documentBytes("Material", id, raw)
			if err != nil {
				return "", err
			}
			sources = append(sources, gltfMaterialSource{id, name, raw})
			if len(sources) == 128 {
				if err := publishGLTFMaterials(sources, parent, res, fs, cache); err != nil {
					return "", err
				}
				sources = sources[:0]
			}
			bound[signature] = id
			return id, nil
		}
		index, ok := meshFastIntField(primitive, "material")
		if !ok {
			index = -1
		}
		id, err := bind(index, previous.Material)
		if err != nil {
			return nil, err
		}
		materials[part.Key] = id
		part.MaterialVariants, err = gltfVariants(data.doc, primitive, previous.MaterialVariants, bind)
		if err != nil {
			return nil, err
		}
	}
	return materials, publishGLTFMaterials(sources, parent, res, fs, cache)
}

func meshFastGLTFApplyImageURIs(doc map[string]any, imageURIs map[int]string) {
	images := meshFastArrayField(doc, "images")
	for imageIndex, uri := range imageURIs {
		if imageIndex < 0 || imageIndex >= len(images) || uri == "" {
			continue
		}
		image, ok := meshFastMap(images[imageIndex])
		if !ok {
			continue
		}
		image["uri"] = uri
		delete(image, "bufferView")
		delete(image, "mimeType")
	}
}

func meshFastGLTFApplyKaijuExtras(
	doc map[string]any,
	submeshes []meshFastGLTFSubmesh,
	materials map[string]string,
) {
	extras, ok := meshFastMap(doc["extras"])
	if !ok {
		extras = map[string]any{}
		doc["extras"] = extras
	}
	kaiju, ok := meshFastMap(extras["kaiju"])
	if !ok {
		kaiju = map[string]any{}
		extras["kaiju"] = kaiju
	}
	if _, ok := kaiju["version"]; !ok {
		kaiju["version"] = 1
	}
	delete(kaiju, "blobs")
	kaiju["studioFactors"] = true
	delete(kaiju, "legacyTint")
	legacy := map[string]bool{}
	oldExtras := meshFastGLTFExistingMeshExtras(kaiju)
	meshExtras := make([]any, len(submeshes))
	for i := range submeshes {
		extra := meshFastCloneMap(oldExtras[i])
		if submeshes[i].LegacyTint {
			p := submeshes[i].Primitive
			prim := gltfObject(gltfObject(doc, "meshes", p.mesh), "primitives", p.primitive)
			if index, ok := meshFastIntField(prim, "material"); ok {
				legacy[fmt.Sprint(index)] = true
			}
		}
		delete(extra, "blobs")
		extra["key"] = submeshes[i].Key
		extra["name"] = submeshes[i].Name
		extra["mesh"] = i
		extra["node"] = submeshes[i].NodeIndex
		if materials != nil {
			delete(extra, "materialVariants")
			if variants := submeshes[i].MaterialVariants; len(variants) > 0 {
				extra["materialVariants"] = variants
			}
		}
		material := submeshes[i].Material
		if materials != nil && materials[submeshes[i].Key] != "" {
			material = materials[submeshes[i].Key]
		}
		if material != "" {
			extra["material"] = material
		} else {
			delete(extra, "material")
		}
		meshExtras[i] = extra
	}
	kaiju["meshes"] = meshExtras
	if len(legacy) > 0 {
		kaiju["legacyTint"] = legacy
	}
}

func meshFastGLTFExistingMeshExtras(kaiju map[string]any) map[int]map[string]any {
	out := map[int]map[string]any{}
	for i, value := range meshFastArrayField(kaiju, "meshes") {
		extra, ok := meshFastMap(value)
		if !ok {
			continue
		}
		meshIndex, ok := meshFastIntField(extra, "mesh")
		if !ok {
			meshIndex = i
		}
		out[meshIndex] = extra
	}
	return out
}

func meshFastGLTFConfigSubmeshes(
	submeshes []meshFastGLTFSubmesh,
	materials map[string]string,
	old *MeshConfig,
) []MeshSubmeshConfig {
	set := kaiju_mesh.KaijuMeshSet{Meshes: make([]kaiju_mesh.KaijuMesh, len(submeshes))}
	for i := range submeshes {
		set.Meshes[i] = kaiju_mesh.KaijuMesh{
			Key:              submeshes[i].Key,
			Name:             submeshes[i].Name,
			Material:         submeshes[i].Material,
			MaterialVariants: submeshes[i].MaterialVariants,
			Node: kaiju_mesh.KaijuMeshNode{
				Name:     submeshes[i].NodeName,
				Position: submeshes[i].Position,
				Rotation: submeshes[i].Rotation,
				Scale:    submeshes[i].Scale,
			},
		}
	}
	config := meshConfigSubmeshes(set, materials, old)
	for i := range submeshes {
		config[i].StudioFactors = !submeshes[i].LegacyTint
	}
	return config
}

func meshFastGLTFPreserveSubmeshKeys(submeshes []meshFastGLTFSubmesh, old *MeshConfig) {
	set := kaiju_mesh.KaijuMeshSet{Meshes: make([]kaiju_mesh.KaijuMesh, len(submeshes))}
	for i := range submeshes {
		set.Meshes[i] = kaiju_mesh.KaijuMesh{
			Key:  submeshes[i].Key,
			Name: submeshes[i].Name,
			Node: kaiju_mesh.KaijuMeshNode{Name: submeshes[i].NodeName},
		}
	}
	preserveMeshSetKeys(&set, old)
	for i := range submeshes {
		submeshes[i].Key = set.Meshes[i].Key
	}
}

func meshFastGLTFTextureImageURIs(
	data meshFastGLTFPostProcData,
	textureURIs map[string]map[string]string,
	res *ImportResult,
	fs *project_file_system.FileSystem,
	cache *Cache,
	meshSrcPath string,
) map[int]string {
	out := map[int]string{}
	for i := range data.submeshes {
		uris := textureURIs[data.submeshes[i].Key]
		for slot, imageIndex := range data.submeshes[i].TextureImages {
			if uri := uris[slot]; uri != "" {
				out[imageIndex] = uri
			}
		}
	}
	for imageIndex, source := range data.imageSources {
		if out[imageIndex] != "" {
			continue
		}
		if uri := meshFastTextureURI(source.Key, res, fs, cache, meshSrcPath); uri != "" {
			out[imageIndex] = uri
		}
	}
	return out
}

func meshFastTextureURI(
	texKey string,
	res *ImportResult,
	fs *project_file_system.FileSystem,
	cache *Cache,
	meshSrcPath string,
) string {
	depId := meshTextureDependencyId(texKey, res, fs, cache, meshSrcPath)
	if depId == "" {
		return ""
	}
	return depId
}

func meshFastEncodeGLB(doc map[string]any, bin []byte) ([]byte, error) {
	if buffers := meshFastArrayField(doc, "buffers"); len(buffers) > 0 {
		if buffer, ok := meshFastMap(buffers[0]); ok {
			buffer["byteLength"] = len(bin)
			delete(buffer, "uri")
		}
	}
	jsonBytes, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	jsonBytes = meshFastPadded(jsonBytes, ' ')
	bin = meshFastPadded(bin, 0)
	totalLen := 12 + 8 + len(jsonBytes) + 8 + len(bin)
	out := make([]byte, 0, totalLen)
	out = append(out, fastGLBMagic[:]...)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(totalLen))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jsonBytes)))
	out = binary.LittleEndian.AppendUint32(out, fastGLBJSONChunkType)
	out = append(out, jsonBytes...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = binary.LittleEndian.AppendUint32(out, fastGLBBINChunkType)
	out = append(out, bin...)
	return out, nil
}

func meshFastPadded(data []byte, pad byte) []byte {
	out := slices.Clone(data)
	for len(out)%4 != 0 {
		out = append(out, pad)
	}
	return out
}

func meshFastArrayField(m map[string]any, key string) []any {
	if value, ok := m[key]; ok {
		if out, ok := value.([]any); ok {
			return out
		}
	}
	return nil
}

func meshFastMap(value any) (map[string]any, bool) {
	out, ok := value.(map[string]any)
	return out, ok
}

func meshFastCloneMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for key, value := range in {
		out[key] = value
	}
	return out
}

func meshFastStringField(m map[string]any, key string) (string, bool) {
	value, ok := m[key].(string)
	return value, ok
}

func meshFastIntField(m map[string]any, key string) (int, bool) {
	return meshFastInt(m[key])
}

func meshFastInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, true
	case int32:
		return int(v), true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	case json.Number:
		i, err := v.Int64()
		if err == nil {
			return int(i), true
		}
		f, err := v.Float64()
		if err == nil {
			return int(f), true
		}
	}
	return 0, false
}

func meshFastFloat(value any) (matrix.Float, bool) {
	switch v := value.(type) {
	case float32:
		return matrix.Float(v), true
	case float64:
		return matrix.Float(v), true
	case int:
		return matrix.Float(v), true
	case json.Number:
		f, err := v.Float64()
		if err == nil {
			return matrix.Float(f), true
		}
	}
	return 0, false
}

func meshFastVec3Field(m map[string]any, key string, fallback matrix.Vec3) matrix.Vec3 {
	values, ok := m[key].([]any)
	if !ok || len(values) < 3 {
		return fallback
	}
	out := fallback
	for i := 0; i < 3; i++ {
		if value, ok := meshFastFloat(values[i]); ok {
			out[i] = value
		}
	}
	return out
}

func meshFastVec4Field(m map[string]any, key string) (matrix.Vec4, bool) {
	values, ok := m[key].([]any)
	if !ok || len(values) < 4 {
		return matrix.Vec4{}, false
	}
	out := matrix.Vec4{}
	for i := 0; i < 4; i++ {
		value, ok := meshFastFloat(values[i])
		if !ok {
			return matrix.Vec4{}, false
		}
		out[i] = value
	}
	return out, true
}
