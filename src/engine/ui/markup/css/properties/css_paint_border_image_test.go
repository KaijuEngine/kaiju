package properties

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/css/style"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

func TestProjectBorderFrame(t *testing.T) {
	frame := image.NewNRGBA(image.Rect(0, 0, 9, 6))
	frame.SetNRGBA(3, 2, color.NRGBA{32, 64, 96, 128})
	var buf bytes.Buffer
	if err := png.Encode(&buf, frame); err != nil {
		t.Fatal(err)
	}
	host := engine.NewHost("border test", nil, assets.NewMockDB(map[string][]byte{"frame": buf.Bytes(), "broken": []byte("wrong format"), "../escape": buf.Bytes()}))
	host.Window = &windowing.Window{}
	manager := &ui.Manager{Host: host}
	doc := document.DocumentFromHTMLStringWithMode(manager, "<div></div>", "", nil, nil, true)
	// The element only holds weak references to its document and UI manager.
	t.Cleanup(doc.Destroy)
	e := doc.GetElementsByTagName("div")[0]
	apply := func(url string) error {
		return (BorderImageSource{}).Process(e.UIPanel, e, style.ParseValues("url(\""+url+"\")"), host)
	}
	for _, url := range []string{"frame", "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())} {
		if err := apply(url); err != nil {
			t.Fatal(err)
		}
		if got := e.UIPanel.BorderImage().Source; got == nil || got.Rect != frame.Rect || got.NRGBAAt(3, 2) != frame.NRGBAAt(3, 2) {
			t.Fatalf("invalid border frame %v", got)
		}
	}
	for _, id := range []string{"missing", "../escape", "broken", "https://example.com/a.png"} {
		if apply(id) == nil {
			t.Fatalf("accepted %q", id)
		}
	}
}
