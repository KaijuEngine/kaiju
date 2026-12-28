// Copyright (c) 2015-present Brent Farris. MIT License.

package content_database

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/authoring/materialcook"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering/textures"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func validVirtualTextureMode(mode string) bool {
	mode = strings.TrimPrefix(mode, "udim-")
	return mode == "linear" || mode == "srgb" || mode == "normal"
}

func (cc CachedContent) CanSetVirtualTexture() bool {
	return !cc.Virtual && !cc.Missing && cc.Config.Type == "Texture"
}

// VirtualTextureMode returns the public inspector spelling. Ordinary files
// use the empty manifest value so old projects require no migration.
func (cc CachedContent) VirtualTextureMode() string {
	if cc.Config.VirtualTexture == "" {
		return "off"
	}
	return cc.Config.VirtualTexture
}

// SetVirtualTexture cooks the page product before publishing the setting.
// Re-read under the folder lock to preserve unrelated metadata edits.
func (c *Cache) SetVirtualTexture(ctx context.Context, root *pfs.FileSystem, id, mode string) ([]string, error) {
	// Several textures can share a material. Build its proposed bindings
	// from one snapshot and only publish after all dependants compile.
	root.Lock("streaming texture settings")
	defer root.Unlock("streaming texture settings")
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cc, err := c.Read(id)
	if err != nil {
		return nil, err
	}
	if !cc.CanSetVirtualTexture() {
		return nil, fmt.Errorf("expected a raster texture source for %s", id)
	}
	if err := ValidateSourcePath(root, cc.Path); err != nil {
		return nil, err
	}
	if mode == "off" {
		mode = ""
	} else if !validVirtualTextureMode(mode) {
		return nil, fmt.Errorf("invalid streaming virtual texture mode %q", mode)
	}
	before := cc.Config.VirtualTexture
	cc.Config.VirtualTexture = mode
	cc.VirtualTextureProduct = ""
	cc.udim = nil
	if mode != "" {
		cc.VirtualTextureProduct, err = buildVirtualTexture(root, &cc)
		if err != nil {
			return nil, fmt.Errorf("build %s: %w", cc.Path, err)
		}
	}
	changes, err := c.virtualMaterialChanges(ctx, root, cc)
	if err != nil {
		return nil, err
	}
	dir, name := filepath.Dir(cc.Path), filepath.Base(cc.Path)
	key := ManifestPath(dir)
	root.Lock(key)
	defer root.Unlock(key)
	if err := regularProjectFile(root, key); err != nil {
		return nil, err
	}
	m, err := ReadManifest(root, dir)
	if err != nil {
		return nil, err
	}
	cfg := m.Files[name]
	if cfg.ID != id || cfg.VirtualTexture != before {
		return nil, fmt.Errorf("content changed during conversion of %s, refresh and retry", cc.Path)
	}
	ids := make([]string, 0, len(changes))
	rollback := func(err error) ([]string, error) {
		for i := len(ids) - 1; i >= 0; i-- {
			r := changes[i]
			err = errors.Join(err, r.write(root, r.after, r.before))
		}
		return nil, err
	}
	for _, r := range changes {
		if err := ctx.Err(); err != nil {
			return rollback(err)
		}
		if err := r.write(root, r.before, r.after); err != nil {
			return rollback(err)
		}
		ids = append(ids, r.id)
	}
	if err := ctx.Err(); err != nil {
		return rollback(err)
	}
	if cfg.VirtualTexture != mode {
		cfg.VirtualTexture = mode
		m.Files[name] = cfg
		if err := WriteManifest(root, dir, m); err != nil {
			return rollback(err)
		}
	}
	// Filters or sprite metadata may have changed during a long conversion.
	// Publish only the streaming fields on the latest cache entry.
	c.mutex.Lock()
	if idx, ok := c.lookup[id]; ok {
		entry := &c.cache[idx]
		entry.Config.VirtualTexture = mode
		entry.VirtualTextureProduct = cc.VirtualTextureProduct
		entry.udim = cc.udim
		entry.conversionErr = nil
	}
	c.mutex.Unlock()
	return ids, nil
}

type virtualMaterialChange struct {
	id, path      string
	before, after []byte
}

func (r virtualMaterialChange) write(root *pfs.FileSystem, expected, next []byte) error {
	current, err := root.ReadFile(r.path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, expected) {
		return fmt.Errorf("%s changed while building streaming bindings", r.path)
	}
	return atomicWrite(root, r.path, next)
}

