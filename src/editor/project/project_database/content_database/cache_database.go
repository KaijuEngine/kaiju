/******************************************************************************/
/* cache_database.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_database

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"kaijuengine.com/engine/assets/svg"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/klib"
	"kaijuengine.com/platform/profiler/tracing"
)

// Cache resolves persistent Content IDs in the current project snapshot.
type Cache struct {
	folder          string
	history         map[string]fingerprint
	cache           []CachedContent
	lookup          map[string]int
	isBuilding      atomic.Bool
	OnBuildFinished events.Event
	mutex           sync.RWMutex
}

// CachedContent is the content entry in the cache that is returned from lookups
// and searches.
type CachedContent struct {
	Path                  string // Project-relative source. Never point this at a processed file.
	Dependencies          []string
	Product               string // Empty for pass-through content.
	VirtualTextureProduct string // Additional streaming pages, independent of the normal texture.
	udim                  *UDIMLayout
	Config                ContentConfig
	Defaults              FolderDefaults
	Virtual               bool
	Missing               bool
	conversionErr         error
	svgMetadata           *svg.Metadata
}

// ImportError reports the latest failure for a present source. A failed
// import keeps its identity so editing the original can repair references.
func (cc CachedContent) ImportError() error { return cc.conversionErr }

func (cc CachedContent) ContentPath() string {
	if cc.Product != "" {
		return cc.Product
	}
	return cc.Path
}
func (cc CachedContent) Id() string { return cc.Config.ID }
func (cc CachedContent) Filter() string {
	if cc.Config.Filter != "" {
		return cc.Config.Filter
	}
	return cc.Defaults.Filter
}
func (cc CachedContent) HasTag(tag string) bool {
	return cc.Config.Tags.Contains(tag) || cc.Defaults.Tags.Contains(tag)
}

// New will return a new instance of the cache database with it's members
// pre-sized to an arbitrary amount to speed up initial loading
func New() Cache {
	return Cache{
		cache:  make([]CachedContent, 0, 1024),
		lookup: make(map[string]int, 1024),
	}
}

// List snapshots the current index so a refresh cannot invalidate an iterator.
func (c *Cache) List() []CachedContent {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	return slices.Clone(c.cache)
}

// CheckConversions reports failed imports of present sources. Keep these
// separate from deleted files whose IDs stay in the manifest for recovery.
// A scan still publishes usable assets so the editor can repair the project.
func (c *Cache) CheckConversions() error {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	var failures []error
	for _, cc := range c.cache {
		if cc.conversionErr != nil {
			failures = append(failures, fmt.Errorf("convert %s: %w", cc.Path, cc.conversionErr))
		}
	}
	return errors.Join(failures...)
}

// Read uses the previous snapshot until a scan succeeds.
func (c *Cache) Read(id string) (CachedContent, error) {
	defer tracing.NewRegion("Cache.Read").End()

	c.mutex.RLock()
	defer c.mutex.RUnlock()
	if idx, ok := c.lookup[id]; !ok {
		return CachedContent{}, NotInCacheError{Id: id}
	} else {
		return c.cache[idx], nil
	}
}

func (c *Cache) ListByType(typeName string) []CachedContent {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	defer tracing.NewRegion("Cache.ListByType").End()
	out := []CachedContent{}
	for i := range c.cache {
		if c.cache[i].MatchesType(typeName) {
			out = append(out, c.cache[i])
		}
	}
	return out
}

// ReadLinked will return all of the linked content for the given id. This will
// also return the content for the id itself.
func (c *Cache) ReadLinked(id string) ([]CachedContent, error) {
	defer tracing.NewRegion("Cache.ReadLinked").End()
	cc, err := c.Read(id)
	if err != nil {
		return []CachedContent{}, err
	}
	if cc.Config.LinkedId == "" {
		return []CachedContent{cc}, nil
	}
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	linked := []CachedContent{}
	for i := range c.cache {
		if c.cache[i].Config.LinkedId == cc.Config.LinkedId {
			linked = append(linked, c.cache[i])
		}
	}
	return linked, nil
}

// TagFilter will filter all content to that which matches the given tags. This
// is an OR comparison so that any content that has at least one of the tags
// will be selected by the filter.
func (c *Cache) TagFilter(tags []string) []CachedContent {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	defer tracing.NewRegion("Cache.TagFilter").End()
	out := []CachedContent{}
	for i := range c.cache {
		for j := range tags {
			if c.cache[i].HasTag(tags[j]) {
				out = append(out, c.cache[i])
			}
		}
	}
	return out
}

// TypeFilter will filter all content to that which matches the given types.
// This is an OR comparison so that any content that has at least one of the
// types will be selected by the filter.
func (c *Cache) TypeFilter(types []string) []CachedContent {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	defer tracing.NewRegion("Cache.TypeFilter").End()
	out := []CachedContent{}
	for i := range c.cache {
		for j := range types {
			if strings.EqualFold(c.cache[i].Config.Type, types[j]) {
				out = append(out, c.cache[i])
			}
		}
	}
	return out
}

// Search will filter all content by the given query and return any content that
// matches the query. Currently the only thing that is matched by this query
// is the developer-given name of the content. This is an exact match on part or
// all of the name (case-insensitive), fuzzy search may be introduced later.
func (c *Cache) Search(query string) []CachedContent {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	defer tracing.NewRegion("Cache.Search").End()
	out := []CachedContent{}
	q := strings.ToLower(query)
	for i := range c.cache {
		p := strings.ToLower(c.cache[i].Config.Name + " " + c.cache[i].Path)
		if strings.Contains(p, q) {
			out = append(out, c.cache[i])
		}
	}
	return out
}

func (c *Cache) SearchSources(typeName, src string) []CachedContent {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	defer tracing.NewRegion("Cache.SearchSources").End()
	out := []CachedContent{}
	q := src
	for i := range c.cache {
		if c.cache[i].Config.Type == typeName {
			p := c.cache[i].Path
			if p == q {
				out = append(out, c.cache[i])
			}
		}
	}
	return out
}

func (c *Cache) IndexCachedContent(cc CachedContent) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.indexLocked(cc)
}

func (c *Cache) indexLocked(cc CachedContent) {
	if c.lookup == nil {
		c.lookup = make(map[string]int)
	}
	if idx, ok := c.lookup[cc.Id()]; ok {
		c.cache[idx] = cc
	} else {
		c.cache = append(c.cache, cc)
		c.lookup[cc.Id()] = len(c.cache) - 1
	}
}

// Remove will delete an entry from the cache (not the config), it is useful
// when content is being deleted from the project. This will delete the entry
// from the lookup as well. Deleting from the lookup makes it unstable since
// removing items from the cache will swap the deleted entry with the last entry
// and resize the length. This once last item will have the index of the removed
// entry and it's lookup will be updated.
func (c *Cache) Remove(id string) {
	defer tracing.NewRegion("Cache.Remove").End()
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.removeLocked(id)
}

func (c *Cache) removeLocked(id string) {
	if idx, ok := c.lookup[id]; ok {
		lastCacheIdx := len(c.cache) - 1
		delete(c.lookup, id)
		if lastCacheIdx == idx {
			c.cache = c.cache[:idx]
		} else {
			c.cache = klib.RemoveUnordered(c.cache, idx)
			if len(c.cache) > 0 {
				c.lookup[c.cache[idx].Id()] = idx
			}
		}
	}
}

// Snapshot returns a stable list of entries for project-wide operations.
func (c *Cache) Snapshot() ([]CachedContent, error) {
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	if c.isBuilding.Load() {
		return nil, ReadDuringBuildError{}
	}
	return append([]CachedContent(nil), c.cache...), nil
}

// CommitGuid publishes an already completed disk change under one lock.
func (c *Cache) CommitGuid(from, to string) error {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.isBuilding.Load() {
		return ReadDuringBuildError{}
	}
	idx, ok := c.lookup[from]
	if !ok {
		return NotInCacheError{Id: from}
	}
	cc := &c.cache[idx]

	if _, ok := c.lookup[to]; ok {
		return DuplicateIdError{Id: to}
	}
	delete(c.lookup, from)
	cc.Config.ID = to
	c.lookup[to] = idx
	for i := range c.cache {
		if c.cache[i].Config.LinkedId == from {
			c.cache[i].Config.LinkedId = to
		}
	}
	return nil
}
