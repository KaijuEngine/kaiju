/******************************************************************************/
/* content_database_particle_system.go                                        */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_database

import (
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/platform/profiler/tracing"
)

func init() { addCategory(ParticleSystem{}) }

// ParticleSystem is a [ContentCategory] represented by a file with a
// ".particlesystem" extension. It is a list of emitters that make up a particle
// system.
type ParticleSystem struct{}

// See the documentation for the interface [ContentCategory] to learn more about
// the following functions

func (ParticleSystem) TypeName() string   { return "ParticleSystem" }
func (ParticleSystem) ExtNames() []string { return []string{".particles"} }

func (ParticleSystem) Import(src string, _ *project_file_system.FileSystem) (ProcessedImport, error) {
	defer tracing.NewRegion("ParticleSystem.Import").End()
	return pathToTextData(src)
}
