//go:build editor

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/editor_embedded_content"
	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
)

func init() { tests["audio-preview"] = integrationTestAudioPreview }

// Exercise the content workspace's actual click and slider handlers with an
// imported WAV in a temporary editor project.
func integrationTestAudioPreview(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	fail := func(message string) {
		ed.cleanup()
		panic("audio-preview: " + message)
	}
	fixture, err := filepath.Abs("src/soloud/lastknown.wav")
	if err != nil {
		fail(err.Error())
	}
	result, err := content_database.Import(fixture, ed.ProjectFileSystem(), ed.Cache(), "")
	if err != nil {
		fail(err.Error())
	}
	id := result[0].Id
	db := host.AssetDatabase().(*editor_embedded_content.EditorContent)
	db.Pfs = ed.ProjectFileSystem()
	db.SetProjectContentIndex(ed.Cache().List())
	if err := ed.contentPreview.Initialize(ed); err != nil {
		fail(err.Error())
	}
	w := &content_workspace.ContentWorkspace{}
	if err := w.Initialize(ed); err != nil {
		fail(err.Error())
	}
	w.Open()
	host.RunAfterFrames(12, func() {
		entry, ok := w.Doc.GetElementById(id)
		if !ok {
			fail("imported entry missing")
		}
		entry.UI.ExecuteEvent(ui.EventTypeClick)
		clip, ok := host.Audio().SoundById(id)
		if !ok || clip.Length() < 1 {
			fail("selecting the WAV did not load the clip")
		}
		player, ok := w.Doc.GetElementById("audioPlayer")
		if !ok {
			fail("missing preview controls")
		}
		button := player.Children[1].UI.ToButton()
		button.Base().ExecuteEvent(ui.EventTypeClick)
		if button.Label().Text() != "Stop" {
			fail("play did not start the preview")
		}
		player.Children[3].UI.ToSlider().SetValue(0.8)
		if strings.HasPrefix(player.Children[2].InnerLabel().Text(), "000:00:00 -") {
			fail("scrubbing did not advance the preview time")
		}
		button.Base().ExecuteEvent(ui.EventTypeClick)
		if button.Label().Text() != "Play" {
			fail("stop did not reset the preview")
		}
		fmt.Println("audio-preview passed on", host.Audio().BackendName())
		host.Audio().Close()
		ed.cleanup()
		os.Exit(0)
	})
}
