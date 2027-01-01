//go:build editor && debug

package integration_testing

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/editor_overlay/new_project"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

func init() { tests["localization"] = testLocalization }

// Run the real controls in an isolated editor fixture. Never consult or
// change the developer's preferences, recent projects or local overrides.
func testLocalization(host *engine.Host) {
	must := func(err error) {
		if err != nil {
			panic(err)
		}
	}
	m, err := localization.Load(project_file_system.EngineFS, "editor/editor_embedded_content/editor_content/editor/locales/manifest.json")
	must(err)
	if file := os.Getenv("KAIJU_TEST_PSEUDO"); file != "" {
		data, err := os.ReadFile(file)
		must(err)
		must(m.Override("en", data))
	}
	host.Messages = m
	host.FontCache().SetFallbackFaces(rendering.FontRegular, rendering.FontMono)
	if os.Getenv("KAIJU_TEST_SMALL") != "" {
		host.Window.SetSize(1100, 700)
		host.Window.SetUIScaleOverride(1.25)
	}
	host.NormalizeDecimalInput = true
	tag := os.Getenv("KAIJU_TEST_LOCALE")
	if tag == "" {
		tag = "pt-BR"
	}
	idx := -1
	for i, l := range m.Languages() {
		if tag == l.Tag {
			idx = i + 1
		}
	}
	if idx < 0 {
		panic("unknown test locale")
	}
	if tag == "en" {
		must(m.SetLocale("de"))
	}
	out := os.Getenv("KAIJU_TEST_OUTPUT")
	if out == "" {
		out = "."
	}
	shot := func(name string) {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, filepath.Join(out, "localization_"+tag+"_"+name+".png")))
	}
	docs := map[string]*document.Document{}
	markup.InspectDocument = func(path string, d *document.Document) { docs[filepath.Base(path)] = d }
	find := func(id string) *document.Element {
		for _, d := range docs {
			if el, ok := d.GetElementById(id); ok {
				return el
			}
		}
		panic("missing " + id)
	}
	parent, err := os.MkdirTemp(out, "kaiju-localization-")
	must(err)
	root := filepath.Join(parent, "Café")
	var ed *editor.Editor
	var cleanup func()
	created := false
	_, err = new_project.Show(host, new_project.Config{OnLanguage: m.SetLocale, OnCreate: func(name, folder, template string, close func()) {
		if name != "Café" || folder != parent || template != "" {
			panic("lost launcher draft")
		}
		sdk, err := filepath.Abs("src")
		must(err)
		var p project.Project
		must(p.InitializeWithEngine(root, template, editor.EditorVersion, project.EngineConfig{Mode: "custom", Path: sdk}))
		p.Settings.Name = name
		must(p.Close())
		must(p.FileSystem().Close())
		created = true
		close()
	}})
	must(err)
	picker := func() *document.Document { return docs["new_project_overlay.go.html"] }
	var run func()
	var ready func()
	retries := 0
	ready = func() {
		if _, err := captureScreenshotImage(host); err != nil {
			retries++
			if retries > 100 {
				panic(err)
			}
			host.RunAfterTime(50*time.Millisecond, ready)
			return
		}
		run()
	}
	host.RunAfterTime(300*time.Millisecond, ready)
	run = func() {
		host.RunAfterFrames(5, func() {
			picker().GetElementsByClass("newProject")[0].UI.ExecuteEvent(ui.EventTypeClick)
			find("nameInput").UI.ToInput().SetText("Café")
			find("folder").UI.ToInput().SetText(parent)
			find("launcherLanguage").UI.ToSelect().PickOption(idx)
		})
		host.RunAfterFrames(14, func() {
			if m.Locale() != tag || find("nameInput").UI.ToInput().Text() != "Café" {
				panic("language switch failed")
			}
			shot("create")
			find("folder").UI.ToInput().SetText("")
			picker().GetElementsByClass("createBtn")[0].UI.ExecuteEvent(ui.EventTypeClick)
		})
		host.RunAfterFrames(19, func() {
			shot("error")
			find("folder").UI.ToInput().SetText(parent)
			picker().GetElementsByClass("createBtn")[0].UI.ExecuteEvent(ui.EventTypeClick)
		})

		host.RunAfterFrames(26, func() {
			if !created {
				panic("project form not submitted")
			}
			delete(docs, "new_project_overlay.go.html")
			ed, cleanup, err = editor.IntegrationLocalization(host, root)
			must(err)
			if _, ok := ed.StageWorkspace().CreatePrimitive(rendering.PrimitiveMeshTexturableCube); !ok {
				panic("cube")
			}
		})
		host.RunAfterFrames(34, func() {
			el := find("detailsName")
			el.UI.ToInput().SetText("Niño")
			el.UI.ExecuteEvent(ui.EventTypeSubmit)
		})
		host.RunAfterFrames(37, func() {
			input := find("detailsPosX").UI.ToInput()
			input.Focus()
			input.SelectAll()
			host.Window.Keyboard.CommitText("1,5")
			input.RemoveFocus()
		})
		host.RunAfterFrames(45, func() {
			e := ed.StageView().Manager().LastSelected()
			if e.Name() != "Niño" || e.Transform.Position()[0] != 1.5 || find("detailsPosX").UI.ToInput().Text() != "1.5" {
				panic("decimal input")
			}
			ed.History().Undo()
			if e.Transform.Position()[0] != 0 {
				panic("undo")
			}
			ed.History().Redo()
			if e.Transform.Position()[0] != 1.5 {
				panic("redo")
			}
			shot("stage")
			// Include the last tab, Settings, in the fit check. The expanded
			// pseudo-locale is intentionally wider than supported languages.
			if os.Getenv("KAIJU_TEST_PSEUDO") == "" {
				tabs := docs["menu_bar.go.html"].GetElementsByGroup("tabs")
				right := float32(0)
				for _, tab := range tabs {
					p := tab.UI.Entity().Transform.WorldPosition()
					x := float32(p.X()) + float32(host.Window.Width())*0.5
					half := float32(tab.UI.Layout().PixelSize().X()) * 0.5
					if x-half < right-1 || x+half > float32(host.Window.Width())+1 {
						panic("overlapping or clipped workspace tab: " + tab.Attribute("id"))
					}
					right = x + half
				}
			}
			docs["menu_bar.go.html"].GetElementsByClass("menuEntry")[0].UI.ExecuteEvent(ui.EventTypeClick)
		})
		saved := ""
		host.RunAfterFrames(51, func() {
			shot("menu")
			for _, el := range docs["menu_bar.go.html"].GetElementsByClass("popupEntry") {
				if el.Attribute("onclick") == "clickSaveStage" {
					el.UI.ExecuteEvent(ui.EventTypeClick)
					return
				}
			}
			panic("save command missing")
		})
		host.RunAfterFrames(55, func() {
			docs["input_prompt.go.html"].GetElementsByClass("cancel")[0].UI.ExecuteEvent(ui.EventTypeClick)
		})
		host.RunAfterFrames(58, func() {
			if !ed.StageView().Manager().IsNew() || !ed.History().HasPendingChanges() {
				panic("cancel")
			}
			kb := &host.Window.Keyboard
			kb.SetKeyDown(hid.KeyboardKeyLeftCtrl)
			kb.SetKeyDown(hid.KeyboardKeyS)
		})
		host.RunAfterFrames(62, func() {
			host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyS)
			host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyLeftCtrl)
			input := find("input").UI.ToInput()
			input.Focus()
			input.SelectAll()
			host.Window.Keyboard.CommitText("São João")
		})
		host.RunAfterFrames(65, func() {
			shot("prompt")
			host.Window.Keyboard.SetKeyDownUp(hid.KeyboardKeyEnter)
		})
		host.RunAfterFrames(74, func() {
			sm := ed.StageView().Manager()
			saved = sm.StageId()
			if saved == "" || ed.History().HasPendingChanges() {
				panic("did not save")
			}
			// A named, modified stage must save without asking for a new name.
			for _, name := range []string{"Città", "Niño"} {
				el := find("detailsName")
				el.UI.ToInput().SetText(name)
				el.UI.ExecuteEvent(ui.EventTypeSubmit)
				if !ed.History().HasPendingChanges() {
					panic("rename")
				}
				ok := false
				ed.SaveCurrentStageWithCallback(func(success bool) { ok = success })
				if !ok || sm.StageId() != saved || ed.History().HasPendingChanges() {
					panic("second save")
				}
			}
		})
		host.RunAfterFrames(80, func() {
			captureLocalizationWorkspaces(host, ed, shot, func() {
				must(ed.SelectWorkspace(settings_workspace.ID))
				frame := 6
				// Exercise the actual navigation and record every page before the
				// shortcut filter replaces the active page with search results.
				for _, page := range []string{"Project", "Input", "Editor", "Workspaces", "Shortcuts", "Plugins"} {
					nav := "nav" + page
					host.RunAfterFrames(frame, func() {
						find(nav).UI.ExecuteEvent(ui.EventTypeClick)
					})
					host.RunAfterFrames(frame+5, func() {
						if find("pageTitle").InnerLabel().Text() != find(nav).Attribute("data-title") {
							panic("settings page did not open: " + page)
						}
						shot("settings-" + strings.ToLower(page))
					})
					frame += 6
				}
				host.RunAfterFrames(frame, func() {
					find("settingsSearch").UI.ToInput().SetText(m.Text("editor.saveStage.label"))
				})
				var finish func()
				deadline := time.Now().Add(45 * time.Second)
				finish = func() {
					if !ed.ContentPreviewer().Idle() {
						if time.Now().After(deadline) {
							panic("thumbnail timeout")
						}
						host.RunAfterTime(50*time.Millisecond, finish)
						return
					}
					found := false
					for _, row := range docs["settings_workspace.go.html"].GetElementsByClass("shortcutRow") {
						if row.Attribute("data-action") == "editor.saveStage" && strings.Contains(row.Attribute("data-search"), m.Text("editor.saveStage.label")) {
							found = true
						}
					}
					if !found {
						panic("missing shortcut search result")
					}
					shot("shortcut")
					// A pending preference must not change the live project language.
					next := 1
					if tag == "en" {
						next = 2
					}
					find("Language").UI.ToSelect().PickOption(next)
					host.RunAfterFrames(4, func() {
						if ed.Settings().Language != m.Languages()[next-1].Tag || m.Locale() != tag {
							panic("pending editor preference")
						}
						must(ed.SelectWorkspace("stage"))
						sm := ed.StageView().Manager()
						if tag == "de" {
							must(m.SetLocale("en"))
						} else {
							must(m.SetLocale("de"))
						}
						must(sm.LoadStage(saved, host, ed.Cache(), ed.Project()))
						if sm.StageName() != "São João" || sm.StageId() != saved || len(sm.Entities()) != 1 || sm.Entities()[0].Name() != "Niño" || sm.Entities()[0].Transform.Position()[0] != 1.5 {
							panic("stage round-trip failed")
						}
						cleanup()
						if os.Getenv("KAIJU_TEST_KEEP") != "" {
							fmt.Println("project", root)
						} else if strings.HasPrefix(filepath.Base(parent), "kaiju-localization-") {
							must(os.RemoveAll(parent))
						}
						fmt.Println("localization passed", tag)
						os.Exit(0)
					})
				}
				host.RunAfterFrames(frame+11, finish)
			})
		})
	}
}

