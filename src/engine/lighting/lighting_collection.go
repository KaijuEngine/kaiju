/******************************************************************************/
/* lighting_collection.go                                                     */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package lighting

import (
	"kaijuengine.com/engine/pooling"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
)

type LightEntry struct {
	rendering.Light
	Transform *matrix.Transform
	stableID  uint64
	poolId    pooling.PoolGroupId
	id        pooling.PoolIndex
}

type LightCollection struct {
	// Cache holds all registered lights, with directional lights first. The
	// constructor's size is a minimum for callers using fixed cache indices.
	Cache      []rendering.Light
	pools      pooling.PoolGroup[LightEntry]
	minCache   int
	nextID     uint64
	hasChanges bool
}

func (c *LightCollection) Add(transform *matrix.Transform, target rendering.Light) *LightEntry {
	defer tracing.NewRegion("LightCollection.Add").End()
	entry, poolId, elmId := c.pools.Add()
	// A pooled address can be reused before an older frame has rendered.
	// Keep the generation counter across Clear and reserve zero for unbound lights.
	c.nextID++
	target.SetStableID(c.nextID)
	*entry = LightEntry{
		stableID:  c.nextID,
		poolId:    poolId,
		id:        elmId,
		Light:     target,
		Transform: transform,
	}
	c.hasChanges = true
	return entry
}

func (c *LightCollection) Remove(light *LightEntry) {
	defer tracing.NewRegion("LightCollection.Remove").End()
	c.pools.Remove(light.poolId, light.id)
	light.Transform = nil
	light.Light = rendering.Light{}
	c.hasChanges = true
}

func (c *LightCollection) Clear() {
	c.pools.Each(func(entry *LightEntry) { *entry = LightEntry{} })
	c.pools.Clear()
	clear(c.Cache)
	c.Cache = c.Cache[:c.minCache]
	c.hasChanges = true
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

// UpdateCache retains the position argument for source compatibility. Every
// camera selects lights independently from the same scene snapshot.
func (c *LightCollection) UpdateCache(_ matrix.Vec3) []rendering.Light {
	c.refresh(false)
	return c.Cache
}

// Capture writes an independent copy into the frame's reusable storage,
// omitting padding. The caller owns dst separately from the public Cache.
func (c *LightCollection) Capture(dst []rendering.Light) rendering.LightsForRender {
	count, changed := c.refresh(true)
	if count < len(dst) {
		clear(dst[count:])
	}
	return rendering.LightsForRender{
		Lights:     append(dst[:0], c.Cache[:count]...),
		HasChanges: changed,
	}
}

func (c *LightCollection) refresh(consume bool) (int, bool) {
	defer tracing.NewRegion("LightCollection.UpdateCache").End()
	count := c.pools.ElementCount()
	size := max(c.minCache, count)
	if size > cap(c.Cache) {
		c.Cache = make([]rendering.Light, size, max(size, 2*cap(c.Cache)))
	} else {
		if count < len(c.Cache) {
			clear(c.Cache[count:])
		}
		c.Cache = c.Cache[:size]
	}
	changed := c.hasChanges
	// Preserve directional shadow ownership in pool order. Fill local lights
	// from the other end, avoiding sorting and a second pass over the pool.
	front, back := 0, count
	c.pools.Each(func(entry *LightEntry) {
		// Replacing the embedded Light must preserve this registration's ID.
		if entry.StableID() != entry.stableID {
			entry.SetStableID(entry.stableID)
			changed = true
		}
		if entry.Type() == rendering.LightTypeDirectional {
			c.Cache[front] = entry.Light
			front++
		} else {
			back--
			c.Cache[back] = entry.Light
		}
		if consume && entry.ResetFrameDirty() {
			changed = true
		}
	})
	c.hasChanges = !consume && changed
	return count, changed
}
