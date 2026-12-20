package content_previews

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"time"

	"golang.org/x/image/draw"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
)

// Use the saved screen and its component and stylesheet snapshot, independent
// of the open UI Studio draft. A component edit can change many thumbnails.
func (p *ContentPreviewer) cacheUIPreview(id string) ([]byte, error) {
	project := &authoring.Document{Files: p.ed.ProjectFileSystem(), Cache: p.ed.Cache()}
	// Stage, Content and a newly opened picker can request the same screen
	// in succession. Avoid recompiling and hashing its textures on each hit.
	cached, cacheErr := project.Files.Stat(p.previewPath(id))
	p.mutex.Lock()
	inputs, known := p.sourceInputs[id]
	p.mutex.Unlock()
	if cacheErr == nil && known && uiPreviewCurrent(project, inputs, cached.ModTime()) {
		return nil, nil
	}
	screen, err := authoring.OpenStudio(project, id)
	if err != nil {
		return nil, err
	}
	data, err := automation.StudioSampleData(project, screen)
	if err != nil {
		return nil, err
	}
	compiled, err := screen.Compile(project, data)
	if err != nil {
		return nil, err
	}
	inputs = append(screen.Dependencies(), compiled.Assets...)
	inputs = append(inputs, id)
	p.trackInputs(id, inputs)
	if cacheErr == nil && !known && uiPreviewCurrent(project, inputs, cached.ModTime()) {
		return nil, nil
	}

	// Layout at Studio's desktop viewport before downsampling. Rendering
	// directly at tile size would trigger narrow-screen media queries.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	frame, err := automation.RenderStudioScaled(ctx, project.Files.Root.Name(), compiled.HTML, 1280, 720, 0, .5)
	if err != nil {
		return nil, err
	}
	dataPNG, err := wideThumbnail(frame.PNG)
	if err != nil {
		return nil, err
	}
	if err := screen.Check(project); err != nil {
		return nil, err
	}
	return dataPNG, p.writePreviewFile(id, dataPNG)
}

func wideThumbnail(frame []byte) ([]byte, error) {
	src, err := png.Decode(bytes.NewReader(frame))
	if err != nil {
		return nil, err
	}
	thumb := image.NewRGBA(image.Rect(0, 0, 320, 180))
	draw.BiLinear.Scale(thumb, thumb.Bounds(), src, src.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, thumb); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func uiPreviewCurrent(project *authoring.Document, ids []string, cached time.Time) bool {
	for _, id := range ids {
		cc, err := project.Cache.Read(id)
		if err != nil || cc.Missing {
			return false
		}
		file, err := project.Files.Stat(cc.ContentPath())
		if err != nil || file.ModTime().After(cached) {
			return false
		}
	}
	return true
}
