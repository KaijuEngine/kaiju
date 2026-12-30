package content_database

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"go/format"
	"go/token"
	"io/fs"
	"os"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring/materialcook"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/textures"
	vg "kaijuengine.com/rendering/virtual_geometry"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// RefreshDebugIndex rebuilds only the derived debug files. A source-only
// document must never replace a converted runtime product with its raw file.
func RefreshDebugIndex(root *pfs.FileSystem, entryKey, stage string) error {
	c, err := ReadSources(root)
	if err != nil {
		return err
	}
	if err := c.restoreProducts(root); err != nil {
		return err
	}
	return c.WriteDebugIndex(root, entryKey, stage)
}

func (c *Cache) restoreProducts(root *pfs.FileSystem) error {
	data, err := optionalBytes(root, historyPath)
	if err != nil {
		return err
	}
	var history map[string]fingerprint
	if len(data) > 0 {
		if err := json.Unmarshal(data, &history); err != nil {
			return fmt.Errorf("read %s: %w", historyPath, err)
		}
	}
	sources := c.List()
	byPath := map[string]string{}
	for _, cc := range sources {
		if !cc.Virtual {
			byPath[cc.Path] = cc.Id()
		}
	}
	for _, cc := range sources {
		cat, ok := CategoryFromTypeName(cc.Config.Type)
		if cc.Virtual || !ok || !needsProduct(cat, cc.Path) {
			continue
		}
		fp, err := fingerprintFile(root, cc.Path, fingerprint{})
		if err != nil {
			return err
		}
		if !history[cc.Id()].Conversion.restore(root, c, cc, fp.Hash, byPath) {
			return fmt.Errorf("%s needs conversion, reimport it or rebuild the project", cc.Path)
		}
	}
	return nil
}

func (c *Cache) WriteDebugIndex(root *pfs.FileSystem, entryKey, stage string) error {
	return c.WriteDebugIndexWithProducts(root, entryKey, stage, nil)
}

// StreamingMaterialSettings reads texture metadata for a single Studio graph.
func StreamingMaterialSettings(root *pfs.FileSystem, raw []byte, entries []CachedContent) (map[string]materials.VirtualTexture, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	var header struct {
		Textures []rendering.MaterialTextureData
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return nil, err
	}
	if len(header.Textures) == 0 {
		return nil, nil
	}
	ids := map[string]bool{}
	for _, slot := range header.Textures {
		ids[slot.Texture] = true
	}
	return virtualTextures(root, entries, ids)
}

// DebugMaterialPath keeps old Studio graphs editable while Play and D3D12
// translation both read the same current, derived program.
func DebugMaterialPath(root *pfs.FileSystem, cc CachedContent, streaming map[string]materials.VirtualTexture) (string, error) {
	path := cc.ContentPath()
	raw, err := root.ReadFile(path)
	if err != nil {
		return "", err
	}
	// Source bytes need not change when a texture switches streaming mode.
	// Include the effective settings for the referenced textures in the key.
	key := raw
	if len(streaming) > 0 {
		var header struct {
			Textures []rendering.MaterialTextureData
		}
		if err := json.Unmarshal(raw, &header); err != nil {
			return "", err
		}
		for _, slot := range header.Textures {
			if v, ok := streaming[slot.Texture]; ok {
				key = fmt.Appendf(key, "|%d,%d,%d,%t,%d,%d", v.TextureID, v.Width, v.Height, v.Linear, v.UDIMCols, v.UDIMRows)
			}
		}
	}
	product := fmt.Sprintf("%s/materials/%d-svt3-rvt%d-%s.material", pfs.DebugFolder, rendering.MaterialLightingVersion, rendering.MaterialRVTVersion, ms.Digest(key))
	if root.FileExists(product) {
		return product, nil
	}
	data, changed, err := materialcook.UpgradeVirtual(context.Background(), raw, streaming)
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	if !changed {
		return path, nil
	}
	return product, atomicWrite(root, product, data)
}

