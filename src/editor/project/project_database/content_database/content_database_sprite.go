package content_database

import (
	"bytes"
	"fmt"
	"image"
	"io"
	"path"
	"strings"

	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/textures"
)

// Sprite is an editable native JSON document. Debug builds use the source
// directly. Release packaging emits the canonical v1 representation.
type Sprite struct{}

func init()                       { addCategory(Sprite{}) }
func (Sprite) TypeName() string   { return "Sprite" }
func (Sprite) ExtNames() []string { return []string{".sprite"} }

func (Sprite) Import(src string, _ *pfs.FileSystem) (ProcessedImport, error) {
	result, err := pathToTextData(src)
	if err == nil {
		_, err = visual2d.DecodeSprite(result.Variants[0].Data, "")
	}
	return result, err
}

func (c *Cache) SpriteRuntimeBytes(root *pfs.FileSystem, cc CachedContent) ([]byte, error) {
	raw, err := root.ReadFile(cc.Path)
	if err != nil {
		return nil, err
	}
	doc, err := visual2d.DecodeSprite(raw, cc.Id())
	if err != nil {
		return nil, err
	}
	sizes := make(map[string]matrix.Vec2i)
	for _, id := range doc.TextureIDs() {
		_, size, err := c.SpriteTexture(root, id)
		if err != nil {
			return nil, err
		}
		sizes[id] = size
	}
	if err := doc.Rig.ValidateLayerSizes(doc, func(id string) (matrix.Vec2i, error) {
		return sizes[id], nil
	}); err != nil {
		return nil, err
	}
	return doc.RuntimeBytes(sizes[doc.Texture])
}

// UIAssets resolves a CSS image reference to the files Studio must watch.
// Keep the region fragment local to the sprite when building the asset graph.
func (c *Cache) UIAssets(root *pfs.FileSystem, ref string) ([]string, error) {
	id, region, part := strings.Cut(ref, "#")
	cc, err := c.Read(id)
	if err == nil && !cc.Missing && !cc.Virtual && cc.Id() == id {
		if cc.Config.Type == "Texture" && !part {
			return []string{id}, nil
		}
		if cc.Config.Type == "Sprite" {
			if err := ValidateSourcePath(root, cc.Path); err != nil {
				return nil, err
			}
			data, err := root.ReadFile(cc.Path)
			if err != nil {
				return nil, err
			}
			doc, err := visual2d.DecodeSprite(data, id)
			if err != nil {
				return nil, err
			}
			if _, ok := doc.Region(region); !ok && (part || len(doc.Regions) != 1) {
				return nil, fmt.Errorf("choose a valid region in UI sprite %q", ref)
			}
			return []string{id, doc.Texture}, nil
		}
	}
	return nil, fmt.Errorf("expected a project texture ID or sprite region, got %q", ref)
}

// SpriteTexture reads the original editable image, including in a source-only
// headless session with no converted products. Check the manifest in case the
// cache predates a source move or replacement.
func (c *Cache) SpriteTexture(root *pfs.FileSystem, id string) ([]byte, matrix.Vec2i, error) {
	cc, err := c.Read(id)
	if err != nil || cc.Missing || cc.Virtual || cc.Config.Type != "Texture" {
		return nil, matrix.Vec2i{}, fmt.Errorf("missing sprite texture %q, expected a project texture", id)
	}
	if err := ValidateSourcePath(root, cc.Path); err != nil {
		return nil, matrix.Vec2i{}, err
	}
	m, err := ReadManifest(root, path.Dir(cc.Path))
	if err != nil {
		return nil, matrix.Vec2i{}, err
	}
	if m.Files[path.Base(cc.Path)].ID != id {
		return nil, matrix.Vec2i{}, fmt.Errorf("texture identity changed at %s", cc.Path)
	}
	f, err := root.Open(cc.Path)
	if err != nil {
		return nil, matrix.Vec2i{}, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, importBudget+1))
	if err != nil {
		return nil, matrix.Vec2i{}, err
	}
	if len(raw) > importBudget {
		return nil, matrix.Vec2i{}, fmt.Errorf("sprite texture exceeds 256 MiB")
	}
	var w, h int
	if textures.IsKTX(raw) {
		w, h, _, err = textures.BakedInfo(raw)
	} else {
		var cfg image.Config
		cfg, _, err = image.DecodeConfig(bytes.NewReader(raw))
		w, h = cfg.Width, cfg.Height
	}
	if err != nil {
		return nil, matrix.Vec2i{}, err
	}
	if w <= 0 || h <= 0 || int64(w)*int64(h) > 64<<20 {
		return nil, matrix.Vec2i{}, fmt.Errorf("invalid sprite image size %dx%d", w, h)
	}
	return raw, matrix.Vec2i{int32(w), int32(h)}, nil
}
