package content_previews

import (
	"context"
	"log/slog"
	"time"

	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/rendering/textures"
)

func (p *ContentPreviewer) renderEffect(cc content_database.CachedContent) {
	defer p.completeProc()
	id := cc.Id()
	updated, err := p.cacheEffectPreview(cc)
	if err != nil {
		slog.Debug("skipping effect thumbnail", "id", id, "error", err)
		return
	}
	host := p.ed.Host()
	host.RunOnMainThread(func() {
		if updated {
			host.TextureCache().ForceRemoveTexture(previewTextureKey(id), textures.TextureFilterLinear)
		}
		p.ed.Events().OnContentPreviewGenerated.Execute(id)
	})
}

func (p *ContentPreviewer) cacheEffectPreview(cc content_database.CachedContent) (bool, error) {
	fs := p.ed.ProjectFileSystem()
	path := cc.ContentPath()
	source, err := fs.Stat(path)
	if err != nil {
		return false, err
	}
	if cached, err := fs.Stat(p.previewPath(cc.Id())); err == nil && !cached.ModTime().Before(source.ModTime()) {
		return false, nil
	}
	data, err := fs.ReadFile(path)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	png, err := automation.RenderVFXThumbnail(ctx, data)
	if err != nil {
		return false, err
	}
	// A save during playback queues another pass. Never mark old pixels
	// newer than the source that replaced them.
	current, err := fs.Stat(path)
	if err != nil {
		return false, err
	}
	if !current.ModTime().Equal(source.ModTime()) {
		return false, context.Canceled
	}
	return true, p.writePreviewFile(cc.Id(), png)
}