func (c *Cache) virtualMaterialChanges(ctx context.Context, root *pfs.FileSystem, texture CachedContent) ([]virtualMaterialChange, error) {
	entries := c.List()
	for i := range entries {
		if entries[i].Id() == texture.Id() {
			entries[i] = texture
			break
		}
	}
	products, err := virtualTextures(root, entries, nil)
	if err != nil {
		return nil, err
	}
	var changes []virtualMaterialChange
	for _, cc := range entries {
		if cc.Missing || cc.Virtual || cc.Config.Type != "Material" || cc.Product != "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := ValidateSourcePath(root, cc.Path); err != nil {
			return nil, err
		}
		raw, err := root.ReadFile(cc.Path)
		if err != nil {
			return nil, err
		}
		var probe struct{ Textures []struct{ Texture string } }
		if json.Unmarshal(raw, &probe) != nil {
			continue
		}
		used := false
		for _, slot := range probe.Textures {
			if slot.Texture == texture.Id() || slot.Texture == texture.Path || slot.Texture == strings.TrimPrefix(texture.Path, "Content/") {
				used = true
				break
			}
		}
		if !used {
			continue
		}
		compiled, changed, err := materialcook.UpgradeVirtual(ctx, raw, products)
		if err != nil {
			return nil, fmt.Errorf("update %s: %w", cc.Path, err)
		}
		if !changed {
			continue
		}
		changes = append(changes, virtualMaterialChange{cc.Id(), cc.Path, raw, compiled})
	}
	return changes, nil
}

func virtualEncoding(mode string) vt.Encoding {
	switch strings.TrimPrefix(mode, "udim-") {
	case "srgb":
		return vt.SRGB
	case "normal":
		return vt.Normal
	default:
		return vt.Linear
	}
}

func virtualImageInfo(r io.ReadSeeker) (width, height int, format string, err error) {
	var prefix [12]byte
	if _, err := io.ReadFull(r, prefix[:]); err != nil {
		return 0, 0, "", err
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return 0, 0, "", err
	}
	if textures.IsKTX(prefix[:]) {
		w, h, f, err := textures.BakedHeader(r)
		if err == nil && textures.BakedChannels(f) != textures.BakedPixelBytes(f) {
			return 0, 0, "", fmt.Errorf("streaming virtual textures require 8-bit channels, got %s", f)
		}
		return w, h, f, err
	}
	info, _, err := image.DecodeConfig(r)
	if err != nil {
		return 0, 0, "", err
	}
	if info.Width <= 0 || info.Height <= 0 || info.Width > 65536 || info.Height > 65536 {
		return 0, 0, "", fmt.Errorf("unsupported virtual texture dimensions %dx%d", info.Width, info.Height)
	}
	return info.Width, info.Height, "", nil
}

