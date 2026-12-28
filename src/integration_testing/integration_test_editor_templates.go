package integration_testing

import (
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"strings"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["editor-templates"] = integrationTestEditorTemplates }

// Exercise each shipped template through the asset loader. Save a framebuffer
// for inspecting the controls and borrowed renderer textures at either UI scale.
func integrationTestEditorTemplates(host *engine.Host) {
	const root = "src/editor/editor_embedded_content/editor_content"
	output := os.Getenv("KAIJU_TEMPLATE_CAPTURE_DIR")
	if output == "" {
		output = "integration_test_editor_templates"
	}
	if err := os.MkdirAll(output, 0755); err != nil {
		panic(err)
	}
	var templates []string
	studio, err := os.ReadFile(filepath.Join(root, "editor/ui/workspace/ui_workspace.go.html"))
	if err != nil {
		panic(err)
	}
	err = fs.WalkDir(os.DirFS(root), ".", func(name string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && strings.HasSuffix(name, ".html") {
			// UI Studio's included panels share a single head and stylesheet.
			// Render them inside their owner, where layout and event bindings live.
			if path.Dir(name) == "editor/ui/workspace" && strings.Contains(string(studio), `<kaiju-include src="`+path.Base(name)+`"`) {
				return nil
			}
			templates = append(templates, name)
		}
		return err
	})
	if err != nil || len(templates) == 0 {
		panic(fmt.Errorf("discover editor templates: %v", err))
	}
	man := new(ui.Manager)
	man.Init(host)
	index := 0
	var next func()
	next = func() {
		if index == len(templates) {
			man.Shutdown()
			os.Exit(0)
		}
		key := templates[index]
		index++
		var fixture any = map[string]any{"Title": "Preview", "Description": "Preview text", "ConfirmText": "OK", "CancelText": "Cancel", "CameraMode": "Perspective", "X": 640, "Y": 360}
		switch path.Base(key) {
		case "confirm_prompt.go.html":
			fixture = map[string]any{"Title": "Discard changes", "Description": "Your stage has unsaved changes. Discard them and open another stage?", "ConfirmText": "Discard changes", "CancelText": "Cancel", "OnConfirm": true}
		case "table_of_contents.go.html":
			fixture = map[string]any{"Entries": map[string]struct{ Id string }{
				"Oak tree":   {"434ae640-cc4e-4fbc-bbb1-36a2bfbaa8bc"},
				"Stone wall": {"551bbbcb-47a3-4635-8274-fba506090602"},
			}}
		case "context_menu.go.html":
			fixture = []struct {
				Label, Shortcut string
				Destructive     bool
			}{{"Open", "Ctrl+O", false}, {"Find references", "", false}, {"Delete all content with tag 'environment_textures'", "", true}}
		}
		doc, err := markup.DocumentFromHTMLAsset(man, strings.TrimPrefix(key, "ui/"), fixture, map[string]func(*document.Element){})
		if err != nil || !doc.StandardsMode || len(doc.TopElements) == 0 {
			panic(fmt.Errorf("%s template: %v", key, err))
		}
		host.RunAfterFrames(5, func() {
			img, err := captureScreenshotImage(host)
			if err != nil {
				panic(err)
			}
			name := strings.TrimSuffix(path.Base(key), ".html") + ".png"
			if err = writeScreenshotImage(img, filepath.Join(output, name)); err != nil {
				panic(err)
			}
			if path.Base(key) == "new_project_overlay.go.html" {
				for _, class := range []string{"sectionHeader", "fieldLabel", "actionCheckLabel"} {
					for _, elm := range doc.GetElementsByClass(class) {
						labels := labelsForElement(elm)
						if len(labels) != 1 || float32(labels[0].Base().Layout().PixelSize().Y()) > 1.6*labels[0].FontSize() {
							panic(fmt.Errorf("expected a single line of text in .%s", class))
						}
					}
				}
			}
			slog.Info("captured editor template", "asset", key, "elements", len(doc.Elements))
			doc.Destroy()
			host.RunAfterFrames(3, next)
		})
	}
	next()
}
