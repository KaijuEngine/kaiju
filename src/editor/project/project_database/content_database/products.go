package content_database

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// The local index is a memo of completed conversions. Bump this version when
// changing the product format or importer semantics.
const conversionVersion = 2 // Reserve generated submesh keys across re-exports.

type productRecord struct {
	Input        string
	Product      string
	Dependencies []string       `json:",omitempty"`
	Children     []productChild `json:",omitempty"`
}
type productChild struct {
	ID, Name, Type, Variant, Product string
}

func conversionRecord(root *pfs.FileSystem, cc CachedContent, hash string, byPath map[string]string, entries []CachedContent) *productRecord {
	r := &productRecord{Product: cc.Product, Dependencies: cc.Dependencies}
	r.Input = productInput(root, cc, hash, cc.Dependencies, byPath)
	for _, e := range entries {
		if e.Virtual && e.Config.LinkedId == cc.Id() {
			r.Children = append(r.Children, productChild{e.Id(), e.Config.Name, e.Config.Type, e.Config.Variant, e.Product})
		}
	}
	return r
}

// Include the IDs of referenced images and the contents of external buffers.
// A change to an unrelated material should never trigger a mesh conversion.
func productInput(root *pfs.FileSystem, cc CachedContent, hash string, dependencies []string, byPath map[string]string) string {
	h := sha256.New()
	fmt.Fprintln(h, conversionVersion, runtime.GOOS, runtime.GOARCH, hash, cc.Id(), cc.Path)
	enc := json.NewEncoder(h)
	_ = enc.Encode(cc.Config.Mesh)
	for _, path := range dependencies {
		fmt.Fprintln(h, path, byPath[path])
	}
	switch cc.Config.Type {
	case "Font":
		entries, err := root.ReadDir(pfs.SrcCharsetFolder)
		if err != nil {
			return ""
		}
		for _, entry := range entries {
			if filepath.Ext(entry.Name()) != ".txt" {
				continue
			}
			raw, err := root.ReadFile(filepath.Join(pfs.SrcCharsetFolder, entry.Name()))
			if err != nil {
				return ""
			}
			fmt.Fprintln(h, entry.Name(), sha256.Sum256(raw))
		}
	case "Mesh":
		// Hash only the policy that applies. Folder changes must not invalidate
		// an explicit asset choice or a closer folder override.
		fmt.Fprintln(h, vg.BlobFormat, vg.CookVersion)
		if mode := cc.VirtualizedGeometryMode(); mode == "" {
			s := geometrySettings(root)
			fmt.Fprintln(h, s.Enabled, s.MinimumTriangles)
		} else if cc.Config.Mesh == nil || cc.Config.Mesh.VirtualizedGeometry == "" {
			fmt.Fprintln(h, mode)
		}
		if err := hashMeshBuffers(h, root, cc.Path); err != nil {
			return ""
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func hashMeshBuffers(h io.Writer, root *pfs.FileSystem, source string) error {
	switch strings.ToLower(filepath.Ext(source)) {
	case ".gltf", ".glb":
	default:
		return nil
	}
	buffers, err := meshBufferReferences(root, source)
	if err != nil {
		return err
	}
	for _, buf := range buffers {
		if buf.URI == "" || strings.HasPrefix(buf.URI, "data:") {
			continue
		}
		path := meshFastExternalURIPath(source, buf.URI)
		name := filepath.ToSlash(path)
		if !inContent(name) || !strings.EqualFold(filepath.Ext(name), ".bin") || ValidateSourcePath(root, name) != nil {
			return errors.New("invalid external geometry buffer")
		}
		data, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		// Approvals travel with the material across host operating systems.
		fmt.Fprintln(h, name, sha256.Sum256(data))
	}
	return nil
}

func BakeTextureDigest(raw []byte, filter string) string {
	return withFilter(fmt.Sprintf("%x", sha256.Sum256(raw)), filter)
}

func withFilter(digest, filter string) string {
	if filter == "" {
		return digest
	}
	return fmt.Sprintf("filtered:%x", sha256.Sum256([]byte(digest+"|"+strings.ToLower(filter))))
}

// Only graph samples using the project texture filter depend on that
// metadata. Legacy digests and published data textures describe bytes alone.
func MatchesBakeDependency(root *pfs.FileSystem, cache *Cache, id, expected string) bool {
	got, err := BakeDependencyDigest(root, cache, id)
	if err != nil {
		return false
	}
	if want, ok := strings.CutPrefix(expected, "sampled:"); ok {
		cc, err := cache.Read(id)
		return err == nil && cc.Config.Type == "Texture" && withFilter(got, cc.Filter()) == want
	}
	return got == expected
}

// BakeDependencyDigest is shared by bake, publish, approval and packaging.
// Geometry depends on the source and its binary companions, independent of
// which platform's processed mesh cache happens to be present.
func BakeDependencyDigest(root *pfs.FileSystem, cache *Cache, id string) (string, error) {
	if root == nil || cache == nil {
		return "", errors.New("missing bake asset database")
	}
	var path string
	mesh := false
	switch id {
	case assets.TextureSquare, assets.TextureBlankSquare, assets.TexturePBRDefaultNormal, assets.TexturePBRDefaultMetallicRough:
		path = pfs.StockFolder + "/" + id
	default:
		cc, err := cache.Read(id)
		if err != nil || cc.Missing || (cc.Config.Type != "Texture" && cc.Config.Type != "Mesh") {
			return "", fmt.Errorf("missing bake dependency %q", id)
		}
		path = cc.ContentPath()
		if cc.Config.Type == "Mesh" {
			mesh = true
			path = cc.Path
		}
	}
	f, err := root.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	if mesh {
		if err = hashMeshBuffers(h, root, path); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

// GLB can reference external buffers just like glTF. Read only the JSON
// chunk when checking a cached conversion, leaving large binary chunks alone.
func meshBufferReferences(root *pfs.FileSystem, name string) ([]struct{ URI string }, error) {
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var reader io.Reader = f
	if strings.EqualFold(filepath.Ext(name), ".glb") {
		var header [20]byte
		if _, err := io.ReadFull(f, header[:]); err != nil {
			return nil, err
		}
		le := binary.LittleEndian
		if string(header[:4]) != string(fastGLBMagic[:]) || le.Uint32(header[4:8]) != 2 || le.Uint32(header[16:20]) != fastGLBJSONChunkType {
			return nil, fmt.Errorf("invalid GLB JSON header in %s", name)
		}
		reader = io.LimitReader(f, int64(le.Uint32(header[12:16])))
	}
	var doc struct{ Buffers []struct{ URI string } }
	if err := json.NewDecoder(reader).Decode(&doc); err != nil {
		return nil, err
	}
	return doc.Buffers, nil
}

func (r *productRecord) restore(root *pfs.FileSystem, c *Cache, cc CachedContent, hash string, byPath map[string]string) bool {
	if r == nil || r.Input == "" || r.Input != productInput(root, cc, hash, r.Dependencies, byPath) {
		return false
	}
	valid := func(path string) bool {
		return strings.HasPrefix(filepath.ToSlash(filepath.Clean(path)), pfs.EditorCache+"/") && root.FileExists(path)
	}
	if !valid(r.Product) {
		return false
	}
	for _, child := range r.Children {
		if !valid(child.Product) {
			return false
		}
	}
	cc.Product = r.Product
	cc.Dependencies = r.Dependencies
	if cc.Config.LinkedId == "" {
		cc.Config.LinkedId = cc.Id()
	}
	c.IndexCachedContent(cc)
	for _, child := range r.Children {
		cfg := ContentConfig{ID: child.ID, LinkedId: cc.Id(), Name: child.Name, Type: child.Type, Variant: child.Variant, Tags: cc.Config.variantTags(child.Variant)}
		c.IndexCachedContent(CachedContent{Path: cc.Path, Product: child.Product, Config: cfg, Virtual: true, Defaults: cc.Defaults})
	}
	return true
}
