/******************************************************************************/
/* new_project_overlay.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package new_project

import (
	"log/slog"
	"path/filepath"

	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/profiler/tracing"
)

type NewProject struct {
	doc               *document.Document
	uiMan             ui.Manager
	panel             *document.Element
	nameInput         *document.Element
	folder            *document.Element
	templatePathElm   *document.Element
	chooseTemplateBtn *document.Element
	clearTemplateBtn  *document.Element
	errorBox          *document.Element
	loadingOverlay    *document.Element
	config            Config
	templatePath      string
}

type Config struct {
	Language   string
	OnLanguage func(string) error
	OnUpdates  func(resume func())
	// OnCreate will be called when the "Create" button is clicked, it will
	// return the name that the developer typed in and the path they selected.
	OnCreate func(name, path, templatePath string, close func())

	// OnOpen receives the folder selected via Continue, a recent row, or Open folder.
	OnOpen func(path string, close func())

	// Error will be used to print out an error to the developer in the window.
	Error string

	// RecentProjects contains project folders, most recently opened first.
	RecentProjects []string
	OnRemoveRecent func(path string) ([]string, error)

	// ShowFirstTimePopups is the initial state of the first-time popup
	// checkbox on the project select screen.
	ShowFirstTimePopups bool

	// OnShowFirstTimePopupsChanged is called when the developer toggles the
	// first-time popup checkbox.
	OnShowFirstTimePopupsChanged func(enabled bool)
}

type OverlayData struct {
	Error               string
	ShowFirstTimePopups bool
	RecentProjects      []struct {
		Path  string
		Label string
	}
}

func Show(host *engine.Host, config Config) (*NewProject, error) {
	defer tracing.NewRegion("new_project.Show").End()
	np := &NewProject{config: config}
	np.uiMan.Init(host)
	var err error
	data := OverlayData{Error: config.Error, ShowFirstTimePopups: config.ShowFirstTimePopups}
	for i := range config.RecentProjects {
		data.RecentProjects = append(data.RecentProjects, struct {
			Path  string
			Label string
		}{
			Path:  config.RecentProjects[i],
			Label: filepath.Base(config.RecentProjects[i]),
		})
	}
	np.doc, err = markup.DocumentFromHTMLAsset(&np.uiMan,
		"editor/ui/overlay/new_project_overlay.go.html",
		data, map[string]func(*document.Element){
			"editorUpdates": func(*document.Element) {
				if np.config.OnUpdates != nil {
					np.Pause()
					np.config.OnUpdates(np.Resume)
				}
			},
			"changeLanguage":        np.changeLanguage,
			"showCreate":            np.showCreate,
			"showProjects":          np.showProjects,
			"openProject":           np.openProject,
			"selectTemplate":        np.selectTemplate,
			"clearTemplate":         np.clearTemplate,
			"browse":                np.browse,
			"createProject":         np.createProject,
			"openRecentProject":     np.openRecentProject,
			"removeRecent":          np.removeRecent,
			"backgroundClick":       np.backgroundClick,
			"toggleFirstTimePopups": np.toggleFirstTimePopups,
		})
	if err != nil {
		return np, err
	}
	np.panel, _ = np.doc.GetElementById("panel")
	if el, ok := np.doc.GetElementById("launcherLanguage"); ok {
		sel := el.UI.ToSelect()
		sel.AddOption(host.Messages.Label("editor.system", "System"), "")
		idx := 0
		for i, l := range host.Messages.Languages() {
			sel.AddOption(l.Name, l.Tag)
			if l.Tag == config.Language {
				idx = i + 1
			}
		}
		sel.PickOptionWithoutEvent(idx)
	}
	np.nameInput, _ = np.doc.GetElementById("nameInput")
	np.folder, _ = np.doc.GetElementById("folder")
	np.templatePathElm, _ = np.doc.GetElementById("templatePath")
	np.chooseTemplateBtn, _ = np.doc.GetElementById("chooseTemplateBtn")
	np.clearTemplateBtn, _ = np.doc.GetElementById("clearTemplateBtn")
	np.errorBox, _ = np.doc.GetElementById("errorBox")
	np.loadingOverlay, _ = np.doc.GetElementById("loadingOverlay")

	if np.nameInput != nil && np.nameInput.UI != nil {
		np.nameInput.UI.AddEvent(ui.EventTypeFocus, func() {
			np.doc.SetElementClasses(np.nameInput, "fullWidth")
			np.hideError()
		})
	}

	if np.folder != nil && np.folder.UI != nil {
		np.folder.UI.AddEvent(ui.EventTypeFocus, func() {
			np.doc.SetElementClasses(np.folder, "folderInput")
			np.hideError()
		})
	}

	return np, err
}

// Rebuild outside the change callback. The old DOM still owns the event.
func (np *NewProject) changeLanguage(el *document.Element) {
	tag := el.UI.ToSelect().Value()
	if np.config.OnLanguage == nil || tag == np.config.Language {
		return
	}
	np.Pause()
	host := np.uiMan.Host
	host.RunNextFrame(func() {
		cfg := np.config
		if err := cfg.OnLanguage(tag); err != nil {
			np.Resume()
			np.showError(err.Error())
			return
		}
		cfg.Language = tag
		next, err := Show(host, cfg)
		if err != nil {
			np.Resume()
			np.showError(err.Error())
			return
		}
		if np.panel.HasClass("creating") {
			next.showCreate(nil)
			next.nameInput.UI.ToInput().SetTextWithoutEvent(np.nameInput.UI.ToInput().Text())
			next.folder.UI.ToInput().SetTextWithoutEvent(np.folder.UI.ToInput().Text())
			if !np.errorBox.HasClass("hidden") && (np.nameInput.HasClass("invalid") || np.folder.HasClass("invalid")) {
				// Only revalidate an incomplete form. Never submit on a language change.
				if np.nameInput.UI.ToInput().Text() == "" || np.folder.UI.ToInput().Text() == "" {
					next.createProject(nil)
				}
			}
			if np.templatePath != "" {
				next.setTemplate(np.templatePath)
			}
		}
		np.Close()
		np.uiMan.Shutdown()
	})
}

func (np *NewProject) Pause()  { np.uiMan.DisableUpdate() }
func (np *NewProject) Resume() { np.uiMan.EnableUpdate() }

func (np *NewProject) Close() {
	defer tracing.NewRegion("NewProject.Close").End()
	np.doc.Destroy()
}

func (np *NewProject) showCreate(*document.Element) {
	np.doc.SetElementClassesWithoutApply(np.errorBox, "error", "hidden")
	np.doc.SetElementClasses(np.panel, "modalPanel", "creating")
	// Apply display changes before moving focus so the button's remaining
	// click handlers can't reclaim it from the newly visible field.
	np.doc.Clean()
	np.doc.FocusElement(np.nameInput)
}

func (np *NewProject) showProjects(e *document.Element) {
	np.backgroundClick(e)
	np.doc.SetElementClasses(np.panel, "modalPanel", "selecting")
}

func (np *NewProject) openProject(e *document.Element) {
	defer tracing.NewRegion("NewProject.openProject").End()
	np.showFolderPick(true)
}

func (np *NewProject) selectTemplate(e *document.Element) {
	defer tracing.NewRegion("NewProject.selectTemplate").End()
	np.uiMan.DisableUpdate()
	file_browser.Show(np.uiMan.Host, file_browser.Config{
		Title: np.uiMan.Host.Messages.Label("editor.fileSelect", "Select a file"), OnlyFiles: true,
		ExtFilter: []string{".zip"},
		OnConfirm: func(paths []string) {
			np.uiMan.EnableUpdate()
			np.setTemplate(paths[0])
		}, OnCancel: np.uiMan.EnableUpdate,
	})
}

func (np *NewProject) setTemplate(path string) {
	np.templatePath = path
	np.templatePathElm.InnerLabel().SetText(filepath.Base(path))
	np.doc.SetElementClassesWithoutApply(np.chooseTemplateBtn, "pick", "hidden")
	np.doc.SetElementClasses(np.clearTemplateBtn, "pick")
}

func (np *NewProject) clearTemplate(e *document.Element) {
	defer tracing.NewRegion("NewProject.clearTemplate").End()
	np.templatePath = ""
	np.templatePathElm.InnerLabel().SetText(np.uiMan.Host.Messages.Label("editor.noneTemplate", "No template"))
	np.doc.SetElementClassesWithoutApply(np.chooseTemplateBtn, "pick")
	np.doc.SetElementClasses(np.clearTemplateBtn, "pick", "hidden")
}

func (np *NewProject) browse(e *document.Element) {
	defer tracing.NewRegion("NewProject.createFolder").End()
	np.showFolderPick(false)
}

func (np *NewProject) showFolderPick(isOpen bool) {
	defer tracing.NewRegion("NewProject.showFolderPick").End()
	np.uiMan.DisableUpdate()
	file_browser.Show(np.uiMan.Host, file_browser.Config{
		Title: np.uiMan.Host.Messages.Label("editor.folderSelect", "Select a folder"), OnlyFolders: true,
		OnConfirm: func(paths []string) {
			np.uiMan.EnableUpdate()
			if isOpen {
				np.openProjectFolder(paths[0])
			} else {
				np.folder.UI.ToInput().SetText(paths[0])
			}
		}, OnCancel: np.uiMan.EnableUpdate,
	})
}

func (np *NewProject) createProject(e *document.Element) {
	defer tracing.NewRegion("NewProject.createProject").End()

	np.doc.SetElementClasses(np.nameInput, "fullWidth")
	np.doc.SetElementClasses(np.folder, "folderInput")

	name := np.nameInput.UI.ToInput().Text()
	folder := np.folder.UI.ToInput().Text()

	if name == "" && folder == "" {
		np.doc.SetElementClasses(np.nameInput, "fullWidth", "invalid")
		np.doc.SetElementClasses(np.folder, "folderInput", "invalid")
		np.showError(np.uiMan.Host.Messages.Label("editor.missingBoth", "Project name and folder cannot be empty."))
		return
	}
	if name == "" {
		np.doc.SetElementClasses(np.nameInput, "fullWidth", "invalid")
		np.showError(np.uiMan.Host.Messages.Label("editor.missingName", "Project name was not set."))
		return
	}
	if folder == "" {
		np.doc.SetElementClasses(np.folder, "folderInput", "invalid")
		np.showError(np.uiMan.Host.Messages.Label("editor.missingFolder", "Project folder was not set."))
		return
	}
	if np.loadingOverlay != nil {
		np.doc.SetElementClasses(np.loadingOverlay, "loadingOverlay")
	}
	if np.config.OnCreate == nil {
		slog.Error("nothing bound to OnCreate, doing nothing")
		np.Close()
		return
	}
	np.config.OnCreate(name, folder, np.templatePath, np.Close)
}

func (np *NewProject) showError(msg string) {
	if np.errorBox != nil {
		np.doc.SetElementClasses(np.errorBox, "error")
		np.errorBox.UI.Show()
		if lbl := np.errorBox.InnerLabel(); lbl != nil {
			lbl.SetText(msg)
		}
	}
}

func (np *NewProject) hideError() {
	if np.errorBox != nil {
		np.doc.SetElementClasses(np.errorBox, "error", "hidden")
	}
}

func (np *NewProject) backgroundClick(e *document.Element) {
	if np.nameInput != nil && np.nameInput.UI != nil {
		np.nameInput.UI.ToInput().RemoveFocus()
		np.doc.SetElementClasses(np.nameInput, "fullWidth")
	}
	if np.folder != nil && np.folder.UI != nil {
		np.folder.UI.ToInput().RemoveFocus()
		np.doc.SetElementClasses(np.folder, "folderInput")
	}
	np.hideError()
}

func (np *NewProject) toggleFirstTimePopups(e *document.Element) {
	defer tracing.NewRegion("NewProject.toggleFirstTimePopups").End()
	np.config.ShowFirstTimePopups = e.UI.ToCheckbox().IsChecked()
	if np.config.OnShowFirstTimePopupsChanged != nil {
		np.config.OnShowFirstTimePopupsChanged(np.config.ShowFirstTimePopups)
	}
}

func (np *NewProject) removeRecent(e *document.Element) {
	if np.config.OnRemoveRecent == nil {
		return
	}
	path := e.Attribute("data-path")
	host := np.uiMan.Host
	np.Pause()
	host.RunNextFrame(func() {
		paths, err := np.config.OnRemoveRecent(path)
		if err != nil {
			np.Resume()
			np.showError(err.Error())
			return
		}
		cfg := np.config
		cfg.RecentProjects, cfg.Error = paths, ""
		if _, err := Show(host, cfg); err != nil {
			np.Resume()
			np.showError(err.Error())
			return
		}
		np.Close()
		np.uiMan.Shutdown()
	})
}

func (np *NewProject) openRecentProject(e *document.Element) {
	defer tracing.NewRegion("NewProject.openRecentProject").End()
	np.uiMan.Host.RunOnMainThread(func() {
		np.openProjectFolder(e.Attribute("data-path"))
	})
}

func (np *NewProject) openProjectFolder(path string) {
	if np.loadingOverlay != nil {
		np.doc.SetElementClasses(np.loadingOverlay, "loadingOverlay")
	}
	if np.config.OnOpen == nil {
		slog.Error("nothing bound to OnOpen, doing nothing")
		np.Close()
		return
	}
	np.config.OnOpen(path, np.Close)
}
