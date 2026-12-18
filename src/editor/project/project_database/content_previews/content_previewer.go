/******************************************************************************/
/* content_previewer.go                                                       */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package content_previews

import (
	"bytes"
	"image"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

const contentPreviewCacheVersion = "v2"

type ContentPreviewer struct {
	ed           EditorInterface
	pending      []string
	queued       map[string]bool
	sourceInputs map[string][]string
	mat          *rendering.Material
	cam          cameras.Camera
	mutex        sync.Mutex
	inProc       bool
}

func (p *ContentPreviewer) Initialize(ed EditorInterface) error {
	defer tracing.NewRegion("ContentPreviewer.Initialize").End()
	p.ed = ed
	mat, err := p.ed.Host().MaterialCache().Material("ed_thumb_preview_mesh.material")
	if err != nil {
		return err
	}
	p.mat = mat
	rp := p.mat.RenderPass()
	lookAt := matrix.NewVec3(0, 0.67, -matrix.Vec3Forward().Z())
	pos := lookAt.Scale(2)
	p.cam = cameras.NewStandardCamera(float32(rp.Width()), float32(rp.Height()),
		float32(rp.Width()), float32(rp.Height()), matrix.Vec3Zero())
	p.cam.SetPositionAndLookAt(pos, matrix.Vec3Zero())
	ed.Events().OnContentChangesSaved.Add(p.contentSaved)
	ed.Events().OnContentRemoved.Add(func(ids []string) {
		p.mutex.Lock()
		defer p.mutex.Unlock()
		for _, id := range ids {
			delete(p.sourceInputs, id)
			delete(p.sourceInputs, id+spriteRegionSuffix)
		}
	})
	return nil
}

func (p *ContentPreviewer) trackInputs(id string, inputs []string) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	if p.sourceInputs == nil {
		p.sourceInputs = make(map[string][]string)
	}
	p.sourceInputs[id] = inputs
}

func (p *ContentPreviewer) contentSaved(id string) {
	var ids []string
	if cc, err := p.ed.Cache().Read(id); err == nil && HasSourcePreview(cc) {
		ids = append(ids, id)
	}
	p.mutex.Lock()
	for owner, inputs := range p.sourceInputs {
		if owner != id && slices.Contains(inputs, id) {
			ids = append(ids, owner)
		}
	}
	p.mutex.Unlock()
	if len(ids) > 0 {
		p.GeneratePreviews(ids)
	}
}

func (p *ContentPreviewer) GeneratePreviews(ids []string) {
	defer tracing.NewRegion("ContentPreviewer.GeneratePreviews").End()
	p.mutex.Lock()
	defer p.mutex.Unlock()
	// The shelves request submesh thumbnails only when expanded. Keep
	// expandPreviewIds for invalidation, which must include unseen children.
	// Coalesce pending requests, but allow a save during a render to queue
	// another check against the newer source.
	if p.queued == nil {
		p.queued = make(map[string]bool)
	}
	wasEmpty := len(p.pending) == 0
	for _, id := range ids {
		if id != "" && !p.queued[id] {
			p.pending = append(p.pending, id)
			p.queued[id] = true
		}
	}
	if p.inProc || !wasEmpty || len(p.pending) == 0 {
		return
	}
	// goroutine
	go p.nextPreview()
}

func (p *ContentPreviewer) expandPreviewIds(ids []string) []string {
	expanded := make([]string, 0, len(ids))
	for _, id := range ids {
		expanded = append(expanded, id)
		ref := kaiju_mesh.ParseMeshRef(id)
		if ref.Key != "" {
			continue
		}
		cc, err := p.ed.Cache().Read(ref.Asset)
		if err != nil || cc.Config.Type != (content_database.Mesh{}).TypeName() ||
			cc.Config.Mesh == nil || len(cc.Config.Mesh.Submeshes) <= 1 {
			continue
		}
		for i := range cc.Config.Mesh.Submeshes {
			submesh := &cc.Config.Mesh.Submeshes[i]
			if submesh.Key != "" && !submesh.Missing {
				expanded = append(expanded, kaiju_mesh.MeshRefString(ref.Asset, submesh.Key))
			}
		}
	}
	return expanded
}

