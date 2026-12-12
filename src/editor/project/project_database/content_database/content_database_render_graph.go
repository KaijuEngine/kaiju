/******************************************************************************/
/* content_database_render_graph.go                                           */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_database

import (
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/platform/profiler/tracing"
)

func init() { addCategory(RenderGraph{}) }

// RenderGraph is a [ContentCategory] represented by a JSON ".rendergraph" file.
type RenderGraph struct{}

func (RenderGraph) TypeName() string   { return "RenderGraph" }
func (RenderGraph) ExtNames() []string { return []string{".rendergraph"} }

func (RenderGraph) Import(src string, _ *project_file_system.FileSystem) (ProcessedImport, error) {
	defer tracing.NewRegion("RenderGraph.Import").End()
	return pathToTextData(src)
}
