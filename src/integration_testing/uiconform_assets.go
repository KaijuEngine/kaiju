//go:build editor

package integration_testing

import (
	"io/fs"
	"log/slog"
	"os"
	"strings"

	"kaijuengine.com/editor/editor_embedded_content"
)

// Keep the test stylesheet and font atlas out of the editor's runtime assets.
type conformanceAssets struct {
	editor_embedded_content.EditorContent
}

func fixturePath(key string) string {
	key = strings.TrimPrefix(key, "/")
	// The fixture ships a single face. Resolve font-weight/style variants
	// to that same face, as the browser does for a one-face family.
	if strings.HasPrefix(key, "Press Start 2P-") && !strings.Contains(key, ".css.") {
		for _, ext := range []string{".bin", ".png"} {
			if strings.HasSuffix(key, ext) {
				return "integration_testing/html/fonts/Press Start 2P" + ext
			}
		}
	}
	switch key {
	case "Press Start 2P.bin", "Press Start 2P.png":
		return "integration_testing/html/fonts/" + key
	case "engine/ui/markup/css/testdata/nes.min.css":
		return key
	}
	if strings.HasPrefix(key, "integration_testing/html/") && fs.ValidPath(key) {
		return key
	}
	return ""
}

func (a *conformanceAssets) Read(key string) ([]byte, error) {
	if path := fixturePath(key); path != "" {
		return fs.ReadFile(os.DirFS("src"), path)
	}
	b, err := a.EditorContent.Read(key)
	if err != nil {
		slog.Warn("UI fixture asset unavailable", "key", key, "error", err)
	}
	return b, err
}

func (a *conformanceAssets) ReadText(key string) (string, error) {
	b, err := a.Read(key)
	return string(b), err
}

func (a *conformanceAssets) Exists(key string) bool {
	if path := fixturePath(key); path != "" {
		_, err := fs.Stat(os.DirFS("src"), path)
		return err == nil
	}
	return a.EditorContent.Exists(key)
}
