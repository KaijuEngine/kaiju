//go:build editor || filedrop

/******************************************************************************/
/* editor_file_drop_router.go                                                 */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"kaijuengine.com/editor/editor_workspace/content_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
)

type FileDropHandlerId = events.Id

// FileDropHandler lets workspaces claim drops by priority and location. Any
// unclaimed drop is still imported as content for now.
type FileDropHandler struct {
	Priority    int
	AcceptsDrop func(evt windowing.FileDropEvent) bool
	HandleDrop  func(evt windowing.FileDropEvent) bool
	id          FileDropHandlerId
}

// FileDropRouter is the editor-level handoff between raw window drops and
// workspace-specific handling.
type FileDropRouter struct {
	dropHandlers        []FileDropHandler
	handleUnclaimedDrop func(evt windowing.FileDropEvent)
	nextHandlerId       FileDropHandlerId
	windowDropEventId   events.Id
	host                *engine.Host
	mutex               sync.Mutex
}

func (ed *Editor) FileDropRouter() *FileDropRouter { return &ed.fileDropRouter }

func (ed *Editor) connectFileDropRouter() {
	defer tracing.NewRegion("Editor.connectFileDropRouter").End()
	ed.fileDropRouter.StartListeningForWindowFileDrops(ed.host, ed.importUnclaimedFileDropAsContent)
	ed.host.OnClose.Add(ed.fileDropRouter.StopListeningForWindowFileDrops)
	ed.host.Window.SetFileDropEnabled(true)
}

func (ed *Editor) importUnclaimedFileDropAsContent(evt windowing.FileDropEvent) {
	defer tracing.NewRegion("Editor.importUnclaimedFileDropAsContent").End()
	ids := content_workspace.ImportPaths(evt.Paths, ed.ProjectFileSystem(), ed.Cache())
	if len(ids) == 0 {
		return
	}
	// The content-added listeners index the new GUID for the texture cache.
	// Complete the import even when the workspace cannot place the asset.
	ed.events.OnContentAdded.Execute(ids)
	stage, ok := ed.currentWorkspace.(interface {
		DropImportedSVG(*content_database.CachedContent, int, int)
	})
	if !ok || ed.blurred > 0 || ed.buildJobs.active() || len(evt.Paths) != 1 || len(ids) != 1 ||
		!strings.EqualFold(filepath.Ext(evt.Paths[0]), ".svg") {
		return
	}
	if info, err := os.Stat(evt.Paths[0]); err != nil || !info.Mode().IsRegular() {
		return
	}
	if cc, err := ed.Cache().Read(ids[0]); err == nil && cc.Config.Type == (content_database.SVG{}).TypeName() {
		stage.DropImportedSVG(&cc, evt.X, evt.Y)
	}
}

func (r *FileDropRouter) StartListeningForWindowFileDrops(host *engine.Host, handleUnclaimedDrop func(evt windowing.FileDropEvent)) {
	defer tracing.NewRegion("FileDropRouter.StartListeningForWindowFileDrops").End()
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.host != nil && r.windowDropEventId != 0 {
		r.host.Window.OnFileDrop().Remove(r.windowDropEventId)
	}
	r.host = host
	r.handleUnclaimedDrop = handleUnclaimedDrop
	r.windowDropEventId = host.Window.OnFileDrop().Add(r.handleWindowFileDrop)
}

func (r *FileDropRouter) AddDropHandler(handler FileDropHandler) FileDropHandlerId {
	defer tracing.NewRegion("FileDropRouter.AddDropHandler").End()
	r.mutex.Lock()
	defer r.mutex.Unlock()
	r.nextHandlerId++
	handler.id = r.nextHandlerId
	r.dropHandlers = append(r.dropHandlers, handler)
	slices.SortFunc(r.dropHandlers, func(a, b FileDropHandler) int {
		return b.Priority - a.Priority
	})
	return handler.id
}

func (r *FileDropRouter) RemoveDropHandler(id FileDropHandlerId) {
	defer tracing.NewRegion("FileDropRouter.RemoveDropHandler").End()
	r.mutex.Lock()
	defer r.mutex.Unlock()
	for i := range r.dropHandlers {
		if r.dropHandlers[i].id == id {
			r.dropHandlers = slices.Delete(r.dropHandlers, i, i+1)
			return
		}
	}
}

func (r *FileDropRouter) StopListeningForWindowFileDrops() {
	defer tracing.NewRegion("FileDropRouter.StopListeningForWindowFileDrops").End()
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.host != nil && r.windowDropEventId != 0 {
		r.host.Window.OnFileDrop().Remove(r.windowDropEventId)
	}
	r.dropHandlers = nil
	r.handleUnclaimedDrop = nil
	r.windowDropEventId = 0
	r.host = nil
}

func (r *FileDropRouter) handleWindowFileDrop(evt windowing.FileDropEvent) {
	defer tracing.NewRegion("FileDropRouter.handleWindowFileDrop").End()
	r.mutex.Lock()
	handlers := slices.Clone(r.dropHandlers)
	handleUnclaimedDrop := r.handleUnclaimedDrop
	r.mutex.Unlock()
	for i := range handlers {
		handler := &handlers[i]
		if handler.HandleDrop == nil {
			continue
		}
		if handler.AcceptsDrop != nil && !handler.AcceptsDrop(evt) {
			continue
		}
		if handler.HandleDrop(evt) {
			return
		}
	}
	if handleUnclaimedDrop != nil {
		handleUnclaimedDrop(evt)
	}
}
