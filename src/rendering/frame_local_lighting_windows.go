//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"slices"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/rendering/internal/d3d12"
)

type directLocalAtlas struct {
	state      *globalUniformBufferSet
	target     *d3d12.Target
	idleFrames int
}

type directLocalLighting struct {
	lights  d3d12.LocalLightBuffer
	small   [localLightHeaderWords + 4*localLightRecordWords]uint32
	count   int
	atlases map[*RenderView]directLocalAtlas
	current *d3d12.Target
	push    uint32
	frustum geometry.Frustum
}

func (b *direct3D) closeLocalLighting() {
	b.ReleaseLocalLights(&b.local.lights)
	for _, atlas := range b.local.atlases {
		atlas.target.Close()
	}
	b.local = directLocalLighting{}
}

func (l *directLocalLighting) retire(device *GPUDevice) {
	for view, atlas := range l.atlases {
		// Avoid allocating a new 64 MiB texture every time the last light
		// briefly leaves the frustum. Retire dormant views after a grace period.
		if device.globalUniformsForView(view) != atlas.state || atlas.idleFrames >= 120 {
			atlas.target.Close()
			delete(l.atlases, view)
		} else {
			atlas.idleFrames++
			l.atlases[view] = atlas
		}
	}
}

// CPU cache decisions are optimistic until command-list submission succeeds.
func (l *directLocalLighting) invalidate() {
	l.count = 0
	for _, atlas := range l.atlases {
		atlas.state.localShadows.invalidate()
	}
}

// The direct queue orders copies and draws across frames. Remember the exact
// bytes last recorded for this single GPU buffer, even across view changes.
// Empty and static small views then need no copy or resource transitions.
// A discarded command list or failed submission calls invalidate.
func (l *directLocalLighting) needsUpload(words []uint32) bool {
	if len(words) == 0 || len(words) > len(l.small) {
		l.count = 0
		return true
	}
	if slices.Equal(l.small[:l.count], words) {
		return false
	}
	l.count = copy(l.small[:], words)
	return true
}

func (b *direct3D) prepareLocalLighting(d *Drawings, state *globalUniformBufferSet, view RenderViewFrame, globals *GlobalShaderData) error {
	l := &b.local
	l.current = nil
	grid, cache := &state.localGrid, &state.localShadows
	var jobs []localShadowDraw
	var pass *RenderPassGroup
	if len(grid.Sources) != 0 {
		// DXR marks the selected local lights after the initial view capture.
		// Hand off those slots before reserving any raster shadow tiles.
		grid.SyncLegacy(globals)
		for i, source := range grid.Sources {
			if state.localSources.Lights[source].CastsShadows() && grid.Record(i)[22]>>31 == 0 {
				pass = d.localShadowCasters(view)
				break
			}
		}
	}
	if pass != nil {
		atlas := l.atlases[view.Key()]
		l.current = atlas.target
		if l.current == nil {
			cache.invalidate()
		}
		jobs = cache.prepare(grid, state.localSources, globals.CameraPosition.AsVec3(), cache.damage(view, pass))
		if len(jobs) > 0 && l.current == nil {
			target, err := b.NewTarget(localShadowAtlasSize, localShadowAtlasSize, true)
			if err != nil {
				cache.invalidate()
				return err
			}
			if l.atlases == nil {
				l.atlases = make(map[*RenderView]directLocalAtlas)
			}
			l.current = target
		}
		if l.current != nil && cache.stats.Faces != 0 {
			l.atlases[view.Key()] = directLocalAtlas{state: state, target: l.current}
		} else {
			l.current = nil
		}
	} else {
		cache.clear(view.Key())
	}
	if l.needsUpload(grid.Words) {
		if err := b.UploadLocalLights(&l.lights, grid.Words); err != nil {
			return err
		}
	}
	if len(jobs) == 0 {
		return nil
	}
	return b.drawLocalShadowTiles(view, pass, jobs)
}

func (b *direct3D) drawLocalShadowTiles(view RenderViewFrame, pass *RenderPassGroup, jobs []localShadowDraw) (result error) {
	b.markPass("local_shadows")
	b.shadowProjection = view.geometryProjection()
	tile := func(job localShadowDraw) [4]int32 {
		return [4]int32{int32(job.X), int32(job.Y), int32(job.X + job.Size), int32(job.Y + job.Size)}
	}
	first := tile(jobs[0])
	if err := b.BeginShadow(b.local.current, &first); err != nil {
		return err
	}
	defer func() {
		b.local.push = 0
		result = errors.Join(result, b.EndTarget(nil, b.local.current))
	}()
	for i, job := range jobs {
		if err := b.ShadowTile(tile(job), i != 0); err != nil {
			return err
		}
		// Reuse the first cascade's caster stream. The signed push value
		// -(offset+1) selects the face matrix in the packed light buffer.
		b.local.push = ^job.Offset
		b.local.frustum.ExtractPlanes(job.Matrix)
		b.shadowCut = staticCasterCut{light: job.Matrix}
		if err := b.drawPass(pass, view, [MaxCascades]*d3d12.Texture{}, 0); err != nil {
			return err
		}
	}
	return nil
}
