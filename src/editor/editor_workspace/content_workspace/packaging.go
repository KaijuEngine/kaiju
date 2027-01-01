package content_workspace

import (
	"log/slog"
	"slices"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine/ui/markup/document"
)

func (w *ContentWorkspace) refreshPackaging() {
	review, err := project.ReviewAlwaysPackage(w.pfs, w.cache, w.editor.Project().Settings.KeepAssets)
	if err != nil {
		slog.Error("reading packaging rules", "error", err)
		return
	}
	w.packaging = review
	for _, entry := range w.contentList.Children {
		if entry != w.entryTemplate && entry.Attribute("data-parent-id") == "" {
			w.packageIndicator(entry)
		}
	}
}

func (w *ContentWorkspace) packageIndicator(entry *document.Element) {
	row := w.packaging.Assets[w.contentEntryId(entry)]
	reason := ""
	if row != nil {
		reason = editor_workspace.LocalizedPackageReasons(row, w.Host.Messages)
	}
	entry.SetAttribute("data-packaging", reason)
	entry.Children[6].UI.SetVisibility(row != nil)
}

// The context click applies to the selection only when it is part of it.
// Submeshes and embedded variants are packaged through their source file.
func (w *ContentWorkspace) packageActions(entry *document.Element) []context_menu.ContextMenuOption {
	ids := []string{w.contentEntryId(entry)}
	if slices.Contains(w.selectedContent, entry) {
		ids = w.selectedIds()
	}
	var sources []string
	sourceOnly := entry.Attribute("data-parent-id") != ""
	anySet, anyClear := false, false
	for _, id := range ids {
		cc, err := w.cache.Read(id)
		if err != nil || cc.IsTerrain() {
			continue
		}
		if cc.Virtual {
			sourceOnly = true
			cc, err = w.cache.Read(cc.Config.LinkedId)
			if err != nil {
				continue
			}
		}
		sources = append(sources, cc.Id())
		anySet = anySet || cc.Config.AlwaysPackage
		anyClear = anyClear || !cc.Config.AlwaysPackage
	}
	var options []context_menu.ContextMenuOption
	add := func(label string, enabled bool) {
		options = append(options, context_menu.ContextMenuOption{Label: label, Call: func() {
			if err := w.cache.SetAlwaysPackage(w.pfs, sources, enabled); err != nil {
				slog.Error("changing Always package", "error", err)
			}
			w.refreshPackaging()
		}})
	}
	if anyClear {
		label := w.Host.Messages.Label("editor.content.alwaysPackage", "Always package")
		if sourceOnly {
			label = w.Host.Messages.Label("editor.content.alwaysPackageSourceFile", "Always package source file")
		}
		add(label, true)
	}
	if anySet {
		add(w.Host.Messages.Label("editor.content.removeIndividualPackageRule", "Remove individual package rule"), false)
	}
	return options
}

// OpenPackageFolder opens the exact ancestor responsible for a rule.
func (w *ContentWorkspace) OpenPackageFolder(dir string) {
	w.useFolder(dir)
	w.folderSettings(nil)
}
