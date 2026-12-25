/******************************************************************************/
/* gpu_instance.go                                                            */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"unsafe"

	"kaijuengine.com/platform/profiler/tracing"
)

// Reserved only by the opt-in surface query comparison at startup.
var surfaceQueryRequest bool

type GPUInstance struct {
	handle             unsafe.Pointer
	validationEnabled  bool
	requestRayQueries  bool
	requestRayPipeline bool
	rayRequested       bool
	rayForced          bool
	pipelineBlocked    bool
}

func (g *GPUInstance) IsValid() bool { return g.handle != nil }

// ValidationEnabled reports whether the engine enabled Vulkan validation
// layers when creating this instance. A debug build can run without them.
func (g *GPUInstance) ValidationEnabled() bool { return g.validationEnabled }

func (g *GPUInstance) Setup(window RenderingContainer, app *GPUApplication) error {
	defer tracing.NewRegion("GPUInstance.Create").End()
	return g.setupImpl(window, app)
}

func (g *GPUInstance) Destroy() {
	defer tracing.NewRegion("rendering.Destroy").End()
	g.destroyImpl()
}
