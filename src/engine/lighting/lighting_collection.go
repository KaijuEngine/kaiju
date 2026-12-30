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
	"slices"
)

type LightEntry struct {
	rendering.Light
	Transform *matrix.Transform
	stableID  uint64
	poolId    pooling.PoolGroupId
	id        pooling.PoolIndex
}

type LightCollection struct {
	// Baked fixtures stay outside the active pool. Only a fallback view
	// requests the full list. The editor may also mark active lights Baked.
	fixed       []rendering.Light
	fixedSun    rendering.SkyEnvironment
	editorBaked int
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
	c.fixed = nil
	c.fixedSun = rendering.SkyEnvironment{}
	c.pools.Each(func(entry *LightEntry) { *entry = LightEntry{} })
	c.pools.Clear()
	clear(c.Cache)
	c.Cache = c.Cache[:c.minCache]
	c.hasChanges = true
}

// AddBaked stores a fallback light for the duration of the Stage. Removing
// a fixture only occurs on an authoring or Stage lifecycle event.
func (c *LightCollection) AddBaked(l rendering.Light) func() {
	c.nextID++
	id := c.nextID
	l.SetStableID(id)
	l.SetBakeMode("baked")
	c.fixed = append(c.fixed, l)
	if l.Type() == rendering.LightTypeDirectional && c.fixedSun.SunDirection == (matrix.Vec3{}) {
		c.fixedSun = l.BakedSun()
	}
	c.hasChanges = true
	return func() {
		for i := range c.fixed {
			if c.fixed[i].StableID() != id {
				continue
			}
			last := len(c.fixed) - 1
			c.fixed[i], c.fixed[last] = c.fixed[last], rendering.Light{}
			c.fixed = c.fixed[:last]
			if l.Type() == rendering.LightTypeDirectional {
				c.fixedSun = rendering.SkyEnvironment{}
				for j := range c.fixed {
					if c.fixed[j].Type() == rendering.LightTypeDirectional {
						c.fixedSun = c.fixed[j].BakedSun()
						break
					}
				}
			}
			c.hasChanges = true
			break
		}
	}
}

// CaptureViews materializes the fallback list only when a participating
// view actually needs it. No per-fixture work is done for baked-only views.
func (c *LightCollection) CaptureViews(prev rendering.LightsForRender, views []rendering.RenderViewFrame) rendering.LightsForRender {
	base := c.Capture(prev.Lights)
	if len(c.fixed)+c.editorBaked == 0 {
		return base
	}
	base.HasBaked = true
	base.BakedCount = len(c.fixed) + c.editorBaked
	base.BakedSun = c.fixedSun
	fallback := false
	for i := range views {
		o := &views[i].Options
		if views[i].Enabled && !o.NativeUI && !o.UIIsolation && !o.SkyLightOnly && o.ActiveProbeField() == nil {
			fallback = true
			break
		}
	}
	if !fallback && c.editorBaked == 0 {
		base.Live = base.Lights
		return base
	}
	// Live may alias Lights from a previous all-baked frame. Build a
	// separate prefix for the active set before appending fallback lights.
	live := prev.Live[:0]
	if cap(prev.Live) > 0 && cap(prev.Lights) > 0 && &prev.Live[:1][0] == &prev.Lights[:1][0] {
		live = nil
	}
	for i := range base.Lights {
		l := &base.Lights[i]
		if !l.IsBaked() {
			live = append(live, *l)
		} else if l.Type() == rendering.LightTypeDirectional && base.BakedSun.SunDirection == (matrix.Vec3{}) {
			base.BakedSun = l.BakedSun()
		}
	}
	base.Live = live
	if fallback {
		base.Lights = append(base.Lights, c.fixed...)
		// Keep directional sources ahead of local lights in the legacy slots.
		if len(c.fixed) > 0 {
			slices.SortStableFunc(base.Lights, func(a, b rendering.Light) int { return int(a.Type()) - int(b.Type()) })
		}
	} else {
		base.Lights = append(base.Lights[:0], live...)
	}
	return base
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
	c.editorBaked = 0
	c.pools.Each(func(entry *LightEntry) {
		if entry.IsBaked() {
			c.editorBaked++
		}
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
