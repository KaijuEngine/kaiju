package sprite

import (
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/registry/shader_data_registry"
)

// RenderMode controls how sprite texture and tint alpha affect coverage.
type RenderMode string

const (
	Opaque      RenderMode = "opaque"       // Ignore alpha and write depth.
	AlphaCutout RenderMode = "alpha-cutout" // Write depth at alpha >= 0.5.
	Transparent RenderMode = "transparent"  // Solid pixels occlude, partial pixels blend.
)

// Keep these unlit-specific bits in sync with unlit.frag. Leave the
// selection outline and its group intact when changing modes.
const (
	flagOpaque = 1 << 2
	flagCutout = 1 << 3
)

// Material returns the stock material for a Stage sprite. Older components
// with no mode selected retain their transparent material.
func (mode RenderMode) Material() string {
	switch mode {
	case Opaque, AlphaCutout:
		return assets.MaterialDefinitionUnlit
	default:
		return assets.MaterialDefinitionUnlitTransparent
	}
}

// Legacy Go sprites use the stock unlit cutoff until their tint fades.
// An explicit mode must survive SetColor and frame changes.
func (mode RenderMode) materialForTint(faded bool) string {
	if mode == "" && !faded {
		return assets.MaterialDefinitionUnlit
	}
	return mode.Material()
}

// Apply sets coverage on a draw using the material returned by Material.
func (mode RenderMode) Apply(sd *shader_data_registry.ShaderDataUnlit) {
	sd.Flags &^= flagOpaque | flagCutout
	switch mode {
	case Opaque:
		sd.Flags |= flagOpaque
	case AlphaCutout:
		sd.Flags |= flagCutout
	}
}

// ConfigureSampling lets a pixel-perfect view choose nearest sampling without
// overriding a file or folder filter or changing a concurrent regular view.
func ConfigureSampling(sd *shader_data_registry.ShaderDataUnlit, db assets.Database, key string) {
	const defaultFilter = 1 << 4 // unlit.frag
	sd.Flags &^= defaultFilter
	if f, ok := db.(interface{ ContentFilter(string) string }); !ok || f.ContentFilter(key) == "" {
		sd.Flags |= defaultFilter
	}
	sd.SetSprite(true)
}
