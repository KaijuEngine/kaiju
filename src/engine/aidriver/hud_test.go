//go:build ai_driver

// Copyright (c) 2015-present Brent Farris. MIT License.
package aidriver

import (
	"runtime"
	"slices"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/platform/windowing"
)

func TestGameHUDOptions(t *testing.T) {
	h := engine.NewHost("HUD test", nil, assets.NewMockDB(nil))
	h.Window = windowing.NewHeadless(640, 360)
	defer h.OnClose.Execute()
	s := NewSession(h)
	if !slices.Contains(s.Capabilities, "game.hud") {
		t.Fatal(s.Capabilities)
	}
	for _, raw := range []string{
		`{"script":"return kaiju.game.hud{minContrast=22}"}`,
		`{"script":"return kaiju.game.hud{margin=-1}"}`,
		`{"script":"return kaiju.game.hud{unknown=1}"}`,
	} {
		if _, err := s.Handler()(t.Context(), "execute", []byte(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
	// Drive the host thread callback once without a window or renderer.
	b := batch{ctx: t.Context(), d: &driver{host: h}}
	done := make(chan error, 1)
	go func() {
		raw, err := b.execute("game.hud", session.Args{})
		if err == nil {
			out := raw.(session.Args)
			if out["width"] != 640 || out["passed"] != false || out["failures"].([]ui.HUDFinding)[0].Kind != "empty" {
				t.Error(out)
			}
		}
		done <- err
	}()
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			return
		default:
			h.Update(1.0 / 60)
			runtime.Gosched()
		}
	}
}
