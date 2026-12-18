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
	"kaijuengine.com/engine/ui/kui"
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
	data, err := uiThumbnailData(project, screen)
	if err != nil {
		return nil, err
	}
	compiled, err := screen.Compile(project, data)
	if err != nil {
		return nil, err
	}
	inputs = append(screen.Dependencies(), screen.ImageDependencies()...)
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

// Prefer authored defaults. For required inputs use the first saved Studio
// sample if present, otherwise match Studio's scalar component placeholders.
func uiThumbnailData(project *authoring.Document, screen *authoring.StudioDocument) (map[string]any, error) {
	doc, err := kui.Parse(screen.Source())
	if err != nil {
		return nil, err
	}
	var data map[string]any
	for _, prop := range doc.Props {
		if prop.Default != nil {
			continue
		}
		if data == nil {
			suite, err := automation.LoadStudioSuite(project.Files, screen.ID())
			if err == nil && len(suite.Scenarios) > 0 {
				return suite.Scenarios[0].Data, nil
			}
			data = make(map[string]any)
		}
		switch prop.Type {
		case "string":
			data[prop.Name] = prop.Name
		case "enum":
			data[prop.Name] = prop.Values[0]
		case "number", "integer":
			data[prop.Name] = 0
		case "bool":
			data[prop.Name] = false
		case "list":
			data[prop.Name] = []any{}
		}
	}
	return data, nil
}
