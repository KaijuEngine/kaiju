package automation

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"strings"

	"kaijuengine.com/editor/authoring"
	ms "kaijuengine.com/editor/authoring/materialstudio"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/assets/svg"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// The preview uses the first material sampler, with a stage texture override
// taking precedence. It never compiles user shaders or executes project code.
type previewMaterial struct {
	texture string
	lit     bool
}

func (s *previewScene) material(d *Document, e *stages.EntityDescription) (previewMaterial, error) {
	mat, ok := s.materials[e.Material]
	if !ok {
		if e.Material == assets.MaterialDefinitionPBROpaque {
			mat.lit = true
		} else if e.Material != "" && !authoring.SingleTextureMaterial(e.Material) {
			file, err := sourceFile(d, e.Material, "Material")
			if err != nil {
				return mat, err
			}
			defer file.Close()
			var data rendering.MaterialData
			if err := json.NewDecoder(io.LimitReader(file, 128<<20)).Decode(&data); err != nil {
				return mat, err
			}
			mat.lit = data.IsLit
			if len(data.Textures) > 0 {
				mat.texture = data.Textures[0].Texture
			}
		}
		s.materials[e.Material] = mat
	}
	if len(e.Textures) > 0 && e.Textures[0] != "" {
		mat.texture = e.Textures[0]
	}
	if mat.texture == assets.TextureSquare {
		mat.texture = ""
	}
	return mat, nil
}

func sourceFile(d *Document, id, kind string) (io.ReadSeekCloser, error) {
	if d.Cache == nil || d.Files == nil {
		return nil, errors.New("material capture requires a project")
	}
	cc, err := d.Cache.Read(id)
	if err != nil || cc.Missing || !cc.MatchesType(kind) {
		return nil, fmt.Errorf("missing %s asset %q", kind, id)
	}
	file := cc.Path
	if cc.Virtual {
		if err := db.ValidateTextureProduct(d.Files, cc); err != nil {
			return nil, err
		}
		file = cc.ContentPath()
	} else if err := db.ValidateSourcePath(d.Files, file); err != nil {
		return nil, err
	}
	return d.Files.Open(file)
}

// Store one copy of each referenced texture before the triangle records.
// Pixels use the same RGBA byte order as the output buffer.
func (s *previewScene) textures(ctx context.Context, d *Document) ([]uint32, error) {
	var atlas []uint32
	offsets := make(map[string]uint32)
	for i := range s.surfaces {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		obj := &s.surfaces[i]
		key := obj.material.texture
		if key == "" {
			continue
		}
		offset, ok := offsets[key]
		if !ok {
			offset = uint32(len(atlas))
			var err error
			atlas, err = appendTexture(d, atlas, key)
			if err != nil {
				return nil, fmt.Errorf("texture for %q: %w", obj.name, err)
			}
			offsets[key] = offset
		}
		obj.texOffset = offset
	}
	return atlas, nil
}

func appendTexture(d *Document, atlas []uint32, key string) ([]uint32, error) {
	if textures.IsEmbeddedBaked(key) {
		raw, err := textures.EmbeddedBaked(key)
		if err != nil {
			return nil, err
		}
		return appendBakedTexture(atlas, raw)
	}
	file, err := sourceFile(d, ms.TextureID(key), "Texture")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if cc, err := d.Cache.Read(ms.TextureID(key)); err == nil && cc.Config.Type == "SVG" {
		raw, err := io.ReadAll(io.LimitReader(file, svg.MaxSourceBytes+1))
		if err != nil {
			return nil, err
		}
		cfg, _, err := textures.DecodeConfig(raw)
		if err != nil {
			return nil, err
		}
		if cfg.Width*cfg.Height > 8<<20-len(atlas)-2 {
			return nil, errors.New("preview exceeds the 8 megapixel texture budget")
		}
		img, err := textures.RasterizeSVG(raw, 0, 0)
		if err != nil {
			return nil, err
		}
		return appendPreviewPixels(atlas, img), nil
	}
	var prefix [12]byte
	if _, err = io.ReadFull(file, prefix[:]); err != nil {
		return nil, err
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	if strings.HasPrefix(key, textures.BakedData) || textures.IsKTX(prefix[:]) {
		raw, err := io.ReadAll(io.LimitReader(file, (128<<20)+256))
		if err != nil {
			return nil, err
		}
		return appendBakedTexture(atlas, raw)
	}
	cfg, _, err := image.DecodeConfig(io.LimitReader(file, 1<<20))
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 8<<20-len(atlas)-2 {
		return nil, errors.New("preview exceeds the 8 megapixel texture budget")
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	src, _, err := image.Decode(io.LimitReader(file, 64<<20))
	if err != nil {
		return nil, err
	}
	if src.Bounds().Dx() != cfg.Width || src.Bounds().Dy() != cfg.Height {
		return nil, errors.New("texture dimensions changed")
	}
	img := image.NewNRGBA(image.Rect(0, 0, cfg.Width, cfg.Height))
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	return appendPreviewPixels(atlas, img), nil
}

func appendBakedTexture(atlas []uint32, raw []byte) ([]uint32, error) {
	w, h, _, err := textures.BakedInfo(raw)
	if err != nil {
		return nil, err
	}
	if w*h > 8<<20-len(atlas)-2 {
		return nil, errors.New("preview exceeds the 8 megapixel texture budget")
	}
	img, err := textures.BakedThumbnail(raw)
	if err != nil {
		return nil, err
	}
	return appendPreviewPixels(atlas, img), nil
}

func appendPreviewPixels(atlas []uint32, img *image.NRGBA) []uint32 {
	atlas = append(atlas, uint32(img.Rect.Dx()), uint32(img.Rect.Dy()))
	for i := 0; i < len(img.Pix); i += 4 {
		atlas = append(atlas, binary.LittleEndian.Uint32(img.Pix[i:]))
	}
	return atlas
}
