/******************************************************************************/
/* create_entity_data_overlay.go                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package create_entity_data

import (
	"log/slog"

	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/profiler/tracing"
)

type CreateEntityDataOverlay struct {
	fs        *project_file_system.FileSystem
	doc       *document.Document
	uiMan     ui.Manager
	config    Config
	nameInput *document.Element
	language  string
	folder    *document.Element
	errorElm  *document.Element
}

type Config struct {
	OnCreate func(path string)
	OnCancel func()
}

func Show(host *engine.Host, fs *project_file_system.FileSystem, config Config) (*CreateEntityDataOverlay, error) {
	defer tracing.NewRegion("create_entity_data.Show").End()
	c := &CreateEntityDataOverlay{
		fs:       fs,
		config:   config,
		language: "go",
	}
	c.uiMan.Init(host)
	var err error
	c.doc, err = markup.DocumentFromHTMLAsset(&c.uiMan, "editor/ui/overlay/create_entity_data.go.html",
		c.config, map[string]func(*document.Element){
			"browse":         c.browse,
			"confirm":        c.confirm,
			"cancel":         c.cancel,
			"chooseLanguage": c.chooseLanguage,
		})
	if err != nil {
		return c, err
	}
	c.nameInput, _ = c.doc.GetElementById("nameInput")
	c.folder, _ = c.doc.GetElementById("folder")
	c.errorElm, _ = c.doc.GetElementById("error")
	c.errorElm.UI.Hide()
	// Changing language, browsing, and cancelling all blur the active input.
	c.nameInput.UI.ToInput().SetSubmitOnBlur(false)
	c.folder.UI.ToInput().SetSubmitOnBlur(false)
	c.nameInput.UI.ToInput().Focus()
	return c, err
}

func (c *CreateEntityDataOverlay) Close() {
	defer tracing.NewRegion("CreateEntityDataOverlay.Close").End()
	c.doc.Destroy()
}

func (c *CreateEntityDataOverlay) browse(e *document.Element) {
	c.uiMan.DisableUpdate()
	file_browser.Show(c.uiMan.Host, file_browser.Config{
		Title:        "Choose a component folder under src",
		StartingPath: c.fs.FullPath(project_file_system.ProjectCodeFolder),
		OnConfirm: func(paths []string) {
			c.folder.UI.ToInput().SetText(paths[0])
			c.uiMan.EnableUpdate()
		},
		OnCancel:    c.uiMan.EnableUpdate,
		OnlyFolders: true,
	})
}

func (c *CreateEntityDataOverlay) chooseLanguage(e *document.Element) {
	c.language = e.Attribute("data-language")
	for _, lang := range []string{"go", "lua"} {
		button, _ := c.doc.GetElementById(lang)
		classes := []string{"language"}
		if lang == c.language {
			classes = append(classes, "active")
		}
		c.doc.SetElementClasses(button, classes...)
	}
	c.errorElm.UI.Hide()
	c.nameInput.UI.ToInput().Focus()
}

func (c *CreateEntityDataOverlay) confirm(e *document.Element) {
	defer tracing.NewRegion("CreateEntityDataOverlay.confirm").End()
	path, err := createComponent(c.fs, c.language,
		c.nameInput.UI.ToInput().Text(), c.folder.UI.ToInput().Text())
	if err != nil {
		slog.Error("failed to create gameplay component", "error", err)
		c.errorElm.InnerLabel().SetText(err.Error())
		c.errorElm.UI.Show()
		return
	}
	c.Close()
	if c.config.OnCreate != nil {
		c.config.OnCreate(path)
	}
}

func (c *CreateEntityDataOverlay) cancel(e *document.Element) {
	defer tracing.NewRegion("CreateEntityDataOverlay.cancel").End()
	c.Close()
	if c.config.OnCancel != nil {
		c.config.OnCancel()
	}
}
