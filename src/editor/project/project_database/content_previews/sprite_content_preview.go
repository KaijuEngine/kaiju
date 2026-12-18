package content_previews

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"log/slog"

	"golang.org/x/image/draw"
	"kaijuengine.com/editor/authoring"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/systems/visual2d"
)

const spriteRegionSuffix = "#region="

// Decode a sheet once for its requested children. A collapsed document only
// needs a whole-sheet thumbnail. Use the same queued work on texture saves.
func (p *ContentPreviewer) renderSpritePreview(cc db.CachedContent, children bool) {
	defer p.completeProc()
	if err := p.cacheSpritePreviews(cc, children, p.publishPreview); err != nil {
		slog.Debug("Skipping sprite preview", "error", err)
	}
}

func (p *ContentPreviewer) cacheSpritePreviews(cc db.CachedContent, children bool, notify func(string, []byte)) error {
	owner := cc.Id()
	if children {
		owner += spriteRegionSuffix
	}
	track := func(texture string) {
		inputs := []string{texture}
		if children {
			inputs = append(inputs, cc.Id())
		}
		p.trackInputs(owner, inputs)
	}
	sheet, err := authoring.OpenSprite(p.ed.ProjectFileSystem(), p.ed.Cache(), cc.Id())
	if err != nil {
		// A missing image may be repaired without saving the definition again.
		if raw, readErr := p.ed.ProjectFileSystem().ReadFile(cc.Path); readErr == nil {
			if doc, decodeErr := visual2d.DecodeSprite(raw, cc.Id()); decodeErr == nil {
				track(doc.Texture)
				for _, r := range doc.Regions {
					if children {
						id := owner + r.ID
						if p.DeletePreviewImage(id) == nil {
							notify(id, nil)
						}
					}
				}
			}
		}
		if !children && p.DeletePreviewImage(cc.Id()) == nil {
			notify(cc.Id(), nil)
		}
		return err
	}
	doc := sheet.Document()
	track(doc.Texture)
	img := sheet.Image()
	publish := func(id string, area image.Rectangle) error {
		data, err := spriteThumbnail(img, area)
		if err == nil {
			err = p.writePreviewFile(id, data)
		}
		if err != nil {
			return err
		}
		notify(id, data)
		return nil
	}
	if !children {
		return publish(cc.Id(), img.Bounds())
	}
	for _, r := range doc.Regions {
		x, y := int(r.Source[0]), int(r.Source[1])
		if err := publish(owner+r.ID, image.Rect(x, y, x+int(r.Source[2]), y+int(r.Source[3]))); err != nil {
			return err
		}
	}
	return nil
}

func spriteThumbnail(src image.Image, rect image.Rectangle) ([]byte, error) {
	if rect.Empty() || !rect.In(src.Bounds()) {
		return nil, errors.New("invalid sprite thumbnail rectangle")
	}
	const n = 96
	dst := image.NewRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			v := uint8(52 + 14*((x/8+y/8)%2))
			dst.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	extent := max(rect.Dx(), rect.Dy())
	w, h := max(1, int(n*int64(rect.Dx())/int64(extent))), max(1, int(n*int64(rect.Dy())/int64(extent)))
	area := image.Rect(0, 0, w, h).Add(image.Pt((n-w)/2, (n-h)/2))
	draw.NearestNeighbor.Scale(dst, area, src, rect, draw.Over, nil)
	var buf bytes.Buffer
	err := png.Encode(&buf, dst)
	return buf.Bytes(), err
}