// WriteDebugIndexWithProducts publishes target-specific, content-addressed
// products before replacing the index consumed by a debug game.
func (c *Cache) WriteDebugIndexWithProducts(root *pfs.FileSystem, entryKey, stage string, products map[string][]byte) error {
	// Opening a project and saving a headless document also publish this
	// index, without going through the build's SDK preflight.
	if err := root.CheckLightingCompatibility(); err != nil {
		return err
	}
	if err := c.CheckConversions(); err != nil {
		return err
	}
	lights, err := lighting.ReadProject(root)
	if err != nil {
		return fmt.Errorf("read %s: %w", lighting.ProjectPath, err)
	}
	paths := map[string]string{}
	streaming, err := c.VirtualTextures(root)
	if err != nil {
		return err
	}
	for _, cc := range c.List() {
		if cc.Missing || cc.IsTerrain() {
			continue
		}
		paths[cc.Id()] = cc.ContentPath()
		if cc.Config.Type == "RVT" {
			raw, err := PackageRVTBake(root, cc.Id())
			if err != nil {
				return err
			}
			if raw != nil {
				paths[vt.BakeKey(cc.Id())] = RVTBakePath(cc.Id())
			}
		}
		if cc.Config.VirtualTexture != "" {
			product, err := VirtualTexturePath(root, cc)
			if err != nil {
				return fmt.Errorf("publish streaming virtual texture %s: %w", cc.Path, err)
			}
			for _, alias := range []string{cc.Id(), cc.Path, strings.TrimPrefix(cc.Path, "Content/")} {
				paths[vt.AssetKey(alias)] = product
			}
		}
		if cc.Config.Type == "Material" {
			paths[cc.Id()], err = DebugMaterialPath(root, cc, streaming)
			if err != nil {
				return err
			}
		}
		if cc.Config.Type == "Stage" {
			if err := c.debugNavigation(root, cc, paths); err != nil {
				return err
			}
		}
		if filter := cc.Filter(); filter != "" {
			paths["#filter/"+cc.Id()] = filter
		}
		if meta := cc.TextureMetaJSON(); meta != "" {
			paths["#texturemeta/"+cc.Id()] = meta
		}
		if !cc.Virtual {
			for _, path := range []string{cc.Path, strings.TrimPrefix(cc.Path, "Content/")} {
				paths[path] = paths[cc.Id()]
				if cc.Filter() != "" {
					paths["#filter/"+path] = cc.Filter()
				}
				if meta := cc.TextureMetaJSON(); meta != "" {
					paths["#texturemeta/"+path] = meta
				}
			}
		}
	}
	paths[entryKey] = pfs.DebugFolder + "/" + entryKey
	if err := atomicWrite(root, paths[entryKey], []byte(stage)); err != nil {
		return err
	}
	paths[lighting.AssetKey] = pfs.DebugFolder + "/" + lighting.AssetKey
	lights = c.debugGI(root, lights, paths)
	if err := writeJSON(root, paths[lighting.AssetKey], lights); err != nil {
		return err
	}
	if raw, e := root.ReadFile(pfs.ProjectConfigFile); e == nil {
		var cfg struct {
			Display       display.Settings
			PixelsPerUnit *float32
		}
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return err
		}
		if _, err := cfg.Display.Parse(); err != nil {
			return err
		}
		if cfg.PixelsPerUnit != nil {
			if !textures.ValidPPU(*cfg.PixelsPerUnit) {
				return fmt.Errorf("invalid pixels per unit: %v", *cfg.PixelsPerUnit)
			}
			paths[textures.ProjectPPUKey] = pfs.DebugFolder + "/" + textures.ProjectPPUKey
			if err := writeJSON(root, paths[textures.ProjectPPUKey], *cfg.PixelsPerUnit); err != nil {
				return err
			}
		}
		if cfg.Display != (display.Settings{}) {
			paths[display.AssetKey] = pfs.DebugFolder + "/" + display.AssetKey
			if err := writeJSON(root, paths[display.AssetKey], cfg.Display); err != nil {
				return err
			}
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	paths[vg.SettingsKey] = pfs.DebugFolder + "/" + vg.SettingsKey
	if err := writeJSON(root, paths[vg.SettingsKey], geometrySettings(root)); err != nil {
		return err
	}
	for key, data := range products {
		if !fs.ValidPath(key) || !strings.HasPrefix(key, "#dxil/") || strings.Contains(key, "\\") {
			return fmt.Errorf("invalid debug product key %q", key)
		}
		paths[key] = pfs.DebugFolder + "/" + key
		if err := atomicWrite(root, paths[key], data); err != nil {
			return err
		}
	}
	return writeJSON(root, pfs.DebugFolder+"/paths.json", paths)
}

const goContentPath = "src/gamecontent/content_gen.go"

func (c *Cache) generateGo(root *pfs.FileSystem) error {
	var lines []string
	seen := map[string]bool{}
	for _, cc := range c.List() {
		name := cc.Config.Export
		if name == "" || cc.Virtual || cc.IsTerrain() {
			continue
		}
		if !token.IsIdentifier(name) || !token.IsExported(name) || seen[name] {
			return fmt.Errorf("invalid or duplicate Go content name %q", name)
		}
		seen[name] = true
		lines = append(lines, fmt.Sprintf("const %s = %q\n", name, cc.Id()))
	}
	if len(lines) == 0 && !root.Exists(goContentPath) {
		return nil
	}
	slices.Sort(lines)
	const header = "// Code generated by Kaiju. DO NOT EDIT.\n"
	if before, err := root.ReadFile(goContentPath); err == nil && !bytes.HasPrefix(before, []byte(header)) {
		return fmt.Errorf("%s contains user code", goContentPath)
	}
	src, err := format.Source([]byte(header + "package gamecontent\n" + strings.Join(lines, "")))
	if err != nil {
		return err
	}
	return atomicWrite(root, goContentPath, src)
}

func (c *Cache) Expose(root *pfs.FileSystem, id, name string) error {
	cc, err := c.Read(id)
	if err != nil {
		return err
	}
	if cc.Virtual {
		return fmt.Errorf("expose the parent of %s", cc.Path)
	}
	if cc.IsTerrain() && name != "" {
		return fmt.Errorf("publish %s to Stage to expose its runtime assets", cc.Path)
	}
	before := cc
	cc.Config.Export = strings.TrimSpace(name)
	c.IndexCachedContent(cc)
	if err := c.generateGo(root); err != nil {
		c.IndexCachedContent(before)
		return err
	}
	if err := WriteConfig(cc.Path, cc.Config, root); err != nil {
		c.IndexCachedContent(before)
		_ = c.generateGo(root)
		return err
	}
	return nil
}
