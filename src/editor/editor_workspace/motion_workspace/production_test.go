package motion_workspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"kaijuengine.com/engine/motion/motionexport"
)

func TestMotionArtistExport(t *testing.T) {
	root, w, _ := motionFixture(t)
	c := w.comp.Canvas
	c.Rect(0, 0, 1280, 720).ID("rect")
	opt := motionexport.Options{Width: 64, Height: 36, FPS: 10, Frames: 4}
	var progress atomic.Int32
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := renderMotion(ctx, w.document(), c, "cancelled", opt, &progress); r.err == nil {
		t.Fatal("ignored cancellation")
	}
	if _, err := os.Stat(filepath.Join(root, "Motion", "cancelled")); !os.IsNotExist(err) {
		t.Fatal("left partial output", err)
	}
	if r := renderMotion(t.Context(), w.document(), c, "sequence", opt, &progress); r.err != nil || progress.Load() != 4 {
		t.Fatal(r, progress.Load())
	}
	if r := renderMotion(t.Context(), w.document(), c, "sequence", opt, &progress); r.err == nil {
		t.Fatal("replaced existing output")
	}
	if _, err := os.Stat(filepath.Join(root, "Motion", "sequence", "000003.png")); err != nil {
		t.Fatal(err)
	}
	t.Run("decode", func(t *testing.T) {
		for _, exe := range []string{"ffmpeg", "ffprobe"} {
			if _, err := exec.LookPath(exe); err != nil {
				t.Skip(err)
			}
		}
		if r := renderMotion(t.Context(), w.document(), c, "review.mp4", opt, &progress); r.err != nil {
			t.Fatal(r.err)
		}
		r := decodeMotion(t.Context(), w.document(), "review.mp4", .2)
		if r.err != nil || !strings.Contains(r.status, "frame 3 of 4") || r.image.Bounds().Dx() != 512 || r.image.RGBAAt(256, 144).A != 255 {
			t.Fatal(r)
		}
	})
}

func TestMotionLessonAndPreviewIsolation(t *testing.T) {
	_, w, _ := motionFixture(t)
	if err := w.tutorialControl("start", ""); err != nil {
		t.Fatal(err)
	}
	if w.Dirty() {
		t.Fatal("lesson edited the composition")
	}
	if !w.apply(edit{Op: "shape.add", ID: "box", Values: fields{"type": "rect", "x": 10., "width": 20., "height": 20.}}) {
		t.Fatal("add")
	}
	w.selectShapes("box")
	w.advanceLesson()
	w.setAutoKey(true)
	w.advanceLesson()
	w.seek(1)
	w.advanceLesson()
	if w.tutorialState()["step"] != 4 {
		t.Fatal(w.tutorialState())
	}
	before := w.draft
	changes, _, err := w.recordKeys("box", "position", []any{100., 20.}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.previewEdits(changes...); err != nil {
		t.Fatal(err)
	}
	w.advanceLesson()
	if w.draft != before || w.tutorialState()["step"] != 4 || w.comp.Canvas.Find("box") == nil {
		t.Fatal("leaked preview")
	}
	if !w.apply(changes...) {
		t.Fatal("apply")
	}
	w.advanceLesson()
	if w.tutorialState()["step"] != 5 {
		t.Fatal(w.tutorialState())
	}
	w.seek(0)
	w.play()
	w.advanceLesson()
	if w.tutorialState()["step"] != 6 {
		t.Fatal(w.tutorialState())
	}
	if err := w.tutorialControl("next", ""); err != nil || w.tutorialState()["active"] != false {
		t.Fatal(err)
	}
}
