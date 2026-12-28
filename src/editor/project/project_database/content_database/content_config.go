/******************************************************************************/
/* content_config.go                                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_database

import (
	"encoding/json"
	"log/slog"
	"slices"
	"strings"

	"kaijuengine.com/klib"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/textures"
)

// ContentConfig contains persistent metadata and the display fields derived
// from the source path. The latter never need to be synchronized on disk.
type ContentConfig struct {
	ID   string           `json:"id"`
	Tags klib.Set[string] `json:"tags,omitempty"`
	Name string           `json:"-"`
	Type string           `json:"-"`

	LinkedId       string `json:"group,omitempty"`
	AlwaysPackage  bool   `json:"alwaysPackage,omitempty"`
	Export         string `json:"export,omitempty"`
	Variant        string `json:"variant,omitempty"`
	Filter         string `json:"filter,omitempty"`
	VirtualTexture string `json:"virtualTexture,omitempty"`

	// Embedded textures and font variants share this source's manifest entry.
	VariantTags map[string][]string   `json:"variantTags,omitempty"`
	Mesh        *MeshConfig           `json:"mesh,omitempty"`
	Texture     *textures.TextureMeta `json:"texture,omitempty"`
}

func (c ContentConfig) variantTags(key string) klib.Set[string] {
	tags := c.VariantTags[key]
	if len(tags) == 0 {
		return nil
	}
	set := make(klib.Set[string], len(tags))
	for _, tag := range tags {
		set.Add(tag)
	}
	return set
}

// NameLower is an auxiliary function that simply returns a lowercase version
// of the Name assigned to the config
func (c *ContentConfig) NameLower() string { return strings.ToLower(c.Name) }

// AddTag is an auxiliary function that will try to add the tag to the config.
// If the config already contains the tag (case insensitive), then it will
// return false. It will also return false if the tag is invalid. In both pass
// and failed cases, it will return the cleaned tag value.
func (c *ContentConfig) AddTag(tag string) (string, bool) {
	defer tracing.NewRegion("ContentConfig.AddTag").End()
	tag = strings.TrimSpace(tag)
	if strings.TrimSpace(tag) == "" {
		slog.Warn("the tag name supplied was empty, skipping")
		return tag, false
	}
	if c.Tags == nil {
		c.Tags = make(klib.Set[string])
	}
	if c.Tags.Contains(tag) {
		slog.Warn("the tag is already applied to the content, skipping")
		return tag, false
	}
	c.Tags.Add(tag)
	return tag, true
}

// RemoveTag will attempt to locate the tag (case insensitive) and remove it. If
// it finds the tag and removes it, this will return true, otherwise false.
func (c *ContentConfig) RemoveTag(tag string) bool {
	defer tracing.NewRegion("ContentConfig.RemoveTag").End()
	if c.Tags == nil {
		slog.Warn("Content has no tags")
		return false
	}
	if c.Tags.Contains(tag) {
		c.Tags.Remove(tag)
		return true
	}
	return false
}

// klib.Set iterates a map. Sort tags so saving one file doesn't reshuffle
// unrelated entries in the same versioned manifest.
func (cfg ContentConfig) MarshalJSON() ([]byte, error) {
	type fields ContentConfig
	tags := cfg.Tags.ToSlice()
	slices.Sort(tags)
	return json.Marshal(struct {
		fields
		Tags []string `json:"tags,omitempty"`
	}{fields(cfg), tags})
}
func (d FolderDefaults) MarshalJSON() ([]byte, error) {
	tags := d.Tags.ToSlice()
	slices.Sort(tags)
	return json.Marshal(struct {
		Tags                []string `json:"tags,omitempty"`
		Filter              string   `json:"filter,omitempty"`
		VirtualizedGeometry string   `json:"virtualizedGeometry,omitempty"`
		AlwaysPackage       bool     `json:"alwaysPackage,omitempty"`
	}{tags, d.Filter, d.VirtualizedGeometry, d.AlwaysPackage})
}
