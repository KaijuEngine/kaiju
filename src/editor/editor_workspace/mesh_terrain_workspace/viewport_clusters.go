// Copyright (c) 2015-present Brent Farris. MIT License.

package mesh_terrain_workspace

import (
	"cmp"
	"context"
	"fmt"
	"image"
	"kaijuengine.com/localization"
	"maps"
	"reflect"
	"slices"
	"time"

	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type clusterPreview struct {
	rvt      terrainRVTPreview
	rvtAsset string
	region   *workspaceRegion
	mode     displayMode
	cache    clusterCache
	stats    sectionTimes
	options  clusterOptions
	source   *mesh_terrain.Session
	revision uint64
	drawings []previewDrawing
	pending  <-chan clusterResult
	cancel   context.CancelFunc
}

type clusterResult struct {
	pages [][]*image.NRGBA
	cache clusterCache
	stats sectionTimes
	parts []kaiju_mesh.KaijuMesh
	err   error
}

type sectionTimes struct {
	Reused   int     `json:"reused"`
	Min      float64 `json:"minMS"`
	Max      float64 `json:"maxMS"`
	Total    float64 `json:"totalMS"`
	Sections int     `json:"sections"`
	Slowest  int     `json:"slowestSection"`
}

// Keep one accepted generation. A worker only reads the old cache and fills
// a new one so cancellation cannot partially update the viewport.
type clusterCache struct {
	profile  mesh_terrain.BuildProfile
	options  clusterOptions
	sections map[int]cachedSection
}

type cachedSection struct {
	pages  []*image.NRGBA
	source mesh_terrain.Mesh
	mesh   kaiju_mesh.KaijuMesh
}

func sameSection(a, b *mesh_terrain.Mesh) bool {
	return a.Pivot == b.Pivot && slices.Equal(a.Positions, b.Positions) &&
		slices.Equal(a.Indices, b.Indices) && slices.Equal(a.Normals, b.Normals) &&
		slices.Equal(a.NormalGroups, b.NormalGroups) && slices.Equal(a.UVs, b.UVs) &&
		slices.Equal(a.Colors, b.Colors) && slices.Equal(a.Sections, b.Sections) &&
		maps.EqualFunc(a.Weights, b.Weights, slices.Equal[[]matrix.Float])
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
	return cookClustersCached(ctx, mesh, mesh_terrain.BuildProfile{SectionTriangleLimit: limit}, opts, clusterCache{})
}

func cookClustersCached(ctx context.Context, mesh mesh_terrain.Mesh, profile mesh_terrain.BuildProfile, opts clusterOptions, previous clusterCache) clusterResult {
	if err := ctx.Err(); err != nil {
		return clusterResult{err: err}
	}
	names := profile.ChannelNames()
	if len(names) == 0 {
		mesh.Weights = nil
	}
	parts, err := mesh_terrain.BuildSections(&mesh, profile.SectionTriangleLimit)
	if err != nil {
		return clusterResult{err: err}
	}
	result := clusterResult{parts: make([]kaiju_mesh.KaijuMesh, len(parts))}
	result.pages = make([][]*image.NRGBA, len(parts))
	result.cache = clusterCache{profile, opts, make(map[int]cachedSection, len(parts))}
	if !reflect.DeepEqual(previous.profile, profile) || previous.options != opts {
		previous = clusterCache{}
	}
	for i := range parts {
		if err := ctx.Err(); err != nil {
			return clusterResult{err: err}
		}
		start := time.Now()
		id := 0
		if len(parts[i].Sections) > 0 {
			id = parts[i].Sections[0]
		}
		if old, ok := previous.sections[id]; ok && sameSection(&parts[i], &old.source) {
			result.parts[i] = old.mesh
			result.pages[i] = old.pages
			result.cache.sections[id] = old
			result.stats.Reused++
			result.stats.add(id, time.Since(start))
			continue
		}
		source := parts[i]
		if opts.enabled {
			parts[i] = source.Clone()
			mesh_terrain.SimplifyPreviewSection(&parts[i], opts.edge, opts.minimum)
		}
		if len(names) > 0 {
			atlas, err := mesh_terrain.BakeChannels(&parts[i], names, profile.ChannelTexelWidth)
			if err != nil {
				return clusterResult{err: err}
			}
			parts[i] = atlas.Mesh
			for _, page := range atlas.Pages {
				result.pages[i] = append(result.pages[i], page[0])
			}
		}
		m := publish.SectionMesh(&parts[i])
		tree, err := vg.Build(m.Verts, m.Indexes, nil)
		if err != nil {
			return clusterResult{err: err}
		}
		m.VirtualizedGeometry = tree
		result.cache.sections[id] = cachedSection{source: source, mesh: m, pages: result.pages[i]}
		result.stats.add(id, time.Since(start))
		result.parts[i] = m
	}
	return result
}

func (v *terrainViewport) retireClusters() {
	c := &v.cook
	c.rvt.close(v.w.Host)
	c.rvtAsset = ""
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
	c.region = nil
	if v.surface.data != nil {
		v.surface.data.Activate()
	}
	v.view.SetGeometryView(rendering.GeometryShaded)
}

// Weight maps are section-local, so Shaded uses the same asynchronous
// section pipeline as Clusters. The raw editable mesh remains the pick target.
func (v *terrainViewport) needsSections(s *mesh_terrain.Session) bool {
	return v.mode == clusters || v.mode == rvtView || (s.Doc.TextureChannels != "" &&
		v.surfaceMode() == shaded && v.w.op.Tool != "inspect" && !v.w.op.Brush.Isolate)
}

func (v *terrainViewport) currentCook(s *mesh_terrain.Session, region *workspaceRegion) bool {
	c := &v.cook
	return c.mode == v.mode && c.source == s && c.revision == s.Revision && c.region == region &&
		(v.mode != rvtView || c.rvtAsset == v.rvtTarget)
}

func (v *terrainViewport) syncClusters() {
	c, s := &v.cook, v.w.previewSession()
	region := v.activeRegion()
	source := &s.Mesh
	if region != nil {
		source = &region.mesh
	}
	needed := v.needsSections(s)
	if !needed || c.source != nil && c.source.Doc.ID != s.Doc.ID {
		c.cache = clusterCache{}
	}
	if !needed || !v.currentCook(s, region) || s.Stroking() {
		v.retireClusters()
	} else if len(c.drawings) > 0 && v.surface.data != nil {
		v.surface.data.Deactivate()
	}
	if !needed || len(source.Indices) == 0 || s.Stroking() || c.source != nil || c.pending != nil {
		return
	}
	c.mode = v.mode
	c.region = region
	if v.mode == rvtView {
		c.rvtAsset = v.rvtTarget
		if c.rvtAsset == "" {
			v.w.status(v.w.messages().Label("editor.terrain.chooseATerrainOrFoliageRVTTarget", "Choose a terrain or foliage RVT target to preview its projected base color."))
			return
		}
	}
	opts := c.options
	if v.mode != clusters {
		opts = clusterOptions{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	out := make(chan clusterResult, 1)
	c.source, c.revision, c.cancel, c.pending = s, s.Revision, cancel, out
	go func(m mesh_terrain.Mesh, profile mesh_terrain.BuildProfile, opts clusterOptions, previous clusterCache) {
		if ctx.Err() != nil {
			out <- clusterResult{err: ctx.Err()}
			return
		}
		mesh, err := profile.Prepare(m)
		if err != nil {
			out <- clusterResult{err: err}
			return
		}
		out <- cookClustersCached(ctx, mesh, profile, opts, previous)
	}(*source, s.Doc.BuildProfile(), opts, c.cache)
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
		if s := v.w.previewSession(); !v.currentCook(s, v.activeRegion()) || !v.needsSections(s) {
			v.syncClusters()
			return
		}
		if result.err != nil {
			v.w.status(v.w.terrainDiagnostic(result.err))
			return
		}
		c.stats, c.cache = result.stats, result.cache
		h := v.w.Host
		if v.mode == rvtView {
			if err := c.rvt.begin(v, c.rvtAsset); err != nil {
				v.retireClusters()
				v.w.status(v.w.terrainDiagnostic(err))
				return
			}
		}
		for i, m := range result.parts {
			mat, data, err := terrainMaterial(h, cmp.Or(c.cache.profile.Material, assets.MaterialDefinitionPBROpaque))
			if err != nil {
				v.retireClusters()
				v.w.status(v.w.terrainDiagnostic(err))
				return
			}
			key := fmt.Sprintf("terrain-clusters-%d", nextPreviewMesh.Add(1))
			drawing := previewDrawing{key: key, data: data}
			if pages := result.pages[i]; len(pages) > 0 {
				tex := slices.Clone(mat.Textures)
				for slot := range pages {
					label := fmt.Sprintf("atlas%d", slot)
					if !mat.HasTextureSlot(slot, label) {
						data.Destroy()
						v.retireClusters()
						v.w.status(v.w.messages().FormatLabel("editor.terrain.report.material", "Choose a Material Studio graph that samples {name} at slot {slot}.", localization.Args{"name": label, "slot": slot}))
						return
					}
				}
				for slot, img := range pages {
					id := fmt.Sprintf("%s-page-%d", key, slot)
					tex[slot], err = h.TextureCache().InsertRawLinearTextureWithPriority(id, img.Pix, img.Rect.Dx(), img.Rect.Dy(), textures.TextureFilterLinear, rendering.TextureUploadPriorityNormal)
					if err != nil {
						drawing.clear(h)
						v.retireClusters()
						v.w.status(v.w.terrainDiagnostic(err))
						return
					}
					drawing.pages = append(drawing.pages, id)
					if v.mode == rvtView {
						tex[slot].TexturePixelCache = img.Pix
					}
				}
				mat = mat.DynamicInstance(tex)
			}
			if v.mode == rvtView {
				mat, data, err = c.rvt.section(h, m, mat, data)
				if err != nil {
					drawing.clear(h)
					v.retireClusters()
					v.w.status(v.w.terrainDiagnostic(err))
					return
				}
				drawing.data = data
			}
			mesh := h.MeshCache().MeshWithGeometry(key, m.Verts, m.Indexes, m.VirtualizedGeometry)
			model := matrix.Mat4Identity()
			model.SetTranslation(m.Node.Position)
			data.SetModel(model)
			h.Drawings.AddDrawing(rendering.Drawing{Mesh: mesh, Material: mat, ShaderData: data, Layer: rendering.RenderLayerTerrainPreview, SkipShadows: true})
			c.drawings = append(c.drawings, drawing)
		}
		if v.surface.data != nil {
			v.surface.data.Deactivate()
		}
		if v.mode != clusters {
			v.view.SetGeometryView(rendering.GeometryShaded)
			return
		}
		v.w.show("clusterTimes", true, "hint")
		v.w.label("clusterTimes", v.w.messages().FormatLabel("editor.terrain.report.timing", "{n} sections · {reused} reused · {time} ms · {range} ms each", localization.Args{"n": c.stats.Sections, "reused": c.stats.Reused, "time": fmt.Sprintf("%.2f", c.stats.Total), "range": fmt.Sprintf("%.2f–%.2f", c.stats.Min, c.stats.Max)}))
		v.w.el("clusterTimes").SetAttribute("title", v.w.messages().FormatLabel("editor.terrain.report.virtual", "Virtualized geometry build time. Slowest section {id}.", localization.Args{"id": c.stats.Slowest}))
		v.view.SetGeometryView(rendering.GeometryClusters)
	default:
	}
}
