/******************************************************************************/
/* content_workspace_filters.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_workspace

import (
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/klib"
	"kaijuengine.com/localization"
	"kaijuengine.com/platform/profiler/tracing"
)

func ShouldShowContent(query, id string, typeFilters, tagFilters map[string]struct{}, cdb *content_database.Cache) bool {
	defer tracing.NewRegion("content_workspace.ShouldShowContent").End()
	cc, err := cdb.Read(id)
	return err == nil && matchesContent(&cc, query, typeFilters, tagFilters)
}

// Match any included type and any included tag, then narrow by the search query.
func matchesContent(cc *content_database.CachedContent, query string, types, tags klib.Set[string]) bool {
	return (len(types) == 0 || types.Contains(cc.Config.Type)) &&
		(len(tags) == 0 || filterThroughTags(cc, tags)) &&
		(query == "" || runQueryOnContent(cc, query))
}

func ShouldHideContent(id string, typeFilters, tagFilters map[string]struct{}, cdb *content_database.Cache) bool {
	defer tracing.NewRegion("content_workspace.ShouldHideContent").End()
	cc, err := cdb.Read(id)
	return err == nil && excludesContent(&cc, typeFilters, tagFilters)
}

func excludesContent(cc *content_database.CachedContent, types, tags klib.Set[string]) bool {
	return types.Contains(cc.Config.Type) || filterThroughTags(cc, tags)
}

func filterThroughTags(cc *content_database.CachedContent, tagFilters klib.Set[string]) bool {
	defer tracing.NewRegion("content_workspace.filterThroughTags").End()
	for tag := range tagFilters {
		if cc.HasTag(tag) {
			return true
		}
	}
	return false
}

func runQueryOnContent(cc *content_database.CachedContent, query string) bool {
	defer tracing.NewRegion("content_workspace.runQueryOnContent").End()
	for _, token := range strings.Fields(strings.ToLower(query)) {
		k, v, ok := strings.Cut(token, ":")
		if ok {
			switch k {
			case "type":
				if !cc.MatchesType(v) {
					return false
				}
				continue
			case "tag":
				if !cc.HasTag(v) {
					return false
				}
				continue
			case "missing":
				if cc.Missing != (v == "true") {
					return false
				}
				continue
			case "folder":
				if !strings.Contains(strings.ToLower(cc.Path), v+"/") {
					return false
				}
				continue
			}
		}
		if !strings.Contains(strings.ToLower(cc.Path+" "+cc.Config.Name), token) {
			return false
		}
	}
	return true
}

func (w *ContentWorkspace) resetFilters(*document.Element) {
	w.query = ""
	w.el("contentSearch").UI.ToInput().SetTextWithoutEvent("")
	clear(w.tagFilters)
	clear(w.tagFiltersDisable)
	for _, row := range w.tagFilterList.Children[1:] {
		w.Doc.SetElementClassesWithoutApply(row, "row")
	}
	w.allTypes(nil)
}

func (w *ContentWorkspace) allTypes(*document.Element) {
	clear(w.typeFilters)
	clear(w.typeFiltersDisable)
	for _, row := range w.Doc.GetElementsByGroup("type") {
		w.Doc.SetElementClassesWithoutApply(row, "row")
	}
	w.runFilter()
}

func (w *ContentWorkspace) toggleTagSearch(*document.Element) {
	w.showTagSearch = !w.showTagSearch
	e := w.el("tagSearch")
	e.UI.SetVisibility(w.showTagSearch)
	if w.showTagSearch {
		e.UI.ToInput().Focus()
	} else {
		e.UI.ToInput().SetTextWithoutEvent("")
		w.filterTagRows()
	}
}

func (w *ContentWorkspace) filterTagRows() {
	q := strings.ToLower(w.el("tagSearch").UI.ToInput().Text())
	for _, row := range w.tagFilterList.Children[1:] {
		row.UI.SetVisibility(strings.Contains(strings.ToLower(row.Attribute("data-tag")), q))
	}
}

// Counts describe the current folder (including descendants), independent
// of search and filter state. Inherited tags count only once per asset.
func (w *ContentWorkspace) refreshFilters() {
	types, tags := map[string]int{}, map[string]int{}
	previous := w.pageData.Tags
	w.pageData.Tags = make(map[string]int)
	prefix := w.cache.Destination() + "/"
	total := 0
	for _, cc := range w.cache.List() {
		inFolder := strings.HasPrefix(cc.Path, prefix)
		if inFolder {
			types[cc.Config.Type]++
			total++
		}
		for tag := range cc.Config.Tags {
			w.pageData.Tags[tag]++
			if inFolder {
				tags[tag]++
			}
		}
		for tag := range cc.Defaults.Tags {
			if cc.Config.Tags.Contains(tag) {
				continue
			}
			w.pageData.Tags[tag]++
			if inFolder {
				tags[tag]++
			}
		}
	}
	for tag := range previous {
		if w.pageData.Tags[tag] == 0 {
			w.editor.Events().OnTagNoLongerInUse.Execute(tag)
		}
	}
	for tag := range w.pageData.Tags {
		if previous[tag] == 0 {
			w.editor.Events().OnNewTagAdded.Execute(tag)
		}
	}
	w.el("allTypes").Children[2].InnerLabel().SetText(fmt.Sprint(total))
	for _, e := range w.Doc.GetElementsByGroup("type") {
		name := e.Attribute("data-type")
		e.Children[0].InnerLabel().SetText(TypeIcon(name))
		e.Children[1].InnerLabel().SetText(CategoryCaption(w.Host.Messages, name))
		e.Children[2].InnerLabel().SetText(fmt.Sprint(types[name]))
		e.UI.SetVisibility(types[name] > 0)
		if types[name] == 0 {
			w.Doc.SetElementClassesWithoutApply(e, "row")
		}
	}
	for _, filters := range []klib.Set[string]{w.typeFilters, w.typeFiltersDisable} {
		for name := range filters {
			if types[name] == 0 {
				delete(filters, name)
			}
		}
	}
	for _, filters := range []klib.Set[string]{w.tagFilters, w.tagFiltersDisable} {
		for name := range filters {
			if tags[name] == 0 {
				delete(filters, name)
			}
		}
	}
	names := make([]string, 0, len(tags))
	for tag := range tags {
		names = append(names, tag)
	}
	slices.Sort(names)
	for i, e := range w.rows(w.tagFilterTemplate, len(names)) {
		name := names[i]
		e.SetAttribute("data-tag", name)
		e.Children[1].InnerLabel().SetText(name)
		e.Children[2].InnerLabel().SetText(fmt.Sprint(tags[name]))
		w.setActive(e, "row", "selected", w.tagFilters.Contains(name))
		if w.tagFiltersDisable.Contains(name) {
			w.Doc.SetElementClassesWithoutApply(e, "row", "inverted")
		}
	}
	w.filterTagRows()
}

func (w *ContentWorkspace) runFilter() {
	w.contentList.UIPanel.ResetScroll()
	w.applyFilters()
}

func (w *ContentWorkspace) applyFilters() {
	w.setActive(w.el("allTypes"), "row", "selected", len(w.typeFilters)+len(w.typeFiltersDisable) == 0)
	w.filterEntries()
	w.Doc.ApplyStyles()
}

func (w *ContentWorkspace) filterEntries() {
	w.contentLoader.InvalidateTiles()
	prefix := w.cache.Destination() + "/"
	count, total := 0, 0
	changed := false
	for _, e := range w.contentList.Children {
		if e == w.entryTemplate {
			continue
		}
		id := w.contentEntryId(e)
		cc, err := w.cache.Read(id)
		visible := err == nil && strings.HasPrefix(cc.Path, prefix)
		child := e.Attribute("data-parent-id") != ""
		if visible && !child {
			total++
		}
		if visible {
			visible = !excludesContent(&cc, w.typeFiltersDisable, w.tagFiltersDisable) && matchesContent(&cc, w.query, w.typeFilters, w.tagFilters)
		}
		if child && visible {
			parent, ok := w.Doc.GetElementById(id)
			visible = ok && parent.Attribute("data-expanded") == "true"
		}
		if visible && !child {
			count++
		}
		if !visible && slices.Contains(w.selectedContent, e) {
			w.removeSelected(e)
			changed = true
		}
		e.UI.SetVisibility(visible)
		w.setMeshExpandVisible(e, visible && e.Attribute("data-has-submeshes") == "true")
	}
	if changed {
		w.showRightPanel()
	}
	label := fmt.Sprintf("%d assets", count)
	if w.Host.Messages != nil {
		label = w.Host.Messages.Plural("editor.assets", count, nil)
	} else if count == 1 {
		label = "1 asset"
	}
	w.el("assetCount").InnerLabel().SetText(label)
	w.el("empty").UI.SetVisibility(count == 0)
	w.el("viewBar").UI.SetVisibility(total > 0)
	w.el("addFiles").UI.SetVisibility(total > 0)
	w.el("emptyImport").UI.SetVisibility(total == 0)
	w.el("resetFilters").UI.SetVisibility(total > 0)
	if total == 0 {
		w.el("emptyTitle").InnerLabel().SetText(w.Host.Messages.Label("editor.emptyFolder", "This folder is empty"))
		folder := w.cache.Destination()
		hint := "Add files here or save them in " + folder + "."
		if m := w.Host.Messages; m != nil {
			hint = m.Format("editor.content.addFilesAt", localization.Args{"folder": folder})
		}
		w.el("emptyHint").InnerLabel().SetText(hint)
	} else if count == 0 {
		w.el("emptyTitle").InnerLabel().SetText(w.Host.Messages.Label("editor.noMatch", "No matching assets"))
		w.el("emptyHint").InnerLabel().SetText(w.Host.Messages.Label("editor.content.tryADifferentSearchOrClearTheFilters", "Try a different search or clear the filters."))
	}
	w.Host.RunOnMainThread(w.Doc.Clean)
}
