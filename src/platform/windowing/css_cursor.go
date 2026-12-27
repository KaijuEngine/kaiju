package windowing

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"strings"

	"kaijuengine.com/engine/ui/markup/css/style"
)

// CSSCursor is shared by declarations with the same source and hotspot.
type CSSCursor struct {
	CSS, Fallback string
	Pixels        image.Image
	HotX, HotY    int
}

// LoadCSSCursor decodes the first supported image and applies its hotspot.
func LoadCSSCursor(source string, value style.Cursor) (*CSSCursor, error) {
	c := &CSSCursor{CSS: source, Fallback: value.Fallback}
	for _, img := range value.Images {
		payload, ok := strings.CutPrefix(img.URL, "data:image/png;base64,")
		if !ok {
			continue
		}
		data, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return nil, err
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 128 || cfg.Height > 128 {
			continue
		}
		c.HotX = max(0, min(img.X, cfg.Width-1))
		c.HotY = max(0, min(img.Y, cfg.Height-1))
		c.Pixels, err = png.Decode(bytes.NewReader(data))
		return c, err
	}
	return c, nil
}

var releaseCSSCursors func(*Window)

var applyPlatformCSSCursor func(*Window, *CSSCursor) bool

func (w *Window) ApplyCSSCursor(c *CSSCursor) {
	if !w.hasNative() {
		return
	}
	if c == nil {
		w.cursorStandard()
		return
	}
	if applyPlatformCSSCursor != nil && applyPlatformCSSCursor(w, c) {
		return
	}
	switch c.Fallback {
	case "pointer", "help":
		w.cursorHand()
	case "text":
		w.cursorIbeam()
	case "move":
		w.cursorSizeAll()
	case "ew-resize", "col-resize":
		w.cursorSizeWE()
	case "ns-resize", "row-resize":
		w.cursorSizeNS()
	default:
		w.cursorStandard()
	}
}
