// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

// Build defaults. The shadow grid used for cache coordinates, camera snapping
// and render-target allocation must agree for a given platform.
const (
	lightDepthMapWidth       = 4096
	lightDepthMapHeight      = lightDepthMapWidth
	limitDirectionalTargets  = false
	inlineDisplayResolve     = false
	warmTranslucentPipelines = false
)
