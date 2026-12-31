/******************************************************************************/
/* content_database_mesh.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_database

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"os"
	"path/filepath"
	"slices"
	"strings"

	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/loaders/load_result"
	"kaijuengine.com/rendering/textures"
)

func init() { addCategory(Mesh{}) }

// Mesh is a [ContentCategory] represented by a file with a ".gltf" or ".glb"
// extension. This file can contain multiple meshes as well as the textures that
// are assigned to the meshes. The textures will be imported as dependencies.
type Mesh struct{}
type MeshConfig struct {
	SceneNames []string `json:",omitempty"`
	// Project-relative Blender export used by reviewed reimports.
	ReimportSource      string `json:",omitempty"`
	VirtualizedGeometry string `json:",omitempty"`
	// Foliage opts static MASK sections into coverage-preserving geometry
	// cooking. It does not select or replace the authored cutout material.
	Foliage   bool                `json:",omitempty"`
	Submeshes []MeshSubmeshConfig `json:",omitempty"`
}

type MeshSubmeshConfig struct {
	StudioFactors    bool              `json:",omitempty"`
	MaterialVariants map[string]string `json:",omitempty"`
	Key              string
	Name             string
	Material         string      `json:",omitempty"`
	Missing          bool        `json:",omitempty"`
	NodeName         string      `json:",omitempty"`
	Position         matrix.Vec3 `json:",omitempty"`
	Rotation         matrix.Vec3 `json:",omitempty"`
	Scale            matrix.Vec3 `json:",omitempty"`
}

// See the documentation for the interface [ContentCategory] to learn more about
// the following functions

func (Mesh) TypeName() string   { return "Mesh" }
func (Mesh) ExtNames() []string { return []string{".glb", ".gltf", ".obj", ".fbx"} }

type meshImportPostProcData struct {
	set          kaiju_mesh.KaijuMeshSet
	meshes       []load_result.Mesh
	isAnimated   []bool
	textureBytes map[string][]byte
}

func serializeKaijuMeshSet(set kaiju_mesh.KaijuMeshSet) ([]byte, error) {
	return set.Serialize()
}

func (Mesh) Import(src string, _ *project_file_system.FileSystem) (ProcessedImport, error) {
	defer tracing.NewRegion("Mesh.Import").End()
	ext := strings.ToLower(filepath.Ext(src))
	p := ProcessedImport{}
	var res load_result.Result
	switch ext {
	case ".gltf":
		return meshFastImportGLTF(src)
	case ".glb":
		return meshFastImportGLTF(src)
	case ".obj":
		adb, err := assets.NewFileDatabase(filepath.Dir(src))
		if err != nil {
			return p, err
		}
		defer adb.Close()
		if res, err = loaders.OBJ(filepath.Base(src), adb); err != nil {
			return p, err
		}
	case ".fbx":
		adb, err := assets.NewFileDatabase(filepath.Dir(src))
		if err != nil {
			return p, err
		}
		defer adb.Close()
		if res, err = loaders.FBX(filepath.Base(src), adb); err != nil {
			return p, err
		}
	}
	if len(res.Meshes) == 0 {
		return p, NoMeshesInFileError{Path: src}
	}
	baseName := fileNameNoExt(src)
	set := kaiju_mesh.LoadedResultToKaijuMeshSet(baseName, res)
	serializedSet, err := serializeKaijuMeshSet(set)
	if err != nil {
		return p, err
	}
	isAnimated := make([]bool, len(res.Meshes))
	for i := range res.Meshes {
		if nodeIndex := meshNodeIndex(res, res.Meshes[i].Node); nodeIndex >= 0 {
			isAnimated[i] = res.IsTreeAnimated(nodeIndex)
		}
	}
	p.Variants = []ImportVariant{{
		Name: baseName,
		Data: serializedSet,
	}}
	p.postProcessData = meshImportPostProcData{
		set:          set,
		meshes:       res.Meshes,
		isAnimated:   isAnimated,
		textureBytes: res.TextureBytes,
	}
	for i := range res.Meshes {
		t := res.Meshes[i].Textures
		p.Dependencies = slices.Grow(p.Dependencies, len(p.Dependencies)+len(t))
		for k, v := range t {
			if strings.HasPrefix(v, "embedded_") {
				continue
			}
			// Relative texture paths belong to the model, regardless of
			// which directory launched the editor or command-line tools.
			tp := v
			if !filepath.IsAbs(tp) {
				tp = filepath.Join(filepath.Dir(src), v)
			}
			if _, err := os.Stat(tp); err != nil {
				return p, MeshInvalidTextureError{src, v, tp}
			}
			p.Dependencies = klib.AppendUnique(p.Dependencies, tp)
			t[k] = tp
		}
	}
	return p, nil
}

func meshNodeIndex(res load_result.Result, node *load_result.Node) int {
	if node == nil {
		return -1
	}
	id := int(node.Id)
	if id >= 0 && id < len(res.Nodes) && &res.Nodes[id] == node {
		return id
	}
	for i := range res.Nodes {
		if &res.Nodes[i] == node {
			return i
		}
	}
	return -1
}

func meshMaterialData(textures map[string]string, isAnimated bool, matchTexture func(string) rendering.MaterialTextureData) rendering.MaterialData {
	remaining := cloneTextureMap(textures)
	var mat rendering.MaterialData
	if _, ok := remaining["metallicRoughness"]; ok {
		mat = rendering.MaterialData{
			Shader:          "pbr.shader",
			RenderPass:      "opaque.renderpass",
			ShaderPipeline:  "basic.shaderpipeline",
			Textures:        make([]rendering.MaterialTextureData, 0, len(remaining)),
			IsLit:           true,
			ReceivesShadows: true,
			CastsShadows:    true,
		}
		if isAnimated {
			mat.Shader = "pbr_skinned.shader"
		}
		for _, slot := range []string{"baseColor", "normal", "metallicRoughness", "emissive"} {
			if tex, ok := remaining[slot]; ok {
				mat.Textures = append(mat.Textures, matchTexture(tex))
				delete(remaining, slot)
			} else {
				mat.Textures = append(mat.Textures, rendering.MaterialTextureData{
					Texture: pbrFallbackTexture(slot), Filter: "Linear"})
			}
		}
	} else {
		mat = rendering.MaterialData{
			Shader:         "basic.shader",
			RenderPass:     "opaque.renderpass",
			ShaderPipeline: "basic.shaderpipeline",
			Textures:       make([]rendering.MaterialTextureData, 0, len(remaining)),
		}
		if isAnimated {
			mat.Shader = "basic_skinned.shader"
		}
	}
	keys := make([]string, 0, len(remaining))
	for key := range remaining {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		mat.Textures = append(mat.Textures, matchTexture(remaining[key]))
	}
	return mat
}

func pbrFallbackTexture(slot string) string {
	switch slot {
	case "normal":
		return assets.TexturePBRDefaultNormal
	case "metallicRoughness":
		return assets.TexturePBRDefaultMetallicRough
	case "emissive":
		return assets.TextureBlankSquare
	default:
		return assets.TextureSquare
	}
}

type meshMaterialSignatureCache struct {
	loaded      bool
	bySignature map[string]string
}

func newMeshMaterialSignatureCache() *meshMaterialSignatureCache {
	return &meshMaterialSignatureCache{bySignature: make(map[string]string)}
}

type meshMaterialSignature struct {
	Shader          string
	RenderPass      string
	ShaderPipeline  string
	Textures        []rendering.MaterialTextureData
	PrepassMaterial string
	IsLit           bool
	ReceivesShadows bool
	CastsShadows    bool
}

func meshMaterialSignatureKey(mat rendering.MaterialData) string {
	data, _ := json.Marshal(meshMaterialSignature{
		Shader:          mat.Shader,
		RenderPass:      mat.RenderPass,
		ShaderPipeline:  mat.ShaderPipeline,
		Textures:        mat.Textures,
		PrepassMaterial: mat.PrepassMaterial,
		IsLit:           mat.IsLit,
		ReceivesShadows: mat.ReceivesShadows,
		CastsShadows:    mat.CastsShadows,
	})
	return string(data)
}

func (c *meshMaterialSignatureCache) load(fs *project_file_system.FileSystem, cache *Cache) {
	if c == nil || c.loaded {
		return
	}
	options := cache.ListByType(Material{}.TypeName())
	for i := len(options) - 1; i >= 0; i-- {
		d, err := fs.ReadFile(options[i].ContentPath())
		if err != nil {
			continue
		}
		var dm rendering.MaterialData
		if err = json.Unmarshal(d, &dm); err != nil {
			continue
		}
		key := meshMaterialSignatureKey(dm)
		if _, exists := c.bySignature[key]; !exists {
			c.bySignature[key] = options[i].Id()
		}
	}
	c.loaded = true
}

func importOrFindMeshMaterial(mat rendering.MaterialData, name string, res *ImportResult, fs *project_file_system.FileSystem, cache *Cache, linkedId string, materialCache *meshMaterialSignatureCache) (string, error) {
	if materialCache == nil {
		materialCache = newMeshMaterialSignatureCache()
	}
	signature := meshMaterialSignatureKey(mat)
	materialCache.load(fs, cache)
	if id := materialCache.bySignature[signature]; id != "" {
		return id, nil
	}
	parent, err := cache.Read(res.Id)
	if err != nil {
		return "", err
	}
	raw, err := json.MarshalIndent(mat, "", "  ")
	if err != nil {
		return "", err
	}
	matID := newID()
	raw, err = documentBytes("Material", matID, raw)
	if err != nil {
		return "", err
	}
	path, err := createSource(fs, filepath.ToSlash(filepath.Dir(parent.Path)), name, ".material", raw)
	if err != nil {
		return "", err
	}
	if err := WriteConfig(path, ContentConfig{ID: matID, LinkedId: linkedId}, fs); err != nil {
		return "", err
	}
	matRes, err := Import(fs.FullPath(path), fs, cache, linkedId)
	if err != nil {
		return "", err
	}
	res.Dependencies = append(res.Dependencies, matRes[0])
	materialCache.bySignature[signature] = matRes[0].Id
	return matRes[0].Id, nil
}

func meshImportMaterialName(assetName string, meshCount int, meshName string) string {
	if meshCount <= 1 || strings.TrimSpace(meshName) == "" {
		return fmt.Sprintf("%s_mat", assetName)
	}
	name := strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(meshName)
	return fmt.Sprintf("%s_%s_mat", assetName, name)
}

func meshImportIsAnimated(data meshImportPostProcData, index int) bool {
	return index >= 0 && index < len(data.isAnimated) && data.isAnimated[index]
}

func cloneTextureMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func meshConfigSubmeshes(set kaiju_mesh.KaijuMeshSet, materials map[string]string, old *MeshConfig) []MeshSubmeshConfig {
	oldByKey := map[string]MeshSubmeshConfig{}
	if old != nil {
		for i := range old.Submeshes {
			oldByKey[old.Submeshes[i].Key] = old.Submeshes[i]
		}
	}
	out := make([]MeshSubmeshConfig, 0, len(set.Meshes)+len(oldByKey))
	seen := make(map[string]bool, len(set.Meshes))
	for i := range set.Meshes {
		mesh := &set.Meshes[i]
		mat := materials[mesh.Key]
		if mat == "" {
			if oldSubmesh, ok := oldByKey[mesh.Key]; ok {
				mat = oldSubmesh.Material
			}
		}
		out = append(out, MeshSubmeshConfig{
			Key:              mesh.Key,
			Name:             mesh.Name,
			Material:         mat,
			MaterialVariants: mesh.MaterialVariants,
			NodeName:         mesh.Node.Name,
			Position:         mesh.Node.Position,
			Rotation:         mesh.Node.Rotation,
			Scale:            mesh.Node.Scale,
		})
		seen[mesh.Key] = true
	}
	if old != nil {
		for i := range old.Submeshes {
			submesh := old.Submeshes[i]
			if seen[submesh.Key] {
				continue
			}
			submesh.Missing = true
			out = append(out, submesh)
			seen[submesh.Key] = true
		}
	}
	return out
}

func meshTextureURIs(textures map[string]string, res *ImportResult, fs *project_file_system.FileSystem, cache *Cache, meshSrcPath string) map[string]string {
	out := make(map[string]string, len(textures))
	for slot, texKey := range textures {
		depId := meshTextureDependencyId(texKey, res, fs, cache, meshSrcPath)
		if depId == "" {
			continue
		}
		out[slot] = depId
	}
	return out
}

func meshTextureDependencyId(texKey string, res *ImportResult, fs *project_file_system.FileSystem, cache *Cache, meshSrcPath string) string {
	if texKey == "" {
		return ""
	}
	if cc, err := cache.Read(texKey); err == nil && cc.IsTexture() {
		return texKey
	}
	candidates := meshTextureSourceCandidates(texKey, meshSrcPath, fs)
	for i := range res.Dependencies {
		cc, err := cache.Read(res.Dependencies[i].Id)
		if err != nil || !cc.IsTexture() {
			continue
		}
		srcPath := filepath.ToSlash(cc.Path)
		if slices.Contains(candidates, srcPath) {
			return res.Dependencies[i].Id
		}
	}
	base := filepath.Base(filepath.ToSlash(texKey))
	if base == "" || base == "." {
		return ""
	}
	match := ""
	for i := range res.Dependencies {
		cc, err := cache.Read(res.Dependencies[i].Id)
		if err != nil || !cc.IsTexture() {
			continue
		}
		if filepath.Base(filepath.ToSlash(cc.Path)) != base {
			continue
		}
		if match != "" {
			return ""
		}
		match = res.Dependencies[i].Id
	}
	return match
}

func meshTextureSourceCandidates(texKey, meshSrcPath string, fs *project_file_system.FileSystem) []string {
	candidates := []string{
		filepath.ToSlash(texKey),
		filepath.ToSlash(fs.NormalizePath(texKey)),
	}
	if meshSrcPath != "" && !filepath.IsAbs(texKey) {
		meshDir := filepath.Dir(meshSrcPath)
		candidates = append(candidates,
			filepath.ToSlash(filepath.Join(meshDir, texKey)),
			filepath.ToSlash(fs.NormalizePath(filepath.Join(meshDir, texKey))))
	}
	slices.Sort(candidates)
	return slices.Compact(candidates)
}

func meshEmbeddedTextureExtension(data []byte) string {
	if textures.IsKTX2(data) {
		return ".ktx2"
	}
	if len(data) >= 4 && data[0] == 0x89 && data[1] == 0x50 && data[2] == 0x4e && data[3] == 0x47 {
		return ".png"
	}
	if len(data) >= 2 && data[0] == 0xff && data[1] == 0xd8 {
		return ".jpg"
	}
	if len(data) >= 2 && data[0] == 0x42 && data[1] == 0x4d {
		return ".bmp"
	}
	if len(data) >= 4 && data[0] == 0x52 && data[1] == 0x49 && data[2] == 0x46 && data[3] == 0x46 {
		return ".webp"
	}
	return ".png"
}

func (Mesh) writeProduct(proc ProcessedImport, res *ImportResult, fs *project_file_system.FileSystem, cache *Cache) error {
	defer tracing.NewRegion("Mesh.writeProduct").End()
	if data, ok := proc.postProcessData.(meshFastGLTFPostProcData); ok {
		return writeGLTFProduct(data, proc.Variants[0].Data, res, fs, cache)
	}
	data, ok := proc.postProcessData.(meshImportPostProcData)
	if !ok || len(proc.Variants) == 0 {
		return nil
	}
	cc, err := cache.Read(res.Id)
	if err != nil {
		return err
	}
	preserveMeshSetKeys(&data.set, cc.Config.Mesh)
	for i := range data.meshes {
		for slot, key := range data.meshes[i].Textures {
			if raw, ok := data.textureBytes[key]; ok {
				id, err := embeddedTexture(key, raw, res, fs, cache)
				if err != nil {
					return err
				}
				data.meshes[i].Textures[slot] = id
			}
		}
	}
	textureURIs := make(map[string]map[string]string, len(data.set.Meshes))
	for i := range data.set.Meshes {
		if i >= len(data.meshes) {
			continue
		}
		uris := meshTextureURIs(data.meshes[i].Textures, res, fs, cache, cc.Path)
		data.set.Meshes[i].Textures = cloneTextureMap(uris)
		if len(uris) > 0 {
			textureURIs[data.set.Meshes[i].Key] = uris
		}
	}
	matchTexture := func(srcPath string) rendering.MaterialTextureData {
		if depId := meshTextureDependencyId(srcPath, res, fs, cache, cc.Path); depId != "" {
			return rendering.MaterialTextureData{Texture: depId, Filter: "Linear"}
		}
		return rendering.MaterialTextureData{}
	}
	materialCache := newMeshMaterialSignatureCache()
	materials, err := meshSetMaterials(data, cc.Config.Mesh, res, fs, cache, cc.Config.LinkedId, matchTexture, materialCache)
	if err != nil {
		return err
	}
	for i := range data.set.Meshes {
		data.set.Meshes[i].Material = materials[data.set.Meshes[i].Key]
	}
	if err := cookImportedGeometry(data, geometrySettings(fs), cc.VirtualizedGeometryMode(), cc.Config.Mesh != nil && cc.Config.Mesh.Foliage); err != nil {
		return err
	}
	serialized, err := data.set.SerializeWithOptions(kaiju_mesh.SerializeOptions{
		MeshTextureURIs: textureURIs,
	})
	if err != nil {
		return err
	}
	if err := atomicWrite(fs, res.ContentPath().String(), serialized); err != nil {
		return err
	}
	cc.Config.Mesh = cc.Config.Mesh.withSubmeshes(meshConfigSubmeshes(data.set, materials, cc.Config.Mesh))
	if err := WriteConfig(cc.Path, cc.Config, fs); err != nil {
		return err
	}
	cache.IndexCachedContent(cc)
	return nil
}

func meshSetMaterials(
	data meshImportPostProcData,
	old *MeshConfig,
	res *ImportResult,
	fs *project_file_system.FileSystem,
	cache *Cache,
	linkedId string,
	matchTexture func(string) rendering.MaterialTextureData,
	materialCache *meshMaterialSignatureCache,
) (map[string]string, error) {
	oldByKey := make(map[string]string)
	if old != nil {
		for i := range old.Submeshes {
			if old.Submeshes[i].Key != "" && old.Submeshes[i].Material != "" {
				oldByKey[old.Submeshes[i].Key] = old.Submeshes[i].Material
			}
		}
	}
	materials := make(map[string]string, len(data.set.Meshes))
	for i := range data.set.Meshes {
		key := data.set.Meshes[i].Key
		if matId := oldByKey[key]; matId != "" {
			materials[key] = matId
			continue
		}
		if i >= len(data.meshes) {
			continue
		}
		mat := meshMaterialData(data.meshes[i].Textures, meshImportIsAnimated(data, i), matchTexture)
		matName := meshImportMaterialName(data.set.Name, len(data.set.Meshes), data.set.Meshes[i].Name)
		matId, err := importOrFindMeshMaterial(mat, matName, res, fs, cache, linkedId, materialCache)
		if err != nil {
			return nil, err
		}
		materials[key] = matId
	}
	return materials, nil
}

func preserveMeshSetKeys(set *kaiju_mesh.KaijuMeshSet, old *MeshConfig) {
	if set == nil || old == nil || len(old.Submeshes) == 0 {
		return
	}
	type identity struct{ node, mesh string }
	oldByPair := make(map[identity]string, len(old.Submeshes))
	oldByKey := make(map[string]bool, len(old.Submeshes))
	oldByName := make(map[string]string, len(old.Submeshes))
	oldByNodeName := make(map[string]string, len(old.Submeshes))
	for i := range old.Submeshes {
		sub := old.Submeshes[i]
		if sub.Key == "" {
			continue
		}
		oldByKey[sub.Key] = true
		pair := identity{sub.NodeName, sub.Name}
		if _, ok := oldByPair[pair]; ok {
			oldByPair[pair] = "" // Ambiguous, prefer the existing key.
		} else {
			oldByPair[pair] = sub.Key
		}
		if sub.Name != "" && oldByName[sub.Name] == "" {
			oldByName[sub.Name] = sub.Key
		}
		if sub.NodeName != "" && oldByNodeName[sub.NodeName] == "" {
			oldByNodeName[sub.NodeName] = sub.Key
		}
	}
	used := make(map[string]int, len(set.Meshes))
	matched := make([]bool, len(set.Meshes))
	assign := func(i int, key string) {
		if !matched[i] && key != "" && used[key] == 0 {
			used[key] = 1
			matched[i] = true
			set.Meshes[i].Key = key
		}
	}
	// A re-export can reorder nodes with colliding normalized names.
	// Reserve exact identities before looking at order-dependent suffixes.
	for i := range set.Meshes {
		mesh := &set.Meshes[i]
		assign(i, oldByPair[identity{mesh.Node.Name, mesh.Name}])
	}
	for i := range set.Meshes {
		if key := set.Meshes[i].Key; oldByKey[key] {
			assign(i, key)
		}
	}
	for i := range set.Meshes {
		mesh := &set.Meshes[i]
		assign(i, oldByName[mesh.Name])
		assign(i, oldByNodeName[mesh.Node.Name])
	}
	for i := range set.Meshes {
		if !matched[i] {
			set.Meshes[i].Key = kaiju_mesh.StableMeshKey(set.Meshes[i].Key, i, used)
		}
	}
}

// Embedded images are children of the model, never separate authoring files.
func embeddedTexture(key string, raw []byte, res *ImportResult, root *project_file_system.FileSystem, c *Cache) (string, error) {
	parent, err := c.Read(res.Id)
	if err != nil {
		return "", err
	}
	id := childID(parent.Id(), key)
	if ext := meshEmbeddedTextureExtension(raw); ext != ".png" {
		img, err := textureData(ext, raw)
		if err != nil {
			return "", err
		}
		raw = img
	}
	product := fmt.Sprintf("%s/products/%x", project_file_system.EditorCache, sha256.Sum256(raw))
	if err := atomicWrite(root, product, raw); err != nil {
		return "", err
	}
	cfg := ContentConfig{ID: id, Type: "Texture", LinkedId: parent.Id(), Name: parent.Config.Name + " / " + key, Variant: key, Tags: parent.Config.variantTags(key)}
	c.IndexCachedContent(CachedContent{Path: parent.Path, Product: product, Config: cfg, Defaults: parent.Defaults, Virtual: true})
	res.Dependencies = append(res.Dependencies, ImportResult{Id: id, path: product, Category: Texture{}})
	return id, nil
}