// RefreshGuid invalidates previews for the asset, its submeshes and changed
// owners. Remap pending work so a queued job never needs the old cache entry.
func (p *ContentPreviewer) RefreshGuid(from, to string, affected []string) {
	ids := append([]string{to}, affected...)
	p.mutex.Lock()
	delete(p.sourceInputs, from)
	_, expanded := p.sourceInputs[from+spriteRegionSuffix]
	delete(p.sourceInputs, from+spriteRegionSuffix)
	for i, id := range p.pending {
		if kaiju_mesh.ParseMeshRef(id).Asset == from || id == from+spriteRegionSuffix {
			p.pending[i] = to + id[len(from):]
			delete(p.queued, id)
			p.queued[p.pending[i]] = true
		}
	}
	p.mutex.Unlock()
	for _, id := range p.expandPreviewIds(ids) {
		if kaiju_mesh.ParseMeshRef(id).Asset == to {
			old := from + id[len(to):]
			_ = p.DeletePreviewImage(old)
			p.ed.Host().TextureCache().RenameTexture(previewTextureKey(old), previewTextureKey(id))
		}
		_ = p.DeletePreviewImage(id)
	}
	if expanded {
		ids = append(ids, to+spriteRegionSuffix)
	}
	p.GeneratePreviews(ids)
}

func (p *ContentPreviewer) DeletePreviewImage(id string) error {
	defer tracing.NewRegion("ContentPreviewer.DeletePreviewImage").End()
	path := p.previewPath(id)
	_ = p.ed.ProjectFileSystem().Remove(stageInputsPath(path))
	return p.ed.ProjectFileSystem().Remove(path)
}

func (p *ContentPreviewer) LoadPreviewImage(id string) (*rendering.Texture, error) {
	defer tracing.NewRegion("ContentPreviewer.LoadPreviewImage").End()
	host := p.ed.Host()
	const filter = textures.TextureFilterLinear
	// An old GPU texture can still be owned by submitted UI frames after a
	// Stage is cleared or a sprite loses its texture. Keep it for later
	// in-place updates, but hide it now.
	asset, _, _ := strings.Cut(id, spriteRegionSuffix)
	if cc, err := p.ed.Cache().Read(asset); err == nil && (cc.Config.Type == (content_database.Stage{}).TypeName() || cc.Config.Type == "Sprite") && !p.previewExists(id) {
		return nil, os.ErrNotExist
	}
	if tex, ok := host.TextureCache().Find(previewTextureKey(id), filter); ok {
		return tex, nil
	}
	data, err := p.ed.ProjectFileSystem().ReadFile(p.previewPath(id))
	if err != nil {
		return nil, err
	}
	return cachedPreviewTexture(host.TextureCache(), previewTextureKey(id), data, filter)
}

func previewTextureKey(id string) string { return "preview_" + contentPreviewCacheVersion + "_" + id }

// useCachedTexture attempts to insert the preview image data into the texture cache and returns the texture if successful.
// This allows for efficient reuse of textures across multiple previews and avoids redundant GPU uploads if the texture already exists in the cache.
func (p *ContentPreviewer) useCachedTexture(texKey string, data []byte, filter textures.Filter) (*rendering.Texture, error) {
	defer tracing.NewRegion("ContentPreviewer.useCachedTexture").End()
	host := p.ed.Host()
	return cachedPreviewTexture(host.TextureCache(), texKey, data, filter)
}

func cachedPreviewTexture(textureCache *rendering.TextureCache, texKey string, data []byte, filter textures.Filter) (*rendering.Texture, error) {
	if tex, ok := textureCache.Find(texKey, filter); ok {
		return tex, nil
	}
	// UI panels sample one mip. Set that before upload even when the
	// picker opens between a cache write and its notification.
	tex, err := rendering.NewTextureFromImage(texKey, data, filter)
	if err != nil {
		return nil, err
	}
	tex.MipLevels = 1
	textureCache.InsertTextureWithPriority(tex, rendering.TextureUploadPriorityHigh)
	return tex, nil
}

func (p *ContentPreviewer) previewExists(id string) bool {
	defer tracing.NewRegion("ContentPreviewer.previewExists").End()
	return p.ed.ProjectFileSystem().Exists(p.previewPath(id))
}

