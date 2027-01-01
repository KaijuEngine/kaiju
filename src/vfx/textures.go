package vfx

import (
	"embed"
	"image"
	"image/png"
	"slices"
	"strings"

	"kaijuengine.com/localization"
)

//go:generate go run textures/generate.go
//go:embed textures/*.png
var textureFiles embed.FS

// TextureInfo describes tintable artwork bundled with both tools and games.
// A zero Flipbook denotes a single image.
type TextureInfo struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Flipbook Flipbook `json:"flipbook,omitzero"`
}

var builtinTextures = []TextureInfo{
	{"builtin/vfx/soft_glow", "Soft glow", Flipbook{}},
	{"builtin/vfx/spark", "Spark", Flipbook{}},
	{"builtin/vfx/orb", "Glass orb", Flipbook{}},
	{"builtin/vfx/smoke_dense", "Dense smoke", Flipbook{}},
	{"builtin/vfx/flame_turbulent", "Turbulent flame", Flipbook{Columns: 4, Rows: 4}},
	{"builtin/vfx/noise_curl", "Curl noise", Flipbook{}},
	{"builtin/vfx/noise_voronoi", "Voronoi noise", Flipbook{}},
	{"builtin/vfx/energy_arc", "Energy arc", Flipbook{}},
	{"builtin/vfx/shockwave", "Shockwave", Flipbook{}},
	{"builtin/vfx/rune_circle", "Rune circle", Flipbook{}},
}

// BuiltinTextures lists the texture picker options without decoding pixels.
func BuiltinTextures() []TextureInfo { return slices.Clone(builtinTextures) }

// BuiltinTexture looks up an exact ID. All other texture IDs are project assets.
func BuiltinTexture(id string) (TextureInfo, bool) {
	for _, info := range builtinTextures {
		if info.ID == id {
			return info, true
		}
	}
	return TextureInfo{}, false
}

// DecodeTextureMask returns a fresh linear coverage image. Only call this
// while binding a texture or preparing a diagnostic capture, never per tick.
func DecodeTextureMask(id string) (*image.Gray, error) {
	if _, ok := BuiltinTexture(id); !ok {
		return nil, localization.Errorf("vfx: unknown built-in texture %q", id)
	}
	file, err := textureFiles.Open("textures/" + strings.TrimPrefix(id, "builtin/vfx/") + ".png")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		return nil, err
	}
	mask, ok := img.(*image.Gray)
	if !ok {
		return nil, localization.Errorf("vfx: expected an 8-bit mask for %q", id)
	}
	return mask, nil
}