// Open each tab through the editor. The UI renderer and shader compiler run
// asynchronously, so a fixed delay can capture an empty canvas on a cold cache.
func captureLocalizationWorkspaces(host *engine.Host, ed *editor.Editor, shot func(string), done func()) {
	var next func()
	pages := []string{"ui", "content", "animation", "vfx", "motion", "material", "lighting", "mesh-terrain", "scripting"}
	next = func() {
		if len(pages) == 0 {
			done()
			return
		}
		id := pages[0]
		pages = pages[1:]
		if err := ed.SelectWorkspace(id); err != nil {
			panic(err)
		}
		capture := func() {
			shot(id)
			host.RunAfterFrames(1, next)
		}
		if id != "ui" && id != "material" {
			host.RunAfterFrames(7, capture)
			return
		}
		ws, _ := ed.Workspace(id)
		studio := ws.(interface{ AutomationPreviewStatus() (bool, bool) })
		deadline := time.Now().Add(10 * time.Second)
		var wait func()
		wait = func() {
			ready, _ := studio.AutomationPreviewStatus()
			if !ready && time.Now().Before(deadline) {
				host.RunAfterTime(50*time.Millisecond, wait)
				return
			}
			if !ready {
				// Still capture the diagnostic when a preview tool is missing.
				fmt.Println(id, "preview unavailable")
			}
			host.RunAfterFrames(3, capture)
		}
		host.RunAfterFrames(7, wait)
	}
	next()
}
