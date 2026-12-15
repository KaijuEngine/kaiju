package paint

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"image"
	"image/draw"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"strings"
	"sync"

	"kaijuengine.com/rendering/textures"
)

var cssSourceCache = struct {
	sync.Mutex
	entries map[string]*image.NRGBA
	bytes   int
}{entries: make(map[string]*image.NRGBA)}

// DecodeInlineSVG decodes a document SVG root using the supported pixel-path subset.
func DecodeInlineSVG(source string) (*image.NRGBA, error) {
	if len(source) > 4<<20 {
		return nil, fmt.Errorf("inline SVG exceeds 4MiB")
	}
	return decodePixelSVG([]byte(source))
}

// DecodeCSSImage handles local inline PNG and the bounded NES pixel-SVG subset.
// No network/file resolution or query unescaping (which corrupts literal '+').
func DecodeCSSImage(source string) (*image.NRGBA, error) {
	if len(source) > 8<<20 || !strings.HasPrefix(source, "data:") {
		return nil, fmt.Errorf("CSS image must be a data URL <=8MiB")
	}
	header, payload, ok := strings.Cut(source[5:], ",")
	if !ok {
		return nil, fmt.Errorf("data URL missing payload")
	}
	mime := strings.ToLower(strings.Split(header, ";")[0])
	var data []byte
	var err error

	if strings.HasSuffix(strings.ToLower(header), ";base64") {
		data, err = base64.StdEncoding.DecodeString(payload)
	} else {
		var decoded string
		decoded, err = url.PathUnescape(payload)
		data = []byte(decoded)
	}
	if err != nil {
		return nil, fmt.Errorf("CSS image payload: %w", err)
	}
	if len(data) > 4<<20 {
		return nil, fmt.Errorf("decoded CSS image exceeds 4MiB")
	}
	return cachedCSSImage(mime, data, false)
}

// DecodeBorderTexture accepts already resolved project content. The same
// texture can frame many list rows, so share the bounded CSS pixel cache.
func DecodeBorderTexture(data []byte) (*image.NRGBA, error) {
	return cachedCSSImage("project", data, true)
}

func cachedCSSImage(mime string, data []byte, project bool) (result *image.NRGBA, err error) {
	key := fmt.Sprintf("%t:%s:%x", project, mime, sha256.Sum256(data))
	cssSourceCache.Lock()
	if cached := cssSourceCache.entries[key]; cached != nil {
		cssSourceCache.Unlock()
		return cached, nil
	}
	defer func() {
		if err == nil && result != nil && cssSourceCache.bytes+len(result.Pix) <= 16<<20 && len(cssSourceCache.entries) < 256 {
			cssSourceCache.entries[key] = result
			cssSourceCache.bytes += len(result.Pix)
		}
		cssSourceCache.Unlock()
	}()
	if project && textures.IsKTX(data) {
		return textures.BakedThumbnail(data)
	}
	switch {
	case !project && mime == "image/svg+xml":
		return decodePixelSVG(data)
	case project || mime == "image/png":
		config, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		if format != "png" && !(project && format == "jpeg") {
			return nil, fmt.Errorf("unsupported CSS texture format %q", format)
		}
		if config.Width <= 0 || config.Height <= 0 || config.Width > 4096 || config.Height > 4096 || int64(config.Width)*int64(config.Height) > 4<<20 {
			return nil, fmt.Errorf("CSS texture dimensions exceed limit")
		}
		decoded, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		out := image.NewNRGBA(decoded.Bounds())
		draw.Draw(out, out.Bounds(), decoded, decoded.Bounds().Min, draw.Src)
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported CSS image MIME %q", mime)
	}
}
