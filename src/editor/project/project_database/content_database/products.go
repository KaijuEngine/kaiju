package content_database

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// The local index is a memo of completed conversions. Bump this version when
// changing the product format or importer semantics.
const conversionVersion = 1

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
		switch strings.ToLower(filepath.Ext(cc.Path)) {
		case ".gltf", ".glb":
			buffers, err := meshBufferReferences(root, cc.Path)
			if err != nil {
				return ""
			}
			for _, buf := range buffers {
				if buf.URI == "" || strings.HasPrefix(buf.URI, "data:") {
					continue
				}
				path := meshFastExternalURIPath(cc.Path, buf.URI)
				name := filepath.ToSlash(path)
				if !inContent(name) || !strings.EqualFold(filepath.Ext(name), ".bin") || ValidateSourcePath(root, name) != nil {
					return ""
				}
				data, err := root.ReadFile(path)
				if err != nil {
					return ""
				}
				fmt.Fprintln(h, path, sha256.Sum256(data))
			}
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil))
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
