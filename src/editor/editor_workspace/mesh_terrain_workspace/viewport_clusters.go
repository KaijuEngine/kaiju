// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"context"
	"fmt"
	"time"

	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type clusterPreview struct {
	stats    sectionTimes
	options  clusterOptions
	source   *mesh_terrain.Session
	revision uint64
	drawings []previewDrawing
	pending  <-chan clusterResult
	cancel   context.CancelFunc
}

type clusterResult struct {
	stats sectionTimes
	parts []kaiju_mesh.KaijuMesh
	err   error
}

type sectionTimes struct {
	Min      float64 `json:"minMS"`
	Max      float64 `json:"maxMS"`
	Total    float64 `json:"totalMS"`
	Sections int     `json:"sections"`
	Slowest  int     `json:"slowestSection"`
}

func (s *sectionTimes) add(id int, elapsed time.Duration) {
	ms := float64(elapsed) / float64(time.Millisecond)
	if s.Sections == 0 || ms < s.Min {
		s.Min = ms
	}
	if s.Sections == 0 || ms > s.Max {
		s.Max, s.Slowest = ms, id
	}
	s.Sections++
	s.Total += ms
}

// The cooking goroutine only sees the immutable evaluated mesh. Keep the
// original surface visible and pickable until every section is ready.
func cookClusters(ctx context.Context, mesh mesh_terrain.Mesh, limit int, opts clusterOptions) clusterResult {
	if err := ctx.Err(); err != nil {
		return clusterResult{err: err}
	}
	mesh.Weights = nil
	parts, err := mesh_terrain.BuildSections(&mesh, limit)
	if err != nil {
		return clusterResult{err: err}
	}
	result := clusterResult{parts: make([]kaiju_mesh.KaijuMesh, len(parts))}
	for i := range parts {
		if err := ctx.Err(); err != nil {
			return clusterResult{err: err}
		}
		start := time.Now()
		if opts.enabled {
			mesh_terrain.SimplifyPreviewSection(&parts[i], opts.edge, opts.minimum)
		}
		m := publish.SectionMesh(&parts[i])
		tree, err := vg.Build(m.Verts, m.Indexes, nil)
		if err != nil {
			return clusterResult{err: err}
		}
		m.VirtualizedGeometry = tree
		id := 0
		if len(parts[i].Sections) > 0 {
			id = parts[i].Sections[0]
		}
		result.stats.add(id, time.Since(start))
		result.parts[i] = m
	}
	return result
}

func (v *terrainViewport) retireClusters() {
	c := &v.cook
	if c.cancel != nil {
		c.cancel()
		c.cancel = nil
	}
	for i := range c.drawings {
		c.drawings[i].clear(v.w.Host)
	}
	c.drawings = nil
	c.stats = sectionTimes{}
	v.w.show("clusterTimes", false)
	c.source = nil
	if v.surface.data != nil {
		v.surface.data.Activate()
	}
	v.view.SetGeometryView(rendering.GeometryShaded)
}

func (v *terrainViewport) syncClusters() {
	c, s := &v.cook, v.w.previewSession()
	if v.mode != clusters || c.source != s || c.revision != s.Revision || s.Stroking() {
		v.retireClusters()
	} else if len(c.drawings) > 0 && v.surface.data != nil {
		v.surface.data.Deactivate()
	}
	if v.mode != clusters || len(s.Mesh.Indices) == 0 || s.Stroking() || c.source != nil || c.pending != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	out := make(chan clusterResult, 1)
	c.source, c.revision, c.cancel, c.pending = s, s.Revision, cancel, out
	go func(m mesh_terrain.Mesh, profile mesh_terrain.BuildProfile, opts clusterOptions) {
		if ctx.Err() != nil {
			out <- clusterResult{err: ctx.Err()}
			return
		}
		mesh, err := profile.Prepare(m)
		if err != nil {
			out <- clusterResult{err: err}
			return
		}
		out <- cookClusters(ctx, mesh, profile.SectionTriangleLimit, opts)
	}(s.Mesh, s.Doc.BuildProfile(), c.options)
}

func (v *terrainViewport) pollClusters() {
	c := &v.cook
	if c.pending == nil {
		return
	}
	select {
	case result := <-c.pending:
		c.pending = nil
		if c.cancel != nil {
			c.cancel()
			c.cancel = nil
		}
		// Rapid edits coalesce while a previous section finishes. Never
		// enqueue a second cook until that worker returns.
		if s := v.w.previewSession(); c.source != s || c.revision != s.Revision || v.mode != clusters {
			v.syncClusters()
			return
		}
		if result.err != nil {
			v.w.status(result.err.Error())
			return
		}
		c.stats = result.stats
		h := v.w.Host
		for _, m := range result.parts {
			mat, data, err := terrainMaterial(h, assets.MaterialDefinitionPBROpaque)
			if err != nil {
				v.retireClusters()
				v.w.status(err.Error())
				return
			}
			key := fmt.Sprintf("terrain-clusters-%d", nextPreviewMesh.Add(1))
			mesh := h.MeshCache().MeshWithGeometry(key, m.Verts, m.Indexes, m.VirtualizedGeometry)
			model := matrix.Mat4Identity()
			model.SetTranslation(m.Node.Position)
			data.SetModel(model)
			h.Drawings.AddDrawing(rendering.Drawing{Mesh: mesh, Material: mat, ShaderData: data, Layer: rendering.RenderLayerTerrainPreview, SkipShadows: true})
			c.drawings = append(c.drawings, previewDrawing{key: key, data: data})
		}
		if v.surface.data != nil {
			v.surface.data.Deactivate()
		}
		v.w.show("clusterTimes", true, "hint")
		v.w.label("clusterTimes", fmt.Sprintf("%d sections   %.2f ms   %.2f–%.2f ms each", c.stats.Sections, c.stats.Total, c.stats.Min, c.stats.Max))
		v.w.el("clusterTimes").SetAttribute("title", fmt.Sprintf("Virtualized geometry build time. Slowest section %d.", c.stats.Slowest))
		v.view.SetGeometryView(rendering.GeometryClusters)
	default:
	}
}