func (p *ContentPreviewer) nextPreview() {
	defer tracing.NewRegion("ContentPreviewer.nextPreview").End()
	id := ""
	p.mutex.Lock()
	if p.inProc {
		p.mutex.Unlock()
		return
	}
	for len(p.pending) > 0 && id == "" {
		id = p.pending[0]
		p.pending = p.pending[1:]
		delete(p.queued, id)
	}
	p.inProc = id != ""
	p.mutex.Unlock()
	if id != "" {
		p.proc(id)
	}
}

func (p *ContentPreviewer) completeProc() {
	defer tracing.NewRegion("ContentPreviewer.completeProc").End()
	p.mutex.Lock()
	p.inProc = false
	p.mutex.Unlock()
	p.nextPreview()
}

func (p *ContentPreviewer) proc(id string) {
	defer tracing.NewRegion("ContentPreviewer.proc").End()
	asset, _, region := strings.Cut(id, spriteRegionSuffix)
	if region {
		id = asset
	}
	ref := kaiju_mesh.ParseMeshRef(id)
	cc, err := p.ed.Cache().Read(ref.Asset)
	if err != nil {
		slog.Error("failed to read the cache for content", "id", id, "error", err)
		p.completeProc()
		return
	}
	if cc.Config.Type == "Sprite" {
		go p.renderSpritePreview(cc, region)
		return
	}
	if HasSourcePreview(cc) {
		// Mesh readback can advance the queue on the render thread.
		go p.renderSourcePreview(cc)
		return
	}
	if p.previewExists(id) {
		p.publishPreview(id, nil)
		p.completeProc()
		return
	}
	switch cc.Config.Type {
	case content_database.Mesh{}.TypeName():
		p.renderMesh(id)
	default:
		p.completeProc()
	}
}

func (p *ContentPreviewer) writePreviewFile(id string, data []byte) error {
	defer tracing.NewRegion("ContentPreviewer.writePreviewFile").End()
	pfs := p.ed.ProjectFileSystem()
	path := p.previewPath(id)
	dir := filepath.Dir(path)
	pfs.MkdirAll(dir, os.ModePerm)
	return pfs.WriteFile(path, data, os.ModePerm)
}

func (p *ContentPreviewer) previewPath(id string) string {
	return filepath.Join(project_file_system.EditorCacheContentPreviews, contentPreviewCacheVersion, previewFileName(id))
}

func previewFileName(id string) string {
	replacer := strings.NewReplacer(
		"<", "_", ">", "_", ":", "_", `"`, "_", "/", "_", "\\", "_",
		"|", "_", "?", "_", "*", "_",
	)
	return replacer.Replace(id)
}

func (p *ContentPreviewer) readRenderPassAfterNextRender(host *engine.Host, id string, shaderData ...rendering.DrawInstance) {
	host.RunAfterRender(func(*rendering.GPUDevice, engine.RenderFrame) {
		p.readRenderPass(host, id, shaderData...)
	})
}

func (p *ContentPreviewer) readRenderPass(host *engine.Host, id string, shaderData ...rendering.DrawInstance) {
	defer p.completeProc()
	defer func() {
		for _, sd := range shaderData {
			if sd != nil {
				sd.Destroy()
			}
		}
	}()
	pixels, err := p.mat.RenderPass().Texture(0).ReadAllPixels(&host.Window.GpuHost)
	if err != nil {
		slog.Error("failed to read the mesh preview image from GPU", "id", id, "error", err)
		return
	} else if len(pixels) == 0 {
		slog.Error("failed to read the mesh preview image from GPU, result was empty", "id", id)
		return
	}
	tex := p.mat.RenderPass().Texture(0)
	w, h := tex.Width, tex.Height
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	copy(img.Pix, pixels)
	var buf bytes.Buffer
	if err = png.Encode(&buf, img); err != nil {
		slog.Error("failed to encode the pixel buffer from the GPU for the mesh preview image", "id", id, "error", err)
		return
	}
	if err = p.writePreviewFile(id, buf.Bytes()); err != nil {
		slog.Error("failed to write the mesh preview image cache file", "id", id, "error", err)
		return
	}
	p.publishPreview(id, nil)
}
