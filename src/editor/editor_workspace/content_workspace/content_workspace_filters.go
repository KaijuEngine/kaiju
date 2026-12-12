/******************************************************************************/
/* content_workspace_filters.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_workspace

import (
	"strings"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/klib"
	"kaijuengine.com/platform/profiler/tracing"
)

func ShouldShowContent(query, id string, typeFilters, tagFilters map[string]struct{}, cdb *content_database.Cache) bool {
	defer tracing.NewRegion("content_workspace.ShouldShowContent").End()
	cc, err := cdb.Read(id)
	if err != nil {
		return false
	}
	show := len(typeFilters) == 0 && len(tagFilters) == 0
	if !show && len(typeFilters) > 0 {
		_, hasType := typeFilters[cc.Config.Type]
		show = hasType
	}
	if !show || len(tagFilters) > 0 {
		show = filterThroughTags(&cc, tagFilters)
	}
	if show && query != "" {
		show = runQueryOnContent(&cc, query, tagFilters)
	}
	return show
}

func ShouldHideContent(id string, typeFilters, tagFilters map[string]struct{}, cdb *content_database.Cache) bool {
	defer tracing.NewRegion("content_workspace.ShouldHideContent").End()
	cc, err := cdb.Read(id)
	if err != nil {
		return false
	}
	_, hasType := typeFilters[cc.Config.Type]
	hide := hasType ||
		filterThroughTags(&cc, tagFilters)
	return hide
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

func runQueryOnContent(cc *content_database.CachedContent, query string, tagFilters klib.Set[string]) bool {
	defer tracing.NewRegion("content_workspace.runQueryOnContent").End()
	for _, token := range strings.Fields(strings.ToLower(query)) {
		k, v, ok := strings.Cut(token, ":")
		if ok {
			switch k {
			case "type":
				if !strings.EqualFold(v, cc.Config.Type) {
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
