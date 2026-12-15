//go:build editor && debug

package integration_testing

import (
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/editor_overlay/create_entity_data"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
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
	var doc *document.Document
	previous := markup.InspectDocument
	defer func() { markup.InspectDocument = previous }()
	markup.InspectDocument = func(_ string, d *document.Document) { doc = d }
	_, err = create_entity_data.Show(host, &project, create_entity_data.Config{OnCreate: func(path string) { created = path }})
	if err != nil {
		panic(err)
	}
	if len(doc.GetElementsByClass("language")) != 0 {
		panic("unexpected component language selector")
	}
	win := host.Window
	host.RunAfterFrames(10, func() {
		win.Keyboard.SetKeyDown(hid.KeyboardKeyLeftShift)
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyS)
		win.Keyboard.SetKeyUp(hid.KeyboardKeyLeftShift)
		for _, key := range []hid.KeyboardKey{hid.KeyboardKeyP, hid.KeyboardKeyI, hid.KeyboardKeyN} {
			win.Keyboard.SetKeyDownUp(key)
		}
	})
	host.RunAfterFrames(16, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_create_component.png"); err != nil {
			panic(err)
		}
		moveToPaintedCenter(host, doc.GetElementsByClass("confirm")[0].UI)
	})
	host.RunAfterFrames(18, func() { win.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(20, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(26, func() {
		project.Close()
		os.RemoveAll(dir)
		if !strings.HasSuffix(created, filepath.Join("src", "gameplay", "spin.go")) {
			panic("expected Go component, got " + created)
		}
		os.Exit(0)
	})
}