func virtualImage(raw []byte) (*image.NRGBA, error) {
	w, h, format, err := virtualImageInfo(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	rect := image.Rect(0, 0, w, h)
	if format != "" {
		data, err := textures.ReadBaked(raw)
		if err != nil {
			return nil, err
		}
		channels := textures.BakedChannels(format)
		if channels == 4 {
			return &image.NRGBA{Rect: rect, Stride: w * 4, Pix: data.Mem}, nil
		}
		// Missing KTX channels sample as zero except for alpha.
		img := image.NewNRGBA(rect)
		for i := range w * h {
			img.Pix[4*i+3] = 255
			copy(img.Pix[4*i:4*i+channels], data.Mem[i*channels:(i+1)*channels])
		}
		return img, nil
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	if n, ok := src.(*image.NRGBA); ok {
		return n, nil
	}
	img := image.NewNRGBA(rect)
	draw.Draw(img, rect, src, src.Bounds().Min, draw.Src)
	return img, nil
}

// VirtualTexturePath returns the extra, content-addressed page file. The
// source and regular converted texture always retain their original IDs.
func VirtualTexturePath(root *pfs.FileSystem, cc CachedContent) (string, error) {
	return buildVirtualTexture(root, &cc)
}

func buildVirtualTexture(root *pfs.FileSystem, cc *CachedContent) (string, error) {
	fp, err := fingerprintFile(root, cc.Path, fingerprint{})
	if err != nil {
		return "", err
	}
	return virtualTextureProduct(root, cc, fp.Hash)
}

func virtualTextureProduct(root *pfs.FileSystem, cc *CachedContent, hash string) (string, error) {
	if !cc.CanSetVirtualTexture() || !validVirtualTextureMode(cc.Config.VirtualTexture) {
		return "", fmt.Errorf("%s is not a streaming virtual texture", cc.Path)
	}
	mode := cc.Config.VirtualTexture
	var set udimSet
	if strings.HasPrefix(mode, "udim-") {
		var err error
		set, err = readUDIM(root, *cc)
		if err != nil {
			return "", err
		}
		hash, err = set.fingerprint(root, hash)
		if err != nil {
			return "", err
		}
		cc.udim = &set.UDIMLayout
	}
	key := sha256.Sum256([]byte("svt1/" + mode + "/" + hash))
	path := fmt.Sprintf("%s/svt/%x.svt", pfs.EditorCache, key)
	root.Lock(path)
	defer root.Unlock(path)
	if err := regularProjectFile(root, path); err != nil {
		return "", err
	}
	if f, err := root.Open(path); err == nil {
		info, statErr := f.Stat()
		valid := false
		if statErr == nil {
			p, err := vt.Open(f, info.Size())
			valid = err == nil && p.Encoding == virtualEncoding(mode)
		}
		f.Close()
		if valid {
			return path, nil
		}
	}
	var product []byte
	var err error
	if len(set.Tiles) > 0 {
		product, err = set.encode(root, virtualEncoding(mode))
	} else {
		img, readErr := readVirtualImage(root, cc.Path, hash)
		if readErr != nil {
			return "", readErr
		}
		product, err = vt.Encode(img, virtualEncoding(mode))
	}
	if err != nil {
		return "", err
	}
	return path, atomicWrite(root, path, product)
}

func readVirtualImage(root *pfs.FileSystem, name, hash string) (*image.NRGBA, error) {
	raw, err := root.ReadFile(name)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != hash {
		return nil, fmt.Errorf("source %s changed during conversion, refresh the content index", name)
	}
	return virtualImage(raw)
}

func virtualImageDimensions(root *pfs.FileSystem, name string) (int, int, error) {
	f, err := root.Open(name)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	w, h, _, err := virtualImageInfo(f)
	if err != nil {
		return 0, 0, fmt.Errorf("read %s: %w", name, err)
	}
	return w, h, nil
}

// VirtualTextures supplies Material Studio with dimensions and stable
// feedback IDs. Reading graph settings never decodes a page or image.
func (c *Cache) VirtualTextures(root *pfs.FileSystem) (map[string]materials.VirtualTexture, error) {
	return c.VirtualTexturesFor(root, nil)
}

func (c *Cache) VirtualTexturesFor(root *pfs.FileSystem, assets map[string]bool) (map[string]materials.VirtualTexture, error) {
	return virtualTextures(root, c.List(), assets)
}

func virtualTextures(root *pfs.FileSystem, entries []CachedContent, assets map[string]bool) (map[string]materials.VirtualTexture, error) {
	result := map[string]materials.VirtualTexture{}
	ids := map[uint32]string{}
	for _, cc := range entries {
		if !cc.CanSetVirtualTexture() || cc.Config.VirtualTexture == "" {
			continue
		}
		if assets != nil && !assets[cc.Id()] && !assets[cc.Path] && !assets[strings.TrimPrefix(cc.Path, "Content/")] {
			continue
		}
		id := materials.VirtualTextureID(cc.Id())
		if prev := ids[id]; prev != "" && prev != cc.Id() {
			return nil, fmt.Errorf("streaming virtual textures %s and %s have conflicting feedback IDs", prev, cc.Id())
		}
		ids[id] = cc.Id()
		v := materials.VirtualTexture{Linear: virtualEncoding(cc.Config.VirtualTexture) != vt.SRGB, TextureID: id}
		layout, err := cc.UDIMInfo(root)
		if err != nil {
			return nil, err
		}
		if layout != nil {
			v.Width, v.Height = layout.Width, layout.Height
			v.UDIMCols, v.UDIMRows = layout.Columns, layout.Rows
		} else {
			v.Width, v.Height, err = virtualImageDimensions(root, cc.Path)
			if err != nil {
				return nil, err
			}
		}
		for _, alias := range []string{cc.Id(), cc.Path, strings.TrimPrefix(cc.Path, "Content/")} {
			if old, ok := result[alias]; ok && old.TextureID != id {
				return nil, fmt.Errorf("ambiguous streaming virtual texture reference %s", alias)
			}
			result[alias] = v
		}
	}
	return result, nil
}
