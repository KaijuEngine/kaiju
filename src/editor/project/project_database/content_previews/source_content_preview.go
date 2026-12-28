package content_previews

import (
	"context"
	"log/slog"
	"time"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// HasSourcePreview reports whether a saved asset has a thumbnail that
// should be regenerated when the source changes.
func HasSourcePreview(cc content_database.CachedContent) bool {
	if cc.Missing {
		return false
	}
	switch cc.Config.Type {
	case content_database.Effect{}.TypeName(), content_database.Material{}.TypeName(), content_database.Motion{}.TypeName(),
		content_database.Kui{}.TypeName(), content_database.Stage{}.TypeName(), content_database.Terrain{}.TypeName():
		return true
	}
	return false
}

// A document can become empty or lose a required input after a save.
// In that case the browser and any open picker must hide the previous image.
func mayLosePreview(cc content_database.CachedContent) bool {
	switch cc.Config.Type {
	case content_database.Stage{}.TypeName(), content_database.Motion{}.TypeName(), content_database.Terrain{}.TypeName():
		return true
	}
	return false
}

func (p *ContentPreviewer) renderSourcePreview(cc content_database.CachedContent) {
	defer p.completeProc()
	id := cc.Id()
	updated, err := p.cacheSourcePreview(cc)
	if err != nil {
		slog.Debug("skipping content thumbnail", "id", id, "error", err)
		if mayLosePreview(cc) && err != context.Canceled {
			// Previously rendered content may now be empty or unavailable.
			_ = p.DeletePreviewImage(id)
			p.publishPreview(id, nil)
		}
		return
	}
	p.publishPreview(id, updated)
}

// All subscribers, including transient picker dialogs, belong to the UI thread.
func (p *ContentPreviewer) publishPreview(id string, updated []byte) {
	host := p.ed.Host()
	host.RunOnMainThread(func() {
		if updated != nil {
			p.refreshPreviewTexture(id, updated)
		}
		p.ed.Events().OnContentPreviewGenerated.Execute(id)
	})
}

// Keep the sampler alive for UI frames already submitted. Each asset type
// has a fixed thumbnail size within a cache version.
func (p *ContentPreviewer) refreshPreviewTexture(id string, data []byte) {
	host := p.ed.Host()
	tex, ok := host.TextureCache().Find(previewTextureKey(id), textures.TextureFilterLinear)
	if !ok {
		return
	}
	pixels := textures.ImagePng{}.Read(data)
	if pixels.Width != tex.Width || pixels.Height != tex.Height {
		return
	}
	host.RunOnRenderThread(func(device *rendering.GPUDevice) {
		tex.DelayedCreate(device)
		tex.WritePixels(device, []rendering.GPUImageWriteRequest{{
			Region: matrix.Vec4i{0, 0, int32(pixels.Width), int32(pixels.Height)}, Pixels: pixels.Mem,
		}})
	})
}

func (p *ContentPreviewer) cacheSourcePreview(cc content_database.CachedContent) ([]byte, error) {
	if cc.Config.Type == (content_database.Motion{}).TypeName() {
		return p.cacheMotionPreview(cc)
	}
	if cc.Config.Type == (content_database.Stage{}).TypeName() {
		return p.cacheStagePreview(cc)
	}
	if cc.Config.Type == (content_database.Kui{}).TypeName() {
		return p.cacheUIPreview(cc.Id())
	}
	fs := p.ed.ProjectFileSystem()
	path := cc.ContentPath()
	if cc.IsTerrain() {
		path = cc.Path
	}
	source, err := fs.Stat(path)
	if err != nil {
		return nil, err
	}
	if cached, err := fs.Stat(p.previewPath(cc.Id())); err == nil && !cached.ModTime().Before(source.ModTime()) {
		return nil, nil
	}
	var png []byte
	if cc.IsTerrain() {
		png, err = renderTerrainThumbnail(fs.Root, path)
	} else {
		data, readErr := fs.ReadFile(path)
		if readErr != nil {
			return nil, readErr
		}
		if cc.Config.Type == (content_database.Material{}).TypeName() {
			png, err = p.renderMaterial(data)
		} else {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			png, err = automation.RenderVFXThumbnail(ctx, data)
		}
	}
	if err != nil {
		return nil, err
	}
	// A save during playback queues another pass. Never mark old pixels
	// newer than the source that replaced them.
	current, err := fs.Stat(path)
	if err != nil {
		return nil, err
	}
	if !current.ModTime().Equal(source.ModTime()) || current.Size() != source.Size() {
		return nil, context.Canceled
	}
	return png, p.writePreviewFile(cc.Id(), png)
}

func (p *ContentPreviewer) cacheMotionPreview(cc content_database.CachedContent) ([]byte, error) {
	doc := &authoring.Document{Files: p.ed.ProjectFileSystem(), Cache: p.ed.Cache()}
	id := cc.Id()
	cached, cacheErr := doc.Files.Stat(p.previewPath(id))
	p.mutex.Lock()
	inputs, known := p.sourceInputs[id]
	p.mutex.Unlock()
	if cacheErr == nil && known && uiPreviewCurrent(doc, inputs, cached.ModTime()) {
		return nil, nil
	}
	started := time.Now()
	data, err := doc.Files.ReadFile(cc.Path)
	if err != nil {
		return nil, err
	}
	sources := project.MotionSources{Files: doc.Files, Index: doc.Cache}
	composition, err := sources.Compile(data, nil)
	if err != nil {
		return nil, err
	}
	defer composition.Canvas.Close()
	inputs = append(sources.Inputs, id)
	p.trackInputs(id, inputs)
	if cacheErr == nil && !known && uiPreviewCurrent(doc, inputs, cached.ModTime()) {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	png, err := automation.RenderMotionThumbnail(ctx, doc, composition.Canvas)
	if err != nil {
		return nil, err
	}
	if !uiPreviewCurrent(doc, inputs, started) {
		return nil, context.Canceled
	}
	return png, p.writePreviewFile(id, png)
}
