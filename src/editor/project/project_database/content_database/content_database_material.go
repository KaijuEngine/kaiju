/******************************************************************************/
/* content_database_material.go                                               */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_database

import (
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/platform/profiler/tracing"
)

func init() { addCategory(Material{}) }

// Material is a [ContentCategory] represented by a file with a ".material"
// extension. A material is a conglomeration of a specific render pass, a
// specific shader pipeline, and a set of specific shaders.
type Material struct{}

// See the documentation for the interface [ContentCategory] to learn more about
// the following functions

func (Material) TypeName() string   { return "Material" }
func (Material) ExtNames() []string { return []string{".material"} }

func (Material) Import(src string, _ *project_file_system.FileSystem) (ProcessedImport, error) {
	defer tracing.NewRegion("Material.Import").End()
	return pathToTextData(src)
}
