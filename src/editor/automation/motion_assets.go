package automation

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"strings"

	"kaijuengine.com/editor/authoring/motiondoc"
	"kaijuengine.com/editor/editor_embedded_content"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/rendering/textures"
)

// Each canvas owns its read-only view. Never pass an arbitrary key through to
// EditorContent, whose general-purpose API also accepts workstation paths.
type motionMedia struct {
	editor_embedded_content.EditorContent
	doc        *Document
	pixelsLeft int
}

const motionPixelBudget = 16 << 20

func motionAssets(doc *Document) (*motionMedia, func(string) bool) {
	m := &motionMedia{doc: doc, pixelsLeft: motionPixelBudget}
	return m, m.imageKey
}

func (m *motionMedia) imageKey(k string) bool {
	if motiondoc.StockImage(k) {
		return true
	}
	if m.doc == nil || m.doc.Files == nil || m.doc.Cache == nil || motionFontKey(k) ||
		k == "" || k == "." || k == ".." || strings.ContainsAny(k, "/\\:\x00") ||
		strings.HasSuffix(k, ".bin") || strings.HasSuffix(k, ".strikes.zip") {
		return false
	}
	cc, err := m.doc.Cache.Read(k)
	return err == nil && !cc.Missing && cc.Config.Type == "Texture" &&
		fs.ValidPath(cc.Path) && strings.HasPrefix(cc.Path, pfs.ContentFolder+"/")
}

// Only allow stock fonts. Project texture IDs cannot substitute binary
// metrics, and font fallback never crosses into project files.
func motionFontKey(k string) bool {
	return (strings.HasSuffix(k, ".bin") || strings.HasSuffix(k, ".png")) && motiondoc.StockFont(k[:len(k)-4])
}

func (m *motionMedia) Exists(k string) bool {
	if motiondoc.StockImage(k) || motionFontKey(k) {
		return pfs.EngineFS.EngineFileSystemInterface != nil && m.EditorContent.Exists(k)
	}
	return m.imageKey(k)
}

func (m *motionMedia) ReadText(k string) (string, error) {
	raw, err := m.Read(k)
	return string(raw), err
}

func (m *motionMedia) Read(k string) ([]byte, error) {
	if motiondoc.StockImage(k) || motionFontKey(k) {
		if pfs.EngineFS.EngineFileSystemInterface == nil {
			return nil, errors.New("motion: engine content unavailable")
		}
		return m.EditorContent.Read(k)
	}
	if !m.imageKey(k) {
		return nil, fmt.Errorf("motion: unknown texture or font %q", k)
	}
	file, err := sourceFile(m.doc, k, "Texture")
	if err != nil {
		return nil, err
	}
	defer file.Close()
	const limit = 32 << 20
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, errors.New("motion: image exceeds 32 MiB")
	}
	// Check the very same bytes the renderer will decode. Its media cache
	// retains one decoded copy per key for the duration of this capture.
	var w, h int
	var format string
	if textures.IsKTX(raw) {
		w, h, format, err = textures.BakedInfo(raw)
	} else {
		var cfg image.Config
		cfg, format, err = image.DecodeConfig(bytes.NewReader(raw))
		w, h = cfg.Width, cfg.Height
	}
	if err != nil || (format != "png" && format != "jpeg" && format != "rgba8") {
		return nil, errors.New("motion: expected a PNG, JPEG or RGBA8 KTX texture")
	}
	if w < 1 || h < 1 || w > 8192 || h > 8192 || w*h > m.pixelsLeft {
		return nil, errors.New("motion: project image exceeds 8192 pixels per edge or 16 megapixel capture budget")
	}
	m.pixelsLeft -= w * h
	return raw, nil
}
