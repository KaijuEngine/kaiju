/******************************************************************************/
/* content_database_category.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_database

import (
	"path/filepath"
	"strings"

	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/platform/profiler/tracing"
)

var (
	// ContentCategories is a list of categories that the file system currently
	// operates on. This is exported so that other parts of the editor can use
	// it for filtering or generating menus and options.
	ContentCategories = []ContentCategory{}

	// ImportableTypes is a list of content types that the file system currently
	// imports. This is exported so that other parts of the editor can use
	// it for filtering or generating menus and options.
	ImportableTypes = []string{}
)

// ContentCategory is the representation of a single category within the content
// system for the engine. Different categories are things like "texture",
// "mesh", "material", etc.
type ContentCategory interface {
	TypeName() string

	// ExtNames will return all of the file extensions that this content
	// category operates on. Many formats need only return a single string here
	// like ".html" for a HTML file, but others may have multiple like ".png",
	// ".jpg", ".jpeg", etc. for the Texture category.
	ExtNames() []string

	// Import converts a source to one or more runtime products. Discovery
	// can use compatible files directly without allocating an extra copy.
	Import(src string, fs *project_file_system.FileSystem) (ProcessedImport, error)
}

// CategoryFromTypeName is an auxiliary function for getting the category that
// matches the type supplied. If the content is found, true will be returned,
// otherwise false.
func CategoryFromTypeName(typeName string) (ContentCategory, bool) {
	defer tracing.NewRegion("content_database.CategoryFromTypeName").End()
	for i := range ContentCategories {
		if ContentCategories[i].TypeName() == typeName {
			return ContentCategories[i], true
		}
	}
	return nil, false
}

func selectCategoryForFile(path string) (ContentCategory, bool) {
	defer tracing.NewRegion("content_database.selectCategoryForFile").End()
	ext := strings.ToLower(filepath.Ext(path))
	for i := range ContentCategories {
		cat := ContentCategories[i]
		exts := cat.ExtNames()
		for j := range exts {
			if ext == exts[j] {
				return cat, true
			}
		}
	}
	return nil, false
}

func addCategory(cat ContentCategory) {
	ContentCategories = append(ContentCategories, cat)
	ImportableTypes = append(ImportableTypes, cat.ExtNames()...)
}
