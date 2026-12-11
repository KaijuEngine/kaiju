package windowing

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"testing"

	"kaijuengine.com/engine/ui/markup/css/style"
)

func TestNESCursorURLHotspot(t *testing.T) {
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewRGBA(image.Rect(0, 0, 16, 16))); err != nil {
		t.Fatal(err)
	}
	raw := "url(data:image/png;base64," + base64.StdEncoding.EncodeToString(data.Bytes()) + ") 14 0,pointer"
	v, err := style.ParseValues(raw).Cursor()
	if err != nil {
		t.Fatal(err)
	}
	c, err := LoadCSSCursor(raw, v)
	if err != nil || c.HotX != 14 || c.HotY != 0 || c.Fallback != "pointer" || c.Pixels.Bounds().Dx() != 16 {
		t.Fatalf("cursor %+v, %v", c, err)
	}
}
