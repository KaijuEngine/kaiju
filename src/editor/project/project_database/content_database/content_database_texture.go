/******************************************************************************/
/* content_database_texture.go                                                */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_database

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/loaders/gltfcodec"
	"kaijuengine.com/rendering/textures"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

func init() { addCategory(Texture{}) }

// Texture includes lossless Studio bake outputs and ordinary source images.
type Texture struct{}

// IsTextureType describes what a slot accepts, independently of the source
// importer. Content browser rows use lowercase names.
func IsTextureType(kind string) bool {
	return strings.EqualFold(kind, "Texture") || strings.EqualFold(kind, "SVG")
}

func (cc CachedContent) IsTexture() bool { return IsTextureType(cc.Config.Type) }

// MatchesType allows a texture request to use an SVG. The reverse is not
// true. Source identity and reimport still use the exact category.
func (cc CachedContent) MatchesType(kind string) bool {
	return strings.EqualFold(cc.Config.Type, kind) || strings.EqualFold(kind, "Texture") && cc.IsTexture()
}

// See the documentation for the interface [ContentCategory] to learn more about
// the following functions

func (Texture) TypeName() string { return "Texture" }
func (Texture) ExtNames() []string {
	return []string{".png", ".jpg", ".jpeg", ".bmp", ".webp", ".ktx", ".ktx2"}
}

func (Texture) Import(src string, _ *project_file_system.FileSystem) (ProcessedImport, error) {
	defer tracing.NewRegion("Texture.Import").End()
	raw, err := os.ReadFile(src)
	if err != nil {
		return ProcessedImport{}, err
	}
	data, err := textureData(strings.ToLower(filepath.Ext(src)), raw)
	if err != nil {
		return ProcessedImport{}, err
	}
	return ProcessedImport{Variants: []ImportVariant{{Name: fileNameNoExt(src), Data: data}}}, nil
}
func textureData(ext string, data []byte) ([]byte, error) {
	switch ext {
	case ".ktx2":
		// Preserve the complete mip chain. The renderer chooses the target
		// format according to device capabilities.
		_, _, _, err := gltfcodec.BasisInfo(data)
		return data, err
	case ".ktx":
		if !textures.IsKTX(data) {
			return nil, errors.New("expected a KTX data texture")
		}
		_, err := textures.ReadBaked(data)
		return data, err
	case ".png", ".jpeg", ".jpg", ".bmp", ".webp":
		// Sniff actual image bytes so PNG/WebP/BMP/JPEG files saved with a
		// mismatched raster extension (e.g. a PNG named .jpg) still import cleanly.
		if _, err := png.DecodeConfig(bytes.NewReader(data)); err == nil {
			return data, nil
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		var out bytes.Buffer
		if err := png.Encode(&out, img); err != nil {
			return nil, err
		}
		return out.Bytes(), nil
	default:
		return nil, errors.New("unsupported texture format")
	}
}
