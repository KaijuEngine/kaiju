package windowing

import (
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/platform/hid"
	"testing"
)

func TestAndroidRenderScaleFromArchive(t *testing.T) {
	var w Window
	db := assets.NewMockDB(map[string][]byte{})
	if err := w.loadAndroidRenderScale(db); err != nil || w.game.Config.AndroidRenderPercent != 0 {
		t.Fatal("missing display settings should preserve native resolution", err)
	}
	db.AddFile(display.AssetKey, []byte(`{"AndroidRenderPercent":50,"Locked":true,"Aspect":"16:9","Restricted":true}`))
	if err := w.loadAndroidRenderScale(db); err != nil {
		t.Fatal(err)
	}
	if c := w.game.Config; c.AndroidRenderPercent != 50 || c.Locked || c.Restricted || c.Aspect.Valid() {
		t.Fatalf("unexpected Android configuration: %+v", c)
	}
	for _, invalid := range []string{`{"AndroidRenderPercent":24}`, `{"AndroidRenderPercent":`} {
		db.AddFile(display.AssetKey, []byte(invalid))
		if err := w.loadAndroidRenderScale(db); err == nil || w.game.Config.AndroidRenderPercent != 50 {
			t.Fatalf("invalid setting %q changed the running window", invalid)
		}
	}
}

func TestDisplayChoices(t *testing.T) {
	w := Window{width: 2560, height: 1080, isFullScreen: true}
	limit := display.Size{Width: 2560, Height: 1080}
	w.game.limits = func() (display.Size, display.Size) { return limit, limit }
	choice := display.Size{Width: 1920, Height: 1080}
	w.AddResolution(choice)
	w.AddResolution(choice)
	w.AddResolution(display.Size{Width: 3840, Height: 2160})
	if list := w.Resolutions(); len(list) != 1 || list[0] != choice {
		t.Fatal(list)
	}
	if err := w.ApplyResolution(choice); err != nil {
		t.Fatal(err)
	}
	if s := w.SceneResolution(); s.Width != 1920 || s.Height != 810 {
		t.Fatal(s)
	}
	w.game.Config.Locked = true
	w.game.Config.Aspect = display.Size{Width: 16, Height: 9}
	if err := w.ApplyResolution(display.Size{Width: 1280, Height: 1024}); err == nil || w.RequestedResolution() != choice {
		t.Fatal("invalid request changed the selected resolution")
	}
	if p, ok := w.GamePoint(320, 0); !ok || p.X != 0 || p.Y != 0 {
		t.Fatal(p, ok)
	}
	if _, ok := w.GamePoint(2240, 0); ok {
		t.Fatal("bar picked")
	}
	limit = display.Size{Width: 1366, Height: 768}
	if len(w.Resolutions()) != 0 {
		t.Fatal("sizes not filtered after moving monitors")
	}
}

func TestGameBarInput(t *testing.T) {
	w := Window{width: 1920, height: 1080, Mouse: hid.NewMouse()}
	w.game.Config = display.Config{Locked: true, Aspect: display.Size{Width: 4, Height: 3}}
	w.SetDisplayPreview(true)
	if w.GameWidth() != 1920 {
		t.Fatal("device preview still locked")
	}
	w.SetDisplayPreview(false)
	if w.GameWidth() != 1440 {
		t.Fatal("display lock lost")
	}
	event := MouseButtonWindowEvent{buttonId: nativeMouseButtonRight, action: windowEventButtonTypeDown, x: 239, y: 50}
	w.processMouseButtonEvent(&event)
	if w.Mouse.Pressed(hid.MouseButtonRight) {
		t.Fatal("press in bar reached game")
	}
	event.x = 240
	w.processMouseButtonEvent(&event)
	if !w.Mouse.Pressed(hid.MouseButtonRight) {
		t.Fatal("press inside game ignored")
	}
	event.x = 0
	event.action = windowEventButtonTypeUp
	w.processMouseButtonEvent(&event)
	if !w.Mouse.Released(hid.MouseButtonRight) {
		t.Fatal("release outside game ignored")
	}
}
