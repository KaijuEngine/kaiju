/******************************************************************************/
/* texture_meta.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package assets

import "kaijuengine.com/rendering/textures"

type textureMetaProvider interface {
	TextureMeta(key string) string
}

// ReadTextureMeta reads optional sprite and nine-slice metadata associated with
// a texture asset from the active Database (editor, debug, or archive).
func ReadTextureMeta(db Database, key string) (*textures.TextureMeta, error) {
	if db == nil || key == "" {
		return nil, nil
	}
	p, ok := db.(textureMetaProvider)
	if !ok {
		return nil, nil
	}
	raw := p.TextureMeta(key)
	if raw == "" {
		return nil, nil
	}
	return textures.ParseTextureMeta(raw)
}
