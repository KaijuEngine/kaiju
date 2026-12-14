//go:build editor

package integration_testing

import (
	"bytes"
	"os"
	"strings"

	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/vfx"
)

func init() { tests["effect-preview"] = testEffectPreview }

// Exercise the actual workspace and its file watcher using an isolated project.
func testEffectPreview(host *engine.Host) {
	ed, err := newRenderGraphWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	w := new(vfx_workspace.Workspace)
	must(w.Initialize(ed))
	w.Open()
	fs := ed.ProjectFileSystem()
	data, err := os.ReadFile("src/vfx/campfire.vfx")
	must(err)
	const path = "Content/fire.vfx"
	must(fs.MkdirAll("Content", 0755))
	must(fs.WriteFile(path, data, 0644))
	ed.Cache().IndexCachedContent(content_database.CachedContent{Path: path, Config: content_database.ContentConfig{ID: "fire", Name: "Fire", Type: "Effect"}})
	ed.Events().OnRequestOpenEffect.Execute("fire")
	label, _ := w.Doc.GetElementById("effectName")
	for range 90 {
		w.Update(vfx.Tick)
	}
	host.RunAfterFrames(7, func() {
		must(fs.WriteFile(path, bytes.Replace(data, []byte("Windblown campfire"), []byte("Updated fire"), 1), 0644))
		for range 90 {
			w.Update(vfx.Tick)
		}
		if !strings.Contains(label.InnerLabel().Text(), "Updated fire") {
			ed.cleanup()
			panic("source did not reload")
		}
		host.RunAfterFrames(6, func() {
			img, err := captureScreenshotImage(host)
			must(err)
			must(writeScreenshotImage(img, "effect-preview.png"))
			w.Close()
			w.Shutdown()
			ed.cleanup()
			os.Exit(0)
		})
	})
}
