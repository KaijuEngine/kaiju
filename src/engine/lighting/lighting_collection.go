/******************************************************************************/
/* lighting_collection.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package lighting

import (
	"cmp"
	"slices"

	"kaijuengine.com/debug"
	"kaijuengine.com/engine/pooling"
	"kaijuengine.com/klib"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

type LightEntry struct {
	rendering.Light
	Transform *matrix.Transform
	lastDist  matrix.Float
	poolId    pooling.PoolGroupId
	id        pooling.PoolIndex
}

type LightCollection struct {
	Cache      []rendering.Light
	pools      pooling.PoolGroup[LightEntry]
	lastPoint  matrix.Vec3
	itrDists   []*LightEntry
	hasChanges bool
}

func (c *LightCollection) Add(transform *matrix.Transform, target rendering.Light) *LightEntry {
	defer tracing.NewRegion("LightCollection.Add").End()
	entry, poolId, elmId := c.pools.Add()
	*entry = LightEntry{
		poolId:    poolId,
		id:        elmId,
		Light:     target,
		Transform: transform,
	}
	c.setHasChanges()
	return entry
}

func (c *LightCollection) Remove(light *LightEntry) {
	defer tracing.NewRegion("LightCollection.Remove").End()
	c.pools.Remove(light.poolId, light.id)
	c.setHasChanges()
}

func (c *LightCollection) setHasChanges() {
	// Hack to force the next update cache to happen
	c.lastPoint = matrix.NewVec3(matrix.Inf(1), matrix.Inf(1), matrix.Inf(1))
	c.hasChanges = true
}

func (c *LightCollection) Clear() {
	c.pools.Clear()
	c.setHasChanges()
}

func (c *LightCollection) HasChanges() bool {
	changes := c.hasChanges
	c.hasChanges = false
	return changes
}

func (c *LightCollection) HasFrameDirty() bool {
	dirty := false
	c.pools.Each(func(elm *LightEntry) {
		dirty = dirty || elm.Light.FrameDirty()
	})
	return dirty
}

func (c *LightCollection) ConsumeFrameDirty() bool {
	dirty := false
	c.pools.Each(func(elm *LightEntry) {
		dirty = elm.Light.ResetFrameDirty() || dirty
	})
	return dirty
}

func (c *LightCollection) UpdateCache(point matrix.Vec3) []rendering.Light {
	defer tracing.NewRegion("Collection[T].UpdateCache").End()
	if len(c.Cache) > 0 {
		c.findLocalLights(point, c.Cache)
	}
	return c.Cache
}

func (c *LightCollection) findLocalLights(point matrix.Vec3, writeTo []rendering.Light) {
	defer tracing.NewRegion("LightCollection.FindClosest").End()
	const moveDistanceToRecalculate = 1
	debug.Assert(len(writeTo) > 0, "you can not use an empty slice for LightCollection.FindClosest")
	if c.hasChanges || c.HasFrameDirty() || !matrix.Vec3ApproxTo(c.lastPoint, point, moveDistanceToRecalculate) {
		c.itrDists = klib.WipeSlice(c.itrDists)
		c.pools.Each(func(elm *LightEntry) {
			if elm.Type() != rendering.LightTypeDirectional {
				elm.lastDist = point.Subtract(elm.Transform.WorldPosition()).Length()
			}
			c.itrDists = append(c.itrDists, elm)
		})
		slices.SortStableFunc(c.itrDists, func(a, b *LightEntry) int {
			if a.Type() == rendering.LightTypeDirectional && b.Type() != rendering.LightTypeDirectional {
				return -1
			}
			if b.Type() == rendering.LightTypeDirectional && a.Type() != rendering.LightTypeDirectional {
				return 1
			}
			return cmp.Compare(a.lastDist, b.lastDist)
		})
		c.lastPoint = point
		clear(writeTo)
	}
	for i := range min(len(writeTo), len(c.itrDists)) {
		writeTo[i] = c.itrDists[i].Light
	}
}

// CaptureSurfaceSources reads the whole pool on the simulation thread.
// Reset the frame slot before reuse, including a formerly overflowing slot.
func (c *LightCollection) CaptureSurfaceSources(dst *rendering.SurfaceSources) {
	*dst = rendering.SurfaceSources{}
	c.pools.Each(func(e *LightEntry) { dst.Add(&e.Light) })
}
