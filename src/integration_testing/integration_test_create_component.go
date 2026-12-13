//go:build editor

package integration_testing

import (
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/editor_overlay/create_entity_data"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/hid"
)

func init() { tests["create-component"] = testCreateComponent }

func testCreateComponent(host *engine.Host) {
	dir, err := os.MkdirTemp("", "kaiju-create-component-*")
	if err != nil {
		panic(err)
	}
	project, err := project_file_system.New(dir)
	if err != nil {
		panic(err)
	}
	if err := project.Mkdir("src", 0755); err != nil {
		panic(err)
	}
	project.SetActiveEngineRoot(project_file_system.EngineConfig{Mode: "embedded"}, "src")
	var created string
	_, err = create_entity_data.Show(host, &project, create_entity_data.Config{OnCreate: func(path string) { created = path }})
	if err != nil {
		panic(err)
	}
	win := host.Window
	w, h, scale := float32(win.Width()), float32(win.Height()), host.UIScale()
	click := func(frame int, dx, dy float32) {
		host.RunAfterFrames(frame, func() { win.Mouse.SetPosition(w/2+dx*scale, h/2+dy*scale, w, h) })
		host.RunAfterFrames(frame+2, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
		host.RunAfterFrames(frame+4, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	host.RunAfterFrames(10, func() {
		for _, key := range []hid.KeyboardKey{hid.KeyboardKeyS, hid.KeyboardKeyP, hid.KeyboardKeyI, hid.KeyboardKeyN} {
			win.Keyboard.SetKeyDownUp(key)
		}
	})
	click(14, 108, -50) // Lua
	host.RunAfterFrames(35, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_create_component.png"); err != nil {
			panic(err)
		}
	})
	click(39, 184, 170) // Create
	host.RunAfterFrames(49, func() {
		project.Close()
		os.RemoveAll(dir)
		if !strings.HasSuffix(created, filepath.Join("src", "gameplay", "spin.component.lua")) {
			panic("expected Lua component, got " + created)
		}
		os.Exit(0)
	})
}
