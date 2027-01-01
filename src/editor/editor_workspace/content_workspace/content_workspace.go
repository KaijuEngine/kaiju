/******************************************************************************/
/* content_workspace.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_workspace

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"weak"

	"kaijuengine.com/editor/editor_events"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/editor_overlay/input_prompt"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/compression"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_database/content_previews"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/filesystem"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

const (
	// ID is the stable workspace identifier used for registration, settings,
	// and SelectWorkspace calls.
	ID = "content"

	// DisplayName is the label shown on the content workspace's menu bar tab.
	DisplayName = "Content"
)

func init() {
	editor_workspace_registry.Register(&ContentWorkspace{})
}

type ContentWorkspace struct {
	common_workspace.CommonWorkspace
	pfs                *project_file_system.FileSystem
	cache              *content_database.Cache
	editor             editor_workspace.WorkspaceEditorInterface
	typeFilters        klib.Set[string]
	typeFiltersDisable klib.Set[string]
	tagFilters         klib.Set[string]
	tagFiltersDisable  klib.Set[string]
	query              string
	contentList        *document.Element
	tagFilterList      *document.Element
	entryTemplate      *document.Element
	tagFilterTemplate  *document.Element
	sortBy             string
	descending         bool
	showTagSearch      bool
	selectedContent    []*document.Element
	rightBody          *document.Element
	tooltip            EntryTooltip
	settings           *folderSettingsDialog
	rvt                *rvtDialog
	compression        *compressionDialog
	compressionUndo    *compression.Policy
	cancelTextureBuild func()
	packaging          project.AlwaysPackageReview
	pageData           WorkspaceUIData
	isListMode         bool
	contentLoader      BatchedContentLoader
	audio              ContentAudioView
	info               struct {
		multiSelectNote  *document.Element
		nameInput        *document.Element
		tagList          *document.Element
		entryTagTemplate *document.Element
		newTagInput      *document.Element
		newTagHint       *document.Element
		tagHintTemplate  *document.Element
	}
}

func (w *ContentWorkspace) ID() string          { return ID }
func (w *ContentWorkspace) DisplayName() string { return DisplayName }
func (w *ContentWorkspace) IsRequired() bool    { return true }

func (w *ContentWorkspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	defer tracing.NewRegion("ContentWorkspace.Initialize").End()
	host := ed.Host()
	w.pfs = ed.ProjectFileSystem()
	w.cache = ed.Cache()
	w.editor = ed
	w.contentLoader.Configure(host, DefaultContentLoadBatchSize, w.addContentBatch)
	w.audio.workspace = weak.Make(w)
	ids := w.pageData.SetupUIData(w.cache)
	if err := w.CommonWorkspace.InitializeWithUI(host,
		"editor/ui/workspace/content_workspace.go.html", w.pageData, map[string]func(*document.Element){
			"openCompression":   w.openCompression,
			"folderCompression": w.folderCompression,
			"inputFilter":       w.inputFilter,
			"tagFilter":         w.tagFilter,
			"chooseFolder":      w.chooseFolder,
			"selectFolder":      w.selectFolder,
			"allTypes":          w.allTypes,
			"resetFilters":      w.resetFilters,
			"showMissing": func(*document.Element) {
				w.useFolder("Content")
				search := w.el("contentSearch")
				search.UI.ToInput().SetTextWithoutEvent("missing:true")
				w.inputFilter(search)
			},
			"toggleTagSearch":       w.toggleTagSearch,
			"showTagInput":          w.showTagInput,
			"sortEntries":           w.sortEntries,
			"reverseSort":           w.reverseSort,
			"moreActions":           w.moreActions,
			"newFolder":             w.newFolder,
			"newRVT":                w.newRVT,
			"folderSettings":        w.folderSettings,
			"showFolderHint":        func(*document.Element) { w.el("folderHint").UI.Show() },
			"hideFolderHint":        func(*document.Element) { w.el("folderHint").UI.Hide() },
			"clickImport":           w.clickImport,
			"toggleListView":        w.toggleListView,
			"clickFilter":           w.clickFilter,
			"clickEntry":            w.clickEntry,
			"clickDeleteTag":        w.clickDeleteTag,
			"updateTagHint":         w.updateTagHint,
			"submitNewTag":          w.submitNewTag,
			"clickTagHint":          w.clickTagHint,
			"submitName":            w.submitName,
			"clickReimport":         w.clickReimport,
			"changeGeometry":        w.changeVirtualizedGeometry,
			"changeTextureFilter":   w.changeTextureFilter,
			"changeVirtualTexture":  w.changeVirtualTexture,
			"toggleTextureIsSprite": w.toggleTextureIsSprite,
			"openSpriteEditor":      w.openSpriteEditor,
			"entryMouseEnter": func(e *document.Element) {
				if !w.IsBlurred && !windowing.HasDragData() {
					w.tooltip.Enter(e)
				}
			},
			"entryMouseMove": func(e *document.Element) {
				if !w.IsBlurred && !windowing.HasDragData() {
					w.tooltip.Move(e)
				}
			},
			"entryMouseLeave":     w.tooltip.Leave,
			"rightClickContent":   w.rightClickContent,
			"rightClickTag":       w.rightClickTag,
			"clickClearSelection": w.clickClearSelection,
			"toggleMeshEntry":     w.toggleMeshEntry,
			"clickPlayAudio":      w.clickPlayAudio,
			"changeAudioPosition": w.changeAudioPosition,
			"clickOpenInEditor":   w.clickOpenInEditor,
		}); err != nil {
		return err
	}
	w.tagFilters = klib.NewSet[string]()
	w.tagFiltersDisable = klib.NewSet[string]()
	w.typeFilters = klib.NewSet[string]()
	w.typeFiltersDisable = klib.NewSet[string]()

	w.contentList, _ = w.Doc.GetElementById("contentList")
	w.tagFilterList, _ = w.Doc.GetElementById("tagFilterList")
	w.entryTemplate, _ = w.Doc.GetElementById("entryTemplate")
	w.tagFilterTemplate, _ = w.Doc.GetElementById("tagFilterTemplate")
	w.info.entryTagTemplate, _ = w.Doc.GetElementById("entryTagTemplate")
	w.rightBody, _ = w.Doc.GetElementById("rightBody")
	w.info.multiSelectNote, _ = w.Doc.GetElementById("multiSelectNote")
	w.info.nameInput, _ = w.Doc.GetElementById("entryName")
	w.info.tagList, _ = w.Doc.GetElementById("entryTags")
	w.info.newTagInput, _ = w.Doc.GetElementById("newTagInput")
	w.info.newTagHint, _ = w.Doc.GetElementById("newTagHint")
	w.info.tagHintTemplate, _ = w.Doc.GetElementById("tagHintTemplate")
	w.audio.audioPlayer, _ = w.Doc.GetElementById("audioPlayer")
	w.tooltip.Init(&w.UiMan, w.cache)

	edEvts := w.editor.Events()
	edEvts.OnContentAdded.Add(w.addContent)
	edEvts.OnContentRefreshed.Add(w.refreshContent)
	edEvts.OnContentChangesSaved.Add(w.refreshTextureFilter)
	edEvts.OnContentRemoved.Add(w.removeContentView)
	edEvts.OnFocusContent.Add(w.focusContent)
	edEvts.OnContentPreviewGenerated.Add(w.contentPreviewGenerated)
	edEvts.OnTagAdded.Add(w.handleTagsChanged)
	edEvts.OnTagRemoved.Add(w.handleTagsChanged)
	edEvts.OnContentAdded.Execute(ids)
	w.audio.audioPlayer.UI.Entity().OnDeactivate.Add(w.audio.stopAudio)
	return nil
}

// Shutdown is called when the editor disables this workspace at runtime. It
// drops the UI document. (Event subscriptions are not currently tracked for
// removal — the editor process owns the EditorEvents lifetime so leaked
// subscriptions are harmless until restart. Add explicit Remove calls if
// disabling/re-enabling within a session becomes a hot path.)
func (w *ContentWorkspace) Shutdown() {
	defer tracing.NewRegion("ContentWorkspace.Shutdown").End()
	w.cancelTerrainDrag()
	if w.cancelTextureBuild != nil {
		w.cancelTextureBuild()
		w.cancelTextureBuild = nil
	}
	if w.rvt != nil {
		w.rvt.close(nil)
	}
	if w.settings != nil {
		w.settings.close(nil)
	}
	if d := w.compression; d != nil {
		d.dismiss()
	}
	w.contentLoader.Stop()
	w.CommonShutdown()
}

func (w *ContentWorkspace) Open() {
	defer tracing.NewRegion("ContentWorkspace.Open").End()
	w.CommonOpen()
	w.el("terrainDragPreview").UI.Hide()
	w.refreshPackaging()
	w.el("folderHint").UI.Hide()
	w.entryTemplate.UI.Hide()
	w.tagFilterTemplate.UI.Hide()
	w.info.entryTagTemplate.UI.Hide()
	w.info.tagHintTemplate.UI.Hide()
	w.info.newTagHint.UI.Hide()
	w.info.newTagInput.UI.Hide()
	w.el("tagSearch").UI.SetVisibility(w.showTagSearch)
	w.tooltip.Hide()
	w.refreshFolders()
	w.el("contentError").UI.Hide()
	w.refreshFilters()
	if w.compression != nil {
		// Preserve the browser scroll position across live comparisons.
		w.applyFilters()
	} else {
		w.runFilter()
	}
	w.showRightPanel()
	w.Doc.Clean()
	if d := w.compression; d != nil {
		d.resume()
	}
}

func (w *ContentWorkspace) Close() {
	defer tracing.NewRegion("ContentWorkspace.Close").End()
	w.cancelTerrainDrag()
	if w.rvt != nil {
		w.rvt.close(nil)
	}
	if w.settings != nil {
		w.settings.close(nil)
	}
	if d := w.compression; d != nil {
		d.suspend()
	}
	w.tooltip.Hide()
	w.CommonClose()
}

func (w *ContentWorkspace) Hotkeys() []common_workspace.HotKey {
	return []common_workspace.HotKey{}
}

func (w *ContentWorkspace) Update(deltaTime float64) {
	if ids := w.contentLoader.VisiblePreviews(w.contentList); len(ids) != 0 {
		if previewer := w.editor.ContentPreviewer(); previewer != nil {
			previewer.GeneratePreviews(ids)
		}
	}
	w.audio.update(deltaTime)
}

func (w *ContentWorkspace) clickImport(*document.Element) {
	defer tracing.NewRegion("ContentWorkspace.clickImport").End()
	w.UiMan.DisableUpdate()
	file_browser.Show(w.Host, file_browser.Config{
		StartingPath: w.editor.ProjectFileSystem().FullPath(""),
		ExtFilter:    content_database.ImportableTypes,
		MultiSelect:  true,
		OnConfirm: func(paths []string) {
			w.UiMan.EnableUpdate()
			w.importPaths(paths)
		}, OnCancel: func() {
			w.UiMan.EnableUpdate()
		},
	})
}

func (w *ContentWorkspace) importPaths(paths []string) {
	defer tracing.NewRegion("ContentWorkspace.importPaths").End()
	index := ImportPaths(paths, w.pfs, w.cache)
	if len(index) == 0 {
		return
	}
	w.editor.Events().OnContentAdded.Execute(index)
}

// ImportPaths is shared by the content workspace and global file-drop routing.
func ImportPaths(paths []string, pfs *project_file_system.FileSystem, cache *content_database.Cache) []string {
	defer tracing.NewRegion("ContentWorkspace.ImportPaths").End()
	index := []string{}
	importPaths := make([]string, 0, len(paths))
	for i := range paths {
		info, err := os.Stat(paths[i])
		if err != nil {
			slog.Error("failed to stat import path", "path", paths[i], "error", err)
			continue
		}
		if !info.IsDir() {
			importPaths = klib.AppendUnique(importPaths, paths[i])
			continue
		}
		files, err := cache.AddFolder(pfs, paths[i])
		if err != nil {
			slog.Error("adding Content folder", "path", paths[i], "error", err)
			continue
		}
		importPaths = append(importPaths, files...)
	}
	for i := range importPaths {
		res, err := content_database.Import(importPaths[i], pfs, cache, "")
		if err != nil {
			slog.Error("failed to import content", "path", importPaths[i], "error", err)
			continue
		}
		for j := range res {
			var addDependencies func(target *content_database.ImportResult)
			addDependencies = func(target *content_database.ImportResult) {
				index = klib.AppendUnique(index, target.Id)
				for k := range target.Dependencies {
					addDependencies(&target.Dependencies[k])
				}
			}
			addDependencies(&res[j])
		}
	}
	if len(index) == 0 {
		slog.Warn("paths did not produce importable content", "paths", paths)
	}
	return index
}

func (w *ContentWorkspace) toggleListView(e *document.Element) {
	w.contentLoader.InvalidateTiles()
	w.isListMode = e.Attribute("id") == "listView"
	w.Doc.SetElementClassesWithoutApply(w.el("gridView"), "icon", "view")
	w.Doc.SetElementClassesWithoutApply(w.el("listView"), "icon", "view")
	w.Doc.SetElementClassesWithoutApply(e, "icon", "view", "active")
	if w.isListMode {
		w.Doc.SetElementClassesWithoutApply(w.contentList, "wide")
	} else {
		w.Doc.SetElementClassesWithoutApply(w.contentList)
	}
	w.Doc.ApplyStyles()
	w.contentList.UIPanel.ResetScroll()
}

func (w *ContentWorkspace) addContent(ids []string) {
	defer tracing.NewRegion("ContentWorkspace.addContent").End()
	w.refreshFolders()
	if w.Doc.IsActive() {
		w.refreshPackaging()
	}
	w.contentLoader.Enqueue(ids)
}

func (w *ContentWorkspace) addContentBatch(ids []string) {
	defer tracing.NewRegion("ContentWorkspace.addContentBatch").End()
	if len(ids) == 0 {
		return
	}
	ccAll := make([]content_database.CachedContent, 0, len(ids))
	for i := range ids {
		if _, ok := w.Doc.GetElementById(ids[i]); !ok {
			cc, err := w.cache.Read(ids[i])
			if err != nil {
				slog.Error("failed to read the cached content", "id", ids[i], "error", err)
				continue
			}
			ccAll = append(ccAll, cc)
		}
	}
	cpys := w.Doc.DuplicateElementRepeatWithoutApplyStyles(w.entryTemplate, len(ccAll))
	for i := range cpys {
		cc := &ccAll[i]
		w.Doc.SetElementIdWithoutApplyStyles(cpys[i], cc.Id())
		cpys[i].SetAttribute("data-content-id", cc.Id())
		cpys[i].SetAttribute("data-mesh-key", "")
		cpys[i].SetAttribute("data-type", strings.ToLower(cc.Config.Type))
		cpys[i].SetAttribute("data-expanded", "false")
		w.setEntryName(cpys[i], *cc)
		w.packageIndicator(cpys[i])
		if !cc.Missing {
			w.loadEntryImage(cpys[i], cc)
		}
		w.setEntryType(cpys[i], cc.Config.Type)
		if !cc.Missing {
			switch cc.Config.Type {
			case content_database.RVT{}.TypeName():
				cpys[i].UI.AddEvent(ui.EventTypeDoubleClick, w.rvtAction(cc.Id()).Call)
			case content_database.Terrain{}.TypeName():
				tile := cpys[i]
				tile.UI.AddEvent(ui.EventTypeDoubleClick, w.terrainAction(cc.Id()).Call)
				tile.UI.AddEvent(ui.EventTypeDragStart, func() { w.startTerrainDrag(tile) })
			}
		}
		submeshes := contentWorkspaceMeshSubmeshes(cc.Config.Mesh)
		hasExpandable := len(submeshes) > 1 || HasExpandableSprites(cc)
		cpys[i].SetAttribute("data-has-submeshes", fmt.Sprintf("%t", hasExpandable))
		w.setMeshExpandVisible(cpys[i], hasExpandable)
	}
	w.orderEntries()
	w.refreshFilters()
	w.runFilter()
	for _, cc := range ccAll {
		if !cc.Missing && !cc.IsTexture() {
			w.contentLoader.DeferPreview(cc.Id())
		}
	}
}

func (w *ContentWorkspace) setEntryName(entry *document.Element, cc content_database.CachedContent) {
	name := cc.Config.Name
	if cc.Missing {
		name = w.Host.Messages.Label("editor.content.missing", "Missing") + " · " + name
	} else if (cc.Config.Type == "SVG" || cc.Config.Type == "Motion" || cc.Config.Type == "Terrain") && cc.ImportError() != nil {
		name = w.Host.Messages.Label("editor.content.invalid", "Invalid") + " · " + name
	}
	entry.Children[1].InnerLabel().SetText(name)
}

func (w *ContentWorkspace) focusContent(id string) {
	defer tracing.NewRegion("ContentWorkspace.focusContent").End()
	if !w.Doc.IsActive() {
		return
	}
	ref := kaiju_mesh.ParseMeshRef(id)
	elm, ok := w.Doc.GetElementById(ref.Asset)
	if !ok {
		slog.Warn("could not locate the content in the content workspace", "id", id)
		return
	}
	// Reveal assets hidden by the current folder, type/tag filters, or search query.
	if cc, err := w.cache.Read(ref.Asset); err == nil {
		prefix := w.cache.Destination() + "/"
		if !strings.HasPrefix(cc.Path, prefix) {
			w.useFolder(filepath.ToSlash(filepath.Dir(cc.Path)))
		}
	}
	if !elm.UI.IsActive() {
		w.resetFilters(nil)
	}
	if ref.Key != "" && elm.Attribute("data-has-submeshes") == "true" {
		if elm.Attribute("data-expanded") != "true" {
			ExpandSubmeshes(w.editor, w.Doc, w.entryTemplate, elm, w.setupSubmeshEntry)
			elm.SetAttribute("data-expanded", "true")
			if len(elm.Children) > 3 {
				elm.Children[3].InnerLabel().SetText("-")
			}
			w.runFilter()
		}
		if sub, ok := w.Doc.GetElementById(contentWorkspaceSubmeshElementId(ref.Asset, ref.Key)); ok {
			elm = sub
		}
	}
	w.clearSelection()
	w.appendSelected(elm)
	w.showRightPanel()
	w.Doc.Clean()
	if parent := elm.Parent.Value(); parent != nil {
		parent.UI.ToPanel().ScrollToChild(elm.UI)
	}
}

func (w *ContentWorkspace) contentPreviewGenerated(id string) {
	defer tracing.NewRegion("ContentWorkspace.contentPreviewGenerated").End()
	ref := kaiju_mesh.ParseMeshRef(id)
	elementId := ref.Asset
	if ref.Key != "" {
		elementId = contentWorkspaceSubmeshElementId(ref.Asset, ref.Key)
	}
	elm, ok := w.Doc.GetElementById(elementId)
	if !ok {
		return
	}
	tex, err := w.editor.ContentPreviewer().LoadPreviewImage(id)
	if err != nil && elm.Attribute("data-type") != "stage" && elm.Attribute("data-type") != "terrain" {
		return
	}
	w.setPreview(elm, tex)
}

func (w *ContentWorkspace) loadEntryImage(e *document.Element, cc *content_database.CachedContent) {
	defer tracing.NewRegion("ContentWorkspace.loadEntryImage").End()
	if cc.IsTexture() && cc.ImportError() == nil {
		// goroutine
		go func() {
			tex, err := LoadTileTexture(w.Host.TextureCache(), cc)
			if err != nil {
				slog.Error("failed to load the texture", "id", cc.Id(), "error", err)
				return
			}
			// This has to happen before delayed create to have access to the texture data
			isTransparent := cc.Config.Type == "SVG" || tex.ReadPendingDataForTransparency()
			w.Host.RunOnMainThread(func() {
				if current, ok := w.Doc.GetElementById(cc.Id()); ok && current == e {
					// An earlier filter's preview may finish after a new selection.
					if latest, _ := w.Host.TextureCache().Find(tex.Key, textures.TextureFilterLinear); latest != tex {
						return
					}
					w.setPreview(e, tex)
					if isTransparent {
						entryPreview(e).UIPanel.SetUseBlending(true)
					}
				}
			})
		}()
	}
}

func (w *ContentWorkspace) setupSubmeshEntry(e *document.Element, cc *content_database.CachedContent, submesh content_database.MeshSubmeshConfig) {
	w.Doc.SetElementIdWithoutApplyStyles(e, contentWorkspaceSubmeshElementId(cc.Id(), submesh.Key))
	e.SetAttribute("data-content-id", cc.Id())
	e.SetAttribute("data-mesh-key", submesh.Key)
	e.SetAttribute("data-parent-id", cc.Id())
	e.SetAttribute("data-type", strings.ToLower(cc.Config.Type))
	e.SetAttribute("data-expanded", "")
	e.SetAttribute("data-has-submeshes", "false")
	w.Doc.SetElementClassesWithoutApply(e, "entry", "meshChild")
	e.Children[1].InnerLabel().SetText(contentWorkspaceMeshName(submesh.Name, submesh.Key))
	w.setMeshExpandVisible(e, false)
	w.setEntryType(e, "Mesh")
	e.Children[4].InnerLabel().SetText(w.Host.Messages.Label("editor.content.submesh", "Submesh"))
}

func (w *ContentWorkspace) setMeshExpandVisible(e *document.Element, visible bool) {
	if len(e.Children) <= 3 {
		return
	}
	if visible {
		e.Children[3].UI.Show()
	} else {
		e.Children[3].UI.Hide()
	}
}

func (w *ContentWorkspace) inputFilter(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.inputFilter").End()
	w.query = strings.ToLower(e.UI.ToInput().Text())
	w.contentList.UIPanel.ResetScroll()
	w.filterEntries()
}

func (w *ContentWorkspace) tagFilter(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.tagFilter").End()
	w.filterTagRows()
}

func (w *ContentWorkspace) clickFilter(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.clickFilter").End()
	inverted := w.Host.Window.Keyboard.HasAlt()
	isSelected := false
	if inverted {
		isSelected = slices.Contains(e.ClassList(), "inverted")
	} else {
		isSelected = slices.Contains(e.ClassList(), "selected")
	}
	isSelected = !isSelected
	typeName := e.Attribute("data-type")
	tagName := e.Attribute("data-tag")
	var targetList klib.Set[string]
	var invTargetList klib.Set[string]
	var name string
	if typeName != "" {
		targetList = w.typeFilters
		invTargetList = w.typeFiltersDisable
		name = typeName
	}
	if tagName != "" {
		targetList = w.tagFilters
		invTargetList = w.tagFiltersDisable
		name = tagName
	}
	if inverted {
		targetList, invTargetList = invTargetList, targetList
	}
	if isSelected {
		className := "selected"
		if inverted {
			className = "inverted"
		}
		w.Doc.SetElementClassesWithoutApply(e, "row", className)
		targetList.Add(name)
	} else {
		w.Doc.SetElementClassesWithoutApply(e, "row")
		targetList.Remove(name)
	}
	// Remove it from inverse list in both cases intentionally
	invTargetList.Remove(name)
	w.runFilter()
}

func (w *ContentWorkspace) clearSelection() {
	for _, e := range w.selectedContent {
		w.markEntry(e, false)
	}
	w.selectedContent = klib.WipeSlice(w.selectedContent)
	w.hideRightPanel()
}

func (w *ContentWorkspace) markEntry(e *document.Element, selected bool) {
	classes := []string{"entry"}
	if e.Attribute("data-parent-id") != "" {
		classes = append(classes, "meshChild")
	}
	if selected {
		classes = append(classes, "selected")
	}
	w.Doc.SetElementClassesWithoutApply(e, classes...)
	w.Doc.ApplySubtreeStyles(e)
}

func (w *ContentWorkspace) appendSelected(e *document.Element) {
	w.selectedContent = append(w.selectedContent, e)
	w.markEntry(e, true)
}

func (w *ContentWorkspace) removeSelected(e *document.Element) {
	w.markEntry(e, false)
	w.selectedContent = klib.SlicesRemoveElement(w.selectedContent, e)
}

func (w *ContentWorkspace) clickEntry(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.clickEntry").End()
	w.el("contentError").UI.Hide()
	if len(w.selectedContent) == 1 && w.selectedContent[0] == e && !w.Host.Window.Keyboard.HasCtrlOrMeta() {
		return
	}
	kb := &w.Host.Window.Keyboard
	if kb.HasShift() && len(w.selectedContent) > 0 {
		list := w.selectedContent[0].Parent.Value()
		from := list.IndexOfChild(e)
		idx := list.IndexOfChild(w.selectedContent[len(w.selectedContent)-1])
		if from == idx {
			return
		}
		if idx < from {
			from, idx = idx, from
		}
		for i := from; i <= idx; i++ {
			t := list.Children[i]
			if slices.Contains(w.selectedContent, t) || !t.UI.IsActive() {
				continue
			}
			w.appendSelected(t)
		}
	} else if kb.HasCtrlOrMeta() && slices.Contains(w.selectedContent, e) {
		w.removeSelected(e)
	} else {
		if !kb.HasCtrlOrMeta() {
			for _, old := range w.selectedContent {
				w.markEntry(old, false)
			}
			w.selectedContent = w.selectedContent[:0]
		}
		w.appendSelected(e)
	}
	w.showRightPanel()
	e.Parent.Value().UI.ToPanel().ScrollToChild(e.UI)
}

func (w *ContentWorkspace) hideRightPanel() {
	w.rightBody.UI.Hide()
}

func (w *ContentWorkspace) clickDeleteTag(e *document.Element) {
	w.changeSelectedTag(e.Attribute("data-tag"), false)
}

func (w *ContentWorkspace) updateTagHint(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.updateTagHint").End()
	q := strings.ToLower(e.UI.ToInput().Text())
	if q == "" {
		w.info.newTagHint.UI.Hide()
		return
	}
	options := make([]string, 0)
	for tag := range w.pageData.Tags {
		if strings.Contains(strings.ToLower(tag), q) {
			options = append(options, tag)
		}
	}
	if len(options) == 0 {
		w.info.newTagHint.UI.Hide()
		return
	}
	slices.Sort(options)
	for i, row := range w.rows(w.info.tagHintTemplate, len(options)) {
		row.InnerLabel().SetText(options[i])
	}
	w.info.newTagHint.UI.Show()
	w.Doc.ApplySubtreeStyles(w.info.newTagHint)
}

func (w *ContentWorkspace) submitNewTag(e *document.Element) {
	input := e.UI.ToInput()
	// Blur also submits edited inputs. A suggestion click supplies its own tag.
	if input.IsFocused() {
		w.changeSelectedTag(input.Text(), true)
	}
}

func (w *ContentWorkspace) clickTagHint(e *document.Element) {
	w.changeSelectedTag(e.InnerLabel().Text(), true)
}

func (w *ContentWorkspace) submitName(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.submitName").End()
	w.tooltip.Hide()
	w.el("contentError").UI.Hide()
	name := strings.TrimSpace(e.UI.ToInput().Text())
	if name == "" {
		slog.Warn("The name for the content can't be left blank, ignoring change")
		return
	}
	ids := w.selectedIds()
	for _, id := range ids {
		cc, err := w.cache.Rename(id, name, w.pfs)
		if errors.Is(err, content_database.CacheContentNameEqual) {
			continue
		}
		if err != nil {
			slog.Warn("renaming Content", "id", id, "error", err)
			w.contentError(contentDiagnostic(w.Host.Messages, err, w.Host.Messages.Label("editor.content.diagnostic.rename", "Could not rename the asset. Check the name and editor log.")))
			continue
		}
		if entry, ok := w.Doc.GetElementById(id); ok {
			w.setEntryName(entry, cc)
		}
		w.editor.Events().OnContentRenamed.Execute(id)
	}
	w.refreshPackaging()
	w.orderEntries()
	w.runFilter()
	w.showRightPanel()
}

func (w *ContentWorkspace) clickReimport(*document.Element) {
	defer tracing.NewRegion("ContentWorkspace.clickReimport").End()
	for i, id := range w.selectedIds() {
		res, err := content_database.Reimport(id, w.pfs, w.cache)
		if entry, ok := w.Doc.GetElementById(id); ok && entry.Attribute("data-type") == "svg" {
			if cc, readErr := w.cache.Read(id); readErr == nil {
				w.setEntryName(entry, cc)
				if len(w.selectedContent) == 1 {
					w.showRightPanel()
				}
			}
		}
		if err != nil {
			slog.Error("failed to re-import the content", "error", err)
			continue
		}
		slog.Info("successfully re-import the content", "id", id)
		cc, err := w.cache.Read(res.Id)
		if err != nil {
			slog.Error("failed to load the re-imported content from cache", "id", res.Id, "error", err)
			continue
		}
		if cc.IsTexture() {
			editor_workspace.RefreshTexture(w.Host, cc)
			w.editor.Events().OnContentChangesSaved.Execute(cc.Id())
		} else if cc.Config.Type == (content_database.Mesh{}).TypeName() {
			editor_workspace.RefreshParticleMeshes(w.Host, cc)
			w.editor.Events().OnContentChangesSaved.Execute(cc.Id())
		} else if content_previews.HasSourcePreview(cc) {
			w.editor.Events().OnContentChangesSaved.Execute(cc.Id())
		}
		w.loadEntryImage(w.selectedContent[i], &cc)
	}
}

func (w *ContentWorkspace) clickDelete(*document.Element) {
	defer tracing.NewRegion("ContentWorkspace.clickDelete").End()
	w.requestDelete(w.selectedIds(), "")
}

// Keep the checked targets independent of the live selection. Removing even
// one source can rebuild both browsers and clear their selections.
func (w *ContentWorkspace) requestDelete(ids []string, tag string) {
	if len(ids) == 0 {
		return
	}
	targets := make([]content_database.CachedContent, 0, len(ids))
	for _, id := range ids {
		cc, err := w.cache.Read(id)
		if err != nil {
			slog.Error("Cannot check content for deletion", "id", id, "error", err)
			return
		}
		if cc.Virtual {
			slog.Warn("Embedded content belongs to its source file", "path", cc.Path)
			return
		}
		targets = append(targets, cc)
	}
	// Each lookup can scan the entire project. Keep that work off the UI thread.
	w.editor.BlurInterface()
	p := w.editor.Project()
	host := w.Host
	slog.Info("Checking content references before deletion", "files", len(targets))
	go func() {
		items, err := deletionWarnings(host.Messages, targets, p.FindReferences)
		host.RunOnMainThread(func() {
			if err != nil {
				w.editor.FocusInterface()
				slog.Error("Cannot check content references", "error", err)
				return
			}
			w.reviewDeletion(targets, tag, items)
		})
	}()
}

func (w *ContentWorkspace) reviewDeletion(targets []content_database.CachedContent, tag string, items []string) {
	title := w.Host.Messages.Label("editor.content.deleteContent", "Delete content")
	var shared []string
	if tag != "" {
		title = fmt.Sprintf("Delete content tagged %q", tag)
		if m := w.Host.Messages; m != nil {
			title = m.Format("editor.content.deleteTagged", localization.Args{"tag": tag})
		}
		for _, cc := range targets {
			if len(cc.Config.Tags) > 1 {
				other := klib.SlicesRemoveElement(cc.Config.Tags.ToSlice(), tag)
				shared = append(shared, cc.Path+" · "+strings.Join(other, ", "))
			}
		}
	}
	desc := fmt.Sprintf("Permanently delete %d source files and their Content identities? This cannot be undone.", len(targets))
	if len(targets) == 1 {
		desc = fmt.Sprintf("Permanently delete %s and its Content identity? This cannot be undone.", targets[0].Path)
		if m := w.Host.Messages; m != nil {
			desc = m.Format("editor.content.deleteOne", localization.Args{"file": targets[0].Path})
		}
	} else if m := w.Host.Messages; m != nil {
		desc = m.Format("editor.content.deleteMany", localization.Args{"count": len(targets)})
	}
	remove := func() { w.deleteSources(targets, tag) }
	w.confirmDeletion(title, desc, items, func() {
		if len(shared) > 0 {
			w.confirmDeletion(w.Host.Messages.Label("editor.content.contentWithAdditionalTags", "Content with additional tags"), w.Host.Messages.Label("editor.content.theseFilesAlsoHaveOtherTagsDeleteAll", "These files also have other tags. Delete all files in this batch?"), shared, remove)
			return
		}
		remove()
	})
}

func deletionWarnings(m *localization.Messages, targets []content_database.CachedContent, find func(string) ([]project.ContentReference, error)) ([]string, error) {
	var items, preview []string
	for _, cc := range targets {
		refs, err := find(cc.Id())
		if err != nil {
			return nil, fmt.Errorf("%s: %w", cc.Path, err)
		}
		if len(refs) > 0 {
			warning := fmt.Sprintf("%s · referenced by %d sources", cc.Path, len(refs))
			if m != nil {
				warning = m.Plural("editor.content.sourceReferences", len(refs), localization.Args{"file": cc.Path})
			}
			items = append(items, warning)
		} else if len(targets) > 1 && len(preview) < 3 {
			preview = append(preview, cc.Path)
		}
	}
	// Keep every reference warning above the unreferenced file preview.
	items = append(items, preview...)
	if more := len(targets) - len(items); len(targets) > 1 && more > 0 {
		tail := fmt.Sprintf("… and %d more", more)
		if m != nil {
			tail = m.Format("editor.content.moreFiles", localization.Args{"count": more})
		}
		items = append(items, tail)
	}
	return items, nil
}

func (w *ContentWorkspace) confirmDeletion(title, description string, items []string, confirm func()) {
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title: title, Description: description, Items: items,
		ConfirmText: w.Host.Messages.Label("editor.content.delete", "Delete"), CancelText: w.Host.Messages.Label("editor.cancel", "Cancel"),
		OnConfirm: confirm, OnCancel: w.editor.FocusInterface,
	})
	if err != nil {
		w.editor.FocusInterface()
		slog.Error("Cannot show deletion confirmation", "error", err)
	}
}

func (w *ContentWorkspace) removeContentView(ids []string) {
	if len(w.selectedContent) > 0 {
		w.clearSelection()
	}
	defer tracing.NewRegion("ContentWorkspace.removeContentView").End()
	RemoveContentEntries(w.Doc.GetElementsByGroup("entry"), ids, w.Doc.RemoveElementWithoutApplyStyles)
	w.refreshFilters()
	w.runFilter()
}

// RemoveContentEntries removes matching asset and submesh rows in either
// browser. An asset awaiting reimport may have no rows in the Stage panel.
func RemoveContentEntries(entries []*document.Element, ids []string, remove func(*document.Element)) {
	targets := klib.NewSet[string]()
	for _, id := range ids {
		if id != "" {
			targets.Add(id)
		}
	}
	// Both the asset and its submeshes carry the same content ID. The group
	// is a live slice that shrinks in place on removal, so visit it backwards.
	for _, entry := range slices.Backward(entries) {
		if targets.Contains(entry.Attribute("data-content-id")) {
			remove(entry)
		}
	}
}

func (w *ContentWorkspace) deleteSources(targets []content_database.CachedContent, tag string) {
	defer w.editor.FocusInterface()
	var removed []string
	for _, cc := range targets {
		id := cc.Id()
		current, err := w.cache.Read(id)
		if err == nil && current.Path != cc.Path {
			err = errors.New("source moved since confirmation")
		}
		if err == nil && tag != "" && !current.Config.Tags.Contains(tag) {
			err = errors.New("source no longer has the selected tag")
		}
		if err == nil {
			err = content_database.Delete(id, w.pfs, w.cache)
		}
		if err != nil {
			slog.Error("Failed to delete content", "path", cc.Path, "id", id, "error", err)
			continue
		}
		removed = append(removed, id)
		w.editor.ContentPreviewer().DeletePreviewImage(id)
	}
	if len(removed) > 0 {
		w.editor.Events().OnContentRemoved.Execute(removed)
		w.tooltip.Hide()
	}
	if len(removed) != len(targets) {
		slog.Warn("Content deletion incomplete. See errors for failed files.", "deleted", len(removed), "failed", len(targets)-len(removed))
	} else {
		slog.Info("Deleted content", "deleted", len(removed))
	}
}

// SourcePathActions copies the original project source, including for submeshes.
func SourcePathActions(ed editor_workspace.WorkspaceEditorInterface, cc content_database.CachedContent) []context_menu.ContextMenuOption {
	if cc.Path == "" {
		return nil
	}
	return []context_menu.ContextMenuOption{
		{Label: ed.Host().Messages.Label("editor.content.copyRelativePath", "Copy relative path"), Call: func() {
			ed.Host().Window.CopyToClipboard(filepath.ToSlash(cc.Path))
		}},
		{Label: ed.Host().Messages.Label("editor.content.copyAbsolutePath", "Copy absolute path"), Call: func() {
			path, err := filepath.Abs(ed.ProjectFileSystem().FullPath(cc.Path))
			if err != nil {
				slog.Error("Cannot resolve source path", "error", err)
				return
			}
			ed.Host().Window.CopyToClipboard(path)
		}},
	}
}

// workspaceAction routes explicit open requests to the asset's own editor.
// Stage, UI Studio and VFX switch workspaces in their event handlers.
func workspaceAction(ed editor_workspace.WorkspaceEditorInterface, cc content_database.CachedContent) (context_menu.ContextMenuOption, bool) {
	id := cc.Id()
	var action context_menu.ContextMenuOption
	switch cc.Config.Type {
	case content_database.Material{}.TypeName(), content_database.Animation{}.TypeName(), content_database.Motion{}.TypeName():
		workspace := strings.ToLower(cc.Config.Type)
		view, enabled := ed.Workspace(workspace)
		opener, ok := view.(interface{ OpenAsset(string) })
		if !enabled || !ok {
			return action, false
		}
		action.Label = "Open in " + view.DisplayName() + " Workspace"
		if m := ed.Host().Messages; m != nil {
			action.Label = m.Format("editor.content.openWorkspace", localization.Args{"workspace": common_workspace.WorkspaceLabel(m, workspace, view.DisplayName())})
		}
		action.Call = func() {
			if err := ed.SelectWorkspace(workspace); err != nil {
				slog.Warn("Asset workspace unavailable", "workspace", workspace, "error", err)
				return
			}
			opener.OpenAsset(id)
		}
	case content_database.Effect{}.TypeName():
		action.Label = ed.Host().Messages.Label("editor.content.openInVfxWorkspace", "Open in VFX Workspace")
		action.Call = func() { ed.Events().OnRequestOpenEffect.Execute(id) }
		return action, !ed.Events().OnRequestOpenEffect.IsEmpty()
	case content_database.Stage{}.TypeName():
		action.Label = ed.Host().Messages.Label("editor.content.openInStageWorkspace", "Open in Stage Workspace")
		action.Call = func() { ed.Events().OnRequestOpenStage.Execute(id) }
		return action, !ed.Events().OnRequestOpenStage.IsEmpty()
	case content_database.Kui{}.TypeName():
		action.Label = ed.Host().Messages.Label("editor.content.openInUiStudio", "Open in UI Studio")
		action.Call = func() { ed.Events().OnRequestOpenUI.Execute(id) }
		return action, !ed.Events().OnRequestOpenUI.IsEmpty()
	default:
		return action, false
	}
	return action, true
}

// AssetActions keeps the Content and Stage browsers in sync. A submesh
// has its own reference but shares its source file with the parent asset.
func AssetActions(ed editor_workspace.WorkspaceEditorInterface, id, key string) []context_menu.ContextMenuOption {
	ref := id
	if key != "" {
		ref = kaiju_mesh.MeshRefString(id, key)
	}
	options := []context_menu.ContextMenuOption{
		{Label: ed.Host().Messages.Label("editor.content.copyIdToClipboard", "Copy ID to clipboard"), Call: func() { ed.Host().Window.CopyToClipboard(ref) }},
		{Label: ed.Host().Messages.Label("editor.content.findReferences", "Find references"), Call: func() { ed.ShowReferences(ref) }},
	}
	if cc, err := ed.Cache().Read(id); err == nil {
		if key == "" && !cc.Missing && !cc.Virtual {
			if action, ok := workspaceAction(ed, cc); ok {
				options = append([]context_menu.ContextMenuOption{action}, options...)
			}
		}
		options = append(options, SourcePathActions(ed, cc)...)
	}
	return options
}

func (w *ContentWorkspace) referenceActions(e *document.Element) []context_menu.ContextMenuOption {
	return AssetActions(w.editor, w.contentEntryId(e), e.Attribute("data-mesh-key"))
}

func (w *ContentWorkspace) rightClickContent(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.rightClickContent").End()
	w.tooltip.Hide()
	id := w.contentEntryId(e)
	options := w.referenceActions(e)
	cc, err := w.cache.Read(id)
	if err == nil && cc.IsTerrain() {
		if cc.Missing {
			options = append(options, context_menu.ContextMenuOption{Label: w.Host.Messages.Label("editor.content.relinkMissingFile", "Relink missing file..."), Call: func() { w.relink(cc) }})
		} else {
			options = append([]context_menu.ContextMenuOption{
				w.terrainAction(id),
				{Label: w.Host.Messages.Label("editor.content.moveToFolder", "Move to Folder..."), Call: func() { w.chooseTerrainFolder(cc) }},
			}, options...)
			options = append(options, context_menu.ContextMenuOption{Label: w.Host.Messages.Label("editor.content.openFileInExplorer", "Open file in explorer"), Call: func() { w.openInExplorer(cc) }})
		}
		w.showContentMenu(options)
		return
	}
	options = append(options, []context_menu.ContextMenuOption{
		{
			Label: w.Host.Messages.Label("editor.content.createTableOfContents", "Create table of contents"),
			Call:  w.requestCreateTableOfContents,
		},
		{
			Label: w.Host.Messages.Label("editor.content.changeGuid", "Change GUID"),
			Call:  func() { w.requestChangeGuid(id) },
		},
	}...)
	if err == nil {
		if !cc.Missing && cc.Config.Type == (content_database.RVT{}).TypeName() {
			options = append([]context_menu.ContextMenuOption{w.rvtAction(id)}, options...)
		}
		options = append(options, w.packageActions(e)...)
		if cc.IsTexture() && !cc.Missing {
			options = append(options, context_menu.ContextMenuOption{Label: w.Host.Messages.Label("editor.content.editTextureCompression", "Edit Texture Compression..."), Call: func() { w.showCompression(cc.Id(), cc.Id()) }})
		}
		if !cc.Virtual {
			options = append(options, context_menu.ContextMenuOption{Label: w.Host.Messages.Label("editor.content.exposeToGo", "Expose to Go..."), Call: func() { w.exportContent(cc) }})
			if !cc.Missing && cc.Config.Mesh != nil && (strings.EqualFold(filepath.Ext(cc.Path), ".glb") || strings.EqualFold(filepath.Ext(cc.Path), ".gltf")) {
				options = append(options, context_menu.ContextMenuOption{Label: w.Host.Messages.Label("editor.content.reviewBlenderReimport", "Review Blender reimport..."), Call: func() { w.chooseModelExport(cc) }})
			}
			if cc.CanSetTextureFilter() {
				options = append(options, context_menu.ContextMenuOption{Label: w.Host.Messages.Label("editor.content.editSpriteNineSlice", "Edit Sprite & Nine-Slice..."), Call: func() { w.openSpriteEditorFor(cc, "") }})
			}
			if cc.Missing {
				options = append(options, context_menu.ContextMenuOption{Label: w.Host.Messages.Label("editor.content.relinkMissingFile", "Relink missing file..."), Call: func() { w.relink(cc) }})
			}
		}
		isEditableText := cc.Config.Type == (content_database.Html{}).TypeName() ||
			cc.Config.Type == (content_database.SVG{}).TypeName() ||
			cc.Config.Type == (content_database.Kui{}).TypeName() ||
			cc.Config.Type == (content_database.Css{}).TypeName()
		if cc.Config.Type == (content_database.TableOfContents{}).TypeName() {
			options = append(options, context_menu.ContextMenuOption{
				Label: w.Host.Messages.Label("editor.content.addToTableOfContents", "Add to table of contents"),
				Call: func() {
					if w.checkNoDuplicateNamesForTableOfContents() {
						w.addSelectedToTableOfContents(id)
					}
				},
			}, context_menu.ContextMenuOption{
				Label: w.Host.Messages.Label("editor.content.view", "View"),
				Call:  func() { w.showTableOfContents(id) },
			})
		}
		if isEditableText {
			options = append(options, context_menu.ContextMenuOption{
				Label: w.Host.Messages.Label("editor.content.openInEditor", "Open in editor"),
				Call: func() {
					w.openInEditor(cc)
				},
			})
		}
		options = append(options, context_menu.ContextMenuOption{
			Label: w.Host.Messages.Label("editor.content.openFileInExplorer", "Open file in explorer"),
			Call: func() {
				w.openInExplorer(cc)
			},
		})
	}

	w.showContentMenu(options)
}

func (w *ContentWorkspace) showContentMenu(options []context_menu.ContextMenuOption) {
	w.editor.BlurInterface()
	if _, err := context_menu.Show(w.Host, options, w.Host.Window.Cursor.ScreenPosition(), w.editor.FocusInterface); err != nil {
		slog.Error("failed to show content menu", "error", err)
	}
}

func (w *ContentWorkspace) rvtAction(id string) context_menu.ContextMenuOption {
	return context_menu.ContextMenuOption{Label: w.Host.Messages.Label("editor.content.editRvt", "Edit RVT"), Call: func() { w.editRVT(id, "") }}
}

func (w *ContentWorkspace) clickClearSelection(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.clickClearSelection").End()
	w.clearSelection()
}

// ExpandSubmeshes builds a model's children on first use. Both shelves keep
// collapsed models cheap, even when an asset contains thousands of parts.
func ExpandSubmeshes(ed editor_workspace.WorkspaceEditorInterface, doc *document.Document, template, parent *document.Element,
	setup func(*document.Element, *content_database.CachedContent, content_database.MeshSubmeshConfig)) {
	if parent.Attribute("data-loaded") == "true" {
		return
	}
	cc, err := ed.Cache().Read(parent.Attribute("data-content-id"))
	if err != nil || cc.Missing {
		return
	}
	parts := contentWorkspaceMeshSubmeshes(cc.Config.Mesh)
	if len(parts) == 0 {
		return
	}
	container := parent.Parent.Value()
	order := make(map[*document.Element]int, len(container.Children)+len(parts))
	for i, entry := range container.Children {
		order[entry] = i
	}
	refs := make([]string, len(parts))
	for i, child := range doc.DuplicateElementRepeatWithoutApplyStyles(template, len(parts)) {
		setup(child, &cc, parts[i])
		order[child] = order[parent]
		refs[i] = kaiju_mesh.MeshRefString(cc.Id(), parts[i].Key)
	}
	// A stable sort inserts the appended children just after their parent.
	doc.SortChildrenWithoutApply(container, func(a, b *document.Element) int { return order[a] - order[b] })
	parent.SetAttribute("data-loaded", "true")
	doc.ApplyStyles()
	ed.ContentPreviewer().GeneratePreviews(refs)
}

func (w *ContentWorkspace) toggleMeshEntry(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.toggleMeshEntry").End()
	parent := e.Parent.Value()
	if parent == nil || parent.Attribute("data-mesh-key") != "" {
		return
	}
	expanded := parent.Attribute("data-expanded") == "true"
	if expanded {
		parent.SetAttribute("data-expanded", "false")
		e.InnerLabel().SetText("+")
	} else {
		if content_database.IsTextureType(parent.Attribute("data-type")) {
			ExpandSprites(w.editor, w.Doc, w.entryTemplate, parent, entryPreview(parent).UIPanel, w.setupSpriteChildEntry, w.setupAnimChildEntry)
		} else {
			ExpandSubmeshes(w.editor, w.Doc, w.entryTemplate, parent, w.setupSubmeshEntry)
		}
		parent.SetAttribute("data-expanded", "true")
		e.InnerLabel().SetText("-")
	}
	w.runFilter()
}

func (w *ContentWorkspace) contentEntryId(e *document.Element) string {
	if id := e.Attribute("data-content-id"); id != "" {
		return id
	}
	return e.Attribute("id")
}

func (w *ContentWorkspace) clickPlayAudio(*document.Element) {
	defer tracing.NewRegion("ContentWorkspace.clickClearSelection").End()
	w.audio.playAudioId(w.selectedIds()[0])
}

func (w *ContentWorkspace) changeAudioPosition(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.clickClearSelection").End()
	w.audio.setAudioPosition(e.UI.ToSlider().Value())
}

func (w *ContentWorkspace) clickOpenInEditor(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.clickOpenInEditor").End()
	for _, id := range w.selectedIds() {
		cc, err := w.cache.Read(id)
		if err != nil {
			slog.Error("failed to find the config to add tag to content", "id", id, "error", err)
			continue
		}
		w.openInEditor(cc)
	}
}

func (w *ContentWorkspace) changeSelectedTag(tag string, add bool) {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return
	}
	event := editor_events.TagEvent{Tag: tag}
	failed := false
	for _, id := range w.selectedIds() {
		changed, err := w.cache.SetTag(w.pfs, id, tag, add)
		if err != nil {
			slog.Error("saving content tags", "id", id, "error", err)
			failed = true
		} else if changed {
			event.AffectedContents = append(event.AffectedContents, id)
		}
	}
	if len(event.AffectedContents) > 0 {
		if add {
			w.editor.Events().OnTagAdded.Execute(event)
		} else {
			w.editor.Events().OnTagRemoved.Execute(event)
		}
	} else if !failed {
		w.showRightPanel()
	}
	if failed && len(w.selectedContent) > 0 {
		if add {
			w.showTagInput(nil)
			w.info.newTagInput.UI.ToInput().SetTextWithoutEvent(tag)
		}
		w.el("tagError").UI.Show()
		w.revealTagControl(w.el("tagError"))
	} else if add {
		for _, row := range w.info.tagList.Children[1:] {
			if row.Children[1].Attribute("data-tag") == tag {
				w.revealTagControl(row)
				break
			}
		}
	}
}

func (w *ContentWorkspace) selectedIds() []string {
	defer tracing.NewRegion("ContentWorkspace.selectedId").End()
	ids := make([]string, 0, len(w.selectedContent))
	for i := range w.selectedContent {
		ids = klib.AppendUnique(ids, w.contentEntryId(w.selectedContent[i]))
	}
	return ids
}

func contentWorkspaceMeshSubmeshes(cfg *content_database.MeshConfig) []content_database.MeshSubmeshConfig {
	if cfg == nil || len(cfg.Submeshes) <= 1 {
		return nil
	}
	out := make([]content_database.MeshSubmeshConfig, 0, len(cfg.Submeshes))
	for i := range cfg.Submeshes {
		if !cfg.Submeshes[i].Missing {
			out = append(out, cfg.Submeshes[i])
		}
	}
	if len(out) <= 1 {
		return nil
	}
	return out
}

func contentWorkspaceMeshConfigSubmesh(cfg *content_database.MeshConfig, key string) (content_database.MeshSubmeshConfig, bool) {
	if cfg == nil {
		return content_database.MeshSubmeshConfig{}, false
	}
	for i := range cfg.Submeshes {
		if cfg.Submeshes[i].Key == key {
			return cfg.Submeshes[i], true
		}
	}
	return content_database.MeshSubmeshConfig{}, false
}

func contentWorkspaceMeshName(name, key string) string {
	if strings.TrimSpace(name) != "" {
		parts := strings.Split(name, "/")
		return parts[len(parts)-1]
	}
	if strings.TrimSpace(key) != "" {
		return key
	}
	return "Mesh"
}

func contentWorkspaceSubmeshElementId(id, key string) string {
	replacer := strings.NewReplacer("#", "_", "=", "_", "&", "_", "?", "_", "/", "_", "\\", "_", ":", "_", " ", "_")
	return id + "__mesh__" + replacer.Replace(key)
}

func openContentEditor(contentEditor, path string) {
	defer tracing.NewRegion("Editor.openCodeEditor").End()
	dir := filepath.Dir(contentEditor)
	base := filepath.Base(contentEditor)
	fullArgs := strings.Split(base, " ")
	testExePath := filepath.Join(dir, fullArgs[0])
	if _, err := os.Stat(testExePath); err == nil {
		fullArgs[0] = testExePath
	} else {
		fullArgs[0] = contentEditor
	}
	command := fullArgs[0]
	var args []string
	if len(fullArgs) > 1 {
		args = append(args, fullArgs[1:]...)
	}
	args = append(args, path)
	if runtime.GOOS == "windows" {
		if strings.HasPrefix(strings.ToLower(command), "shell:appsfolder") {
			args = slices.Insert(args, 0, "/C", "start", "", command)
			command = "cmd.exe"
		}
	}
	// goroutine
	go exec.Command(command, args...).Run()
}

func (w *ContentWorkspace) openInEditor(cc content_database.CachedContent) {
	ed := ""
	path, ok := w.contentSourcePath(cc)
	switch cc.Config.Type {
	case content_database.Material{}.TypeName():
		if studio, ok := w.editor.Workspace("material"); ok {
			if opener, ok := studio.(interface{ OpenMaterial(string) bool }); ok && opener.OpenMaterial(cc.Id()) {
				return
			}
		}
		fallthrough
	case content_database.RenderPass{}.TypeName(), content_database.ShaderPipeline{}.TypeName(),
		content_database.Shader{}.TypeName(), content_database.Html{}.TypeName(), content_database.Css{}.TypeName(),
		content_database.Kui{}.TypeName():
		ed = w.editor.Settings().CodeEditor
	case content_database.Mesh{}.TypeName():
		ed = w.editor.Settings().MeshEditor
	case content_database.Music{}.TypeName():
		fallthrough
	case content_database.Sound{}.TypeName():
		ed = w.editor.Settings().AudioEditor
	case content_database.Texture{}.TypeName():
		ed = w.editor.Settings().ImageEditor
	case content_database.SVG{}.TypeName():
		ed = w.editor.Settings().EffectiveSVGEditor()
	case content_database.Motion{}.TypeName(), content_database.Animation{}.TypeName(),
		content_database.Effect{}.TypeName(), content_database.Stage{}.TypeName():
		if action, ok := workspaceAction(w.editor, cc); ok {
			action.Call()
		} else {
			slog.Warn("Asset workspace unavailable", "type", cc.Config.Type)
		}
		return
	case content_database.RVT{}.TypeName():
		w.editRVT(cc.Id(), "")
		return
	case content_database.Terrain{}.TypeName():
		w.openTerrain(cc.Id())
		return
	case content_database.TableOfContents{}.TypeName():
		w.showTableOfContents(cc.Id())
		return
	case content_database.Spv{}.TypeName():
	case content_database.Template{}.TypeName():
	}
	if !ok {
		slog.Warn("could not find the source file path for the selected content")
	} else if ed == "" {
		slog.Warn("currently there isn't an editor that can open the content", "type", cc.Config.Type)
	} else {
		openContentEditor(ed, path)
	}
}

func (w *ContentWorkspace) openInExplorer(cc content_database.CachedContent) {
	RevealSource(w.editor, cc)
}

func RevealSource(ed editor_workspace.WorkspaceEditorInterface, cc content_database.CachedContent) {
	fs := ed.ProjectFileSystem()
	if !fs.FileExists(cc.Path) {
		slog.Warn("could not find the source file path for the selected content")
		return
	}
	if err := filesystem.OpenFileBrowserToItem(fs.FullPath(cc.Path)); err != nil {
		slog.Error("failed to open explorer for the selected content", "path", cc.Path, "error", err)
	}
}

func (w *ContentWorkspace) contentSourcePath(cc content_database.CachedContent) (string, bool) {
	if w.pfs.FileExists(cc.Path) {
		return w.pfs.FullPath(cc.Path), true
	}
	return "", false
}

func (w *ContentWorkspace) handleTagsChanged(editor_events.TagEvent) {
	w.refreshFilters()
	w.applyFilters()
	w.showRightPanel()
}

func (w *ContentWorkspace) requestChangeGuid(id string) {
	defer tracing.NewRegion("ContentWorkspace.requestChangeGuid").End()
	cc, err := w.cache.Read(id)
	if err != nil {
		slog.Error("requestChangeGuid failed, could not read id in cache", "id", id, "error", err)
		return
	}
	ext := filepath.Ext(id)
	description := fmt.Sprintf("Change the ID for %s", cc.Config.Name)
	if ext != "" {
		description += fmt.Sprintf(" (extension %s will be preserved)", ext)
		if m := w.Host.Messages; m != nil {
			description = m.Format("editor.content.changeIdKeepExtension", localization.Args{"name": cc.Config.Name, "ext": ext})
		}
	} else if m := w.Host.Messages; m != nil {
		description = m.Format("editor.content.changeId", localization.Args{"name": cc.Config.Name})
	}
	w.editor.BlurInterface()
	_, err = input_prompt.Show(w.Host, input_prompt.Config{
		Title:       w.Host.Messages.Label("editor.content.changeGuid", "Change GUID"),
		Description: description,
		Placeholder: w.Host.Messages.Label("editor.content.newId", "New ID"),
		Value:       strings.TrimSuffix(id, ext),
		ConfirmText: w.Host.Messages.Label("editor.content.change", "Change"),
		CancelText:  w.Host.Messages.Label("editor.cancel", "Cancel"),
		OnCancel:    w.editor.FocusInterface,
		OnConfirm: func(s string) {
			change, err := w.editor.Project().ChangeContentGuidChecked(id, s, func(c project.ContentGuidChange) error {
				return editor_workspace.CheckContentGuidChange(w.editor, c)
			})
			if err != nil {
				slog.Error("could not change content ID", "id", id, "error", err)
				if _, showErr := confirm_prompt.Show(w.Host, confirm_prompt.Config{
					Title:       w.Host.Messages.Label("editor.content.couldNotChangeGuid", "Could not change GUID"),
					Description: contentDiagnostic(w.Host.Messages, err, w.Host.Messages.Label("editor.content.diagnostic.idFailure", "Check the target ID, file permissions and editor log.")),
					CancelText:  w.Host.Messages.Label("editor.close", "Close"),
					OnCancel:    w.editor.FocusInterface,
				}); showErr == nil {
					return
				}
			} else if change.From != change.To {
				w.editor.Events().OnContentGuidChanged.Execute(change)
			}
			w.editor.FocusInterface()
		},
	})
	if err != nil {
		slog.Error("failed to show GUID prompt", "error", err)
		w.Host.RunNextFrame(w.editor.FocusInterface)
	}
}

func (w *ContentWorkspace) CheckContentGuidChange(c project.ContentGuidChange) error {
	if _, exists := w.Doc.GetElementById(c.To); exists {
		return content_database.DuplicateIdError{Id: c.To}
	}
	return nil
}

func (w *ContentWorkspace) ContentGuidChanged(c project.ContentGuidChange) {
	w.tooltip.Hide()
	w.contentLoader.Remap(w.Doc, c.From, c.To)
	w.refreshPackaging()
	if w.audio.lastId == c.From {
		w.audio.lastId = c.To
	}
	if w.query != "" {
		w.runFilter()
	}
	w.showRightPanel()
}

func (w *ContentWorkspace) rightClickTag(e *document.Element) {
	defer tracing.NewRegion("ContentWorkspace.rightClickTag").End()
	tag := e.Attribute("data-tag")
	if tag == "" {
		return
	}
	w.editor.BlurInterface()
	label := fmt.Sprintf("Delete all content with tag '%s'", tag)
	if m := w.Host.Messages; m != nil {
		label = m.Format("editor.content.deleteTaggedAll", localization.Args{"tag": tag})
	}
	options := []context_menu.ContextMenuOption{
		{
			Label:       label,
			Destructive: true,
			Call:        func() { w.deleteAllContentWithTag(tag) },
		},
	}
	context_menu.Show(w.Host, options, w.Host.Window.Cursor.ScreenPosition(), w.editor.FocusInterface)
}

func (w *ContentWorkspace) deleteAllContentWithTag(tag string) {
	defer tracing.NewRegion("ContentWorkspace.deleteAllContentWithTag").End()
	var ids []string
	for _, cc := range w.cache.TagFilter([]string{tag}) {
		if !cc.Virtual && cc.Config.Tags.Contains(tag) {
			ids = append(ids, cc.Id())
		}
	}
	w.requestDelete(ids, tag)
}
