package integration_testing

import (
	"errors"
	"image"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/integration_testing/nescase"
	"path/filepath"
	"testing"
)

func TestNESCaseLoadsRequestedHTML(t *testing.T) {
	db := assets.NewMockDB(map[string][]byte{"requested.html": []byte(`<button id="requested">Requested</button>`), "nes.css": []byte(`button{color:red}`), "unrelated.html": []byte(`WRONG ATLAS`)})
	html, css, err := loadNESInputs(db, nescase.Manifest{Stylesheet: "nes.css"}, nescase.Case{HTML: "requested.html"})
	if err != nil {
		t.Fatal(err)
	}
	if string(html) != `<button id="requested">Requested</button>` || string(css) != `button{color:red}` {
		t.Fatalf("wrong source: HTML=%s CSS=%s", html, css)
	}
}

func TestNESEmptyCaptureFailsWithoutPanic(t *testing.T) {
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("nil GPU image panicked instead of an error: %v", p)
		}
	}()
	if e := saveNESScreenshot(filepath.Join(t.TempDir(), "image.png"), func() (image.Image, error) { return nil, nil }); e == nil {
		t.Fatal("nil GPU image accepted")
	}
}
func TestNESCaptureFailureFailsRun(t *testing.T) {
	boom := errors.New("injected GPU capture failure")
	if err := saveNESScreenshot(filepath.Join(t.TempDir(), "shot.png"), func() (image.Image, error) { return nil, boom }); !errors.Is(err, boom) {
		t.Fatalf("capture error swallowed: %v", err)
	}
	if err := saveNESScreenshot(t.TempDir(), func() (image.Image, error) { return image.NewRGBA(image.Rect(0, 0, 2, 2)), nil }); err == nil {
		t.Fatal("unwritable PNG destination accepted")
	}
}
