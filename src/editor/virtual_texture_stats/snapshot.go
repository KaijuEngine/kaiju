// Package virtual_texture_stats provides the same host snapshot to Lighting
// and the attached automation session. Read it on the host's main thread.
package virtual_texture_stats

import (
	"kaijuengine.com/engine"
	material "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
)

type Snapshot struct {
	Available       bool                                       `json:"available"`
	Feedback        bool                                       `json:"feedback"`
	Bytes           int64                                      `json:"bytes"`
	PreferredFormat string                                     `json:"preferredFormat"`
	AtlasBytes      map[string]int64                           `json:"atlasBytes"`
	Streaming       map[string]rendering.StreamingTextureStats `json:"streaming"`
	Runtime         map[string]terrainvt.Stats                 `json:"runtime"`
}

func Read(host *engine.Host) Snapshot {
	if host == nil {
		return Snapshot{Streaming: map[string]rendering.StreamingTextureStats{}, Runtime: map[string]terrainvt.Stats{}, AtlasBytes: map[string]int64{}}
	}
	s := Snapshot{
		PreferredFormat: host.Window.GpuInstance.PrimaryDevice().VirtualTextureFormat(),
		AtlasBytes:      map[string]int64{},
		Available:       true, Feedback: host.Window.GpuInstance.PrimaryDevice().SupportsVirtualTextureFeedback(),
		Streaming: host.TextureCache().StreamingTextureStats(), Runtime: material.RVTAllStats(host),
	}
	for _, v := range s.Streaming {
		s.Bytes += int64(v.Bytes)
		if v.Format != "" && v.AtlasBytes > 0 {
			s.AtlasBytes[v.Format] += int64(v.AtlasBytes)
		}
	}
	for _, v := range s.Runtime {
		s.Bytes += int64(v.Bytes)
		if v.Format != "" && v.AtlasBytes > 0 {
			s.AtlasBytes[v.Format] += int64(v.AtlasBytes)
		}
	}
	return s
}
