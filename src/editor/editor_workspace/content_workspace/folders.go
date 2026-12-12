package content_workspace

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"

	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/editor_overlay/input_prompt"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
)

func (w *ContentWorkspace) useFolder(path string) {
	if err := w.cache.SetFolder(path); err != nil {
		slog.Warn("choose a folder under Content", "error", err)
		return
	}
	w.clearSelection()
	w.refreshFolders()
	w.refreshFilters()
	w.resetFilters(nil)
}

func (w *ContentWorkspace) chooseFolder(*document.Element) {
	w.editor.BlurInterface()
	file_browser.Show(w.Host, file_browser.Config{Title: "Choose a Content folder", StartingPath: w.pfs.FullPath(w.cache.Destination()), OnlyFolders: true,
		OnCancel: w.editor.FocusInterface, OnConfirm: func(paths []string) {
			w.editor.FocusInterface()
			if len(paths) > 0 {
				w.useFolder(w.pfs.NormalizePath(paths[0]))
			}
		}})
}
func (w *ContentWorkspace) selectFolder(e *document.Element) {
	w.useFolder(e.Attribute("data-path"))
}

// Only read the directories on the expanded path. Empty folders must remain
// navigable even when they have no records in the asset cache.
func (w *ContentWorkspace) refreshFolders() {
	dest := w.cache.Destination()
	parts := strings.Split(dest, "/")
	crumbs := w.rows(w.el("crumbTemplate"), len(parts))
	for i, part := range parts {
		c := crumbs[i]
		c.SetAttribute("data-path", strings.Join(parts[:i+1], "/"))
		c.Children[0].InnerLabel().SetText(part)
		c.Children[1].UI.SetVisibility(i < len(parts)-1)
		w.setActive(c, "crumb", "current", i == len(parts)-1)
	}
	paths := []string{"Content"}
	var expand func(string)
	expand = func(dir string) {
		entries, err := w.pfs.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			path := dir + "/" + entry.Name()
			paths = append(paths, path)
			if dest == path || strings.HasPrefix(dest, path+"/") {
				expand(path)
			}
		}
	}
	expand("Content")
	rows := w.rows(w.el("folderTemplate"), len(paths))
	for i, path := range paths {
		row := rows[i]
		row.SetAttribute("data-path", path)
		row.Children[1].InnerLabel().SetText(filepath.Base(path))
		icon := "\ue2c7"
		if path == dest || strings.HasPrefix(dest, path+"/") {
			icon = "\ue2c8"
		}
		row.Children[0].InnerLabel().SetText(icon)
		w.Doc.SetElementStylePropertyWithoutApply(row, "padding-left", fmt.Sprintf("%dpx", 10+min(5, strings.Count(path, "/"))*17))
		w.setActive(row, "row", "selected", path == dest)
	}
}

func (w *ContentWorkspace) prompt(title, description, value string, accept func(string) error) {
	w.editor.BlurInterface()
	_, err := input_prompt.Show(w.Host, input_prompt.Config{Title: title, Description: description, Value: value, ConfirmText: "Save", CancelText: "Cancel", OnCancel: w.editor.FocusInterface, OnConfirm: func(value string) {
		w.editor.FocusInterface()
		if err := accept(strings.TrimSpace(value)); err != nil {
			slog.Error(title, "error", err)
		}
	}})
	if err != nil {
		w.editor.FocusInterface()
		slog.Error(title, "error", err)
	}
}

func (w *ContentWorkspace) newFolder(*document.Element) {
	dir := w.cache.Destination()
	w.prompt("New folder", dir, "", func(name string) error {
		if !filepath.IsLocal(name) || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
			return fmt.Errorf("invalid folder name %q", name)
		}
		path := filepath.Join(dir, name)
		if err := w.pfs.Mkdir(path, 0755); err != nil {
			return err
		}
		w.useFolder(path)
		return nil
	})
}
func (w *ContentWorkspace) folderSettings(*document.Element) {
	dir := w.cache.Destination()
	m, err := db.ReadManifest(w.pfs, dir)
	if err != nil {
		slog.Error("reading Content folder", "error", err)
		return
	}
	tags := m.Defaults.Tags.ToSlice()
	slices.Sort(tags)
	filter := m.Defaults.Filter
	if filter == "" {
		filter = "Inherit"
	}
	w.prompt("Folder settings", "Choose Inherit, Linear or Nearest followed by comma-separated tags. Applies to subfolders.", strings.Join(append([]string{filter}, tags...), ", "), func(value string) error {
		fields := strings.Split(value, ",")
		defaults := db.FolderDefaults{Tags: klib.NewSet[string]()}
		switch strings.ToLower(strings.TrimSpace(fields[0])) {
		case "linear":
			defaults.Filter = "Linear"
		case "nearest":
			defaults.Filter = "Nearest"
		case "", "inherit":
		default:
			return fmt.Errorf("unknown texture filter %q", fields[0])
		}
		for _, tag := range fields[1:] {
			if tag = strings.TrimSpace(tag); tag != "" {
				defaults.Tags.Add(tag)
			}
		}
		fresh, err := db.ReadManifest(w.pfs, dir)
		if err != nil {
			return err
		}
		fresh.Defaults = defaults
		return db.WriteManifest(w.pfs, dir, fresh)
	})
}
func (w *ContentWorkspace) exportContent(cc db.CachedContent) {
	w.prompt("Expose to Go", "Enter an exported Go name, or clear it to remove the export.", cc.Config.Export, func(value string) error {
		return w.cache.Expose(w.pfs, cc.Id(), value)
	})
}

func (w *ContentWorkspace) refreshContent(ids []string) {
	if !w.pfs.FolderExists(w.cache.Destination()) {
		w.useFolder("Content")
	}
	w.refreshFolders()
	if len(ids) > 0 {
		w.removeContentView(ids)
		w.addContentBatch(ids)
	} else {
		w.refreshFilters()
		w.runFilter()
	}
}

func (w *ContentWorkspace) relink(cc db.CachedContent) {
	suggestions := w.cache.Suggest(w.pfs, cc.Id())
	value := ""
	if len(suggestions) > 0 {
		value = suggestions[0]
	}
	w.prompt("Relink missing content", "Enter a replacement path under Content. The source will keep the missing ID.", value, func(value string) error {
		target, err := w.cache.Resolve(value)
		if err != nil {
			return err
		}
		refs, err := w.editor.Project().FindReferences(target.Id())
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			return fmt.Errorf("replacement is already referenced")
		}
		return w.cache.Relink(w.pfs, cc.Id(), target.Id())
	})
}
