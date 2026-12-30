package motionexport

import (
	"context"
	"errors"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/motion"
)

func requireVideoReviewTools(t *testing.T) {
	t.Helper()
	if testing.Short() {
		t.Skip("encodes and decodes video")
	}
	for _, exe := range []string{"ffprobe", "ffmpeg"} {
		if _, err := exec.LookPath(exe); err != nil {
			t.Skip(err)
		}
	}
}

func TestVideoReview(t *testing.T) {
	requireVideoReviewTools(t)
	c := motion.New(96, 64).OnFrame(func(c *motion.Canvas, seconds float64) error {
		if seconds < .1 {
			c.Rect(0, 0, 96, 64).Fill("#FF0000")
		} else {
			c.Rect(0, 0, 96, 64).Fill("#00FF00")
		}
		return nil
	})
	root := destination(t)
	for _, name := range []string{"clip.mp4", "clip.webm"} {
		t.Run(name, func(t *testing.T) {
			opts := Options{Width: 96, Height: 64, FPS: 30, Frames: 6}
			if _, err := Write(t.Context(), c, root, name, opts); err != nil {
				t.Fatal(err)
			}
			video, err := OpenVideo(t.Context(), root, name)
			if err != nil {
				t.Fatal(err)
			}
			defer video.Close()
			if video.FPS != 30 || video.Frames != 6 || video.Width != 96 || video.Height != 64 || video.Duration() != .2 || video.Bytes < 1 {
				t.Fatal(video)
			}
			frames, err := video.Decode(t.Context(), []float64{.1, 0, .199, math.Nextafter(.1, 0), 0}, 96, 64)
			if err != nil {
				t.Fatal(err)
			}
			for i, want := range []int{3, 0, 5, 2, 0} {
				px := frames[i].Image.RGBAAt(48, 32)
				if frames[i].Index != want || px.A != 255 || (want >= 3 && px.G < 245) || (want < 3 && px.R < 245) {
					t.Errorf("frame %d, index %d color %#v", i, frames[i].Index, px)
				}
			}
			for _, times := range [][]float64{nil, {-1}, {.2}, make([]float64, 17)} {
				if _, err := video.Decode(t.Context(), times, 96, 64); err == nil {
					t.Errorf("accepted %v", times)
				}
			}
			if _, err := video.Decode(t.Context(), []float64{0, .1}, 4096, 4096); err == nil {
				t.Fatal("accepted oversized output")
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := video.Decode(ctx, []float64{0}, 96, 64); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
		})
	}
}

func TestVideoReviewSparseFrames(t *testing.T) {
	requireVideoReviewTools(t)
	const fps = 30
	// Only the requested frames have color. An adjacent frame or a repeat
	// inserted by FFmpeg to fill a timestamp gap must fail the pixel check.
	c := motion.New(64, 48).OnFrame(func(c *motion.Canvas, seconds float64) error {
		fill := "#000000"
		switch int(math.Round(seconds * fps)) {
		case 2:
			fill = "#FF0000"
		case 45:
			fill = "#00FF00"
		case 90:
			fill = "#0000FF"
		}
		c.Rect(0, 0, 64, 48).Fill(fill)
		return nil
	})
	root := destination(t)
	for _, name := range []string{"sparse.mp4", "sparse.webm"} {
		t.Run(name, func(t *testing.T) {
			opts := Options{Width: 64, Height: 48, FPS: fps, Frames: 96}
			if _, err := Write(t.Context(), c, root, name, opts); err != nil {
				t.Fatal(err)
			}
			video, err := OpenVideo(t.Context(), root, name)
			if err != nil {
				t.Fatal(err)
			}
			defer video.Close()
			want := []int{90, 2, 45, 90}
			times := make([]float64, len(want))
			for i, index := range want {
				times[i] = float64(index) / fps
			}
			frames, err := video.Decode(t.Context(), times, 64, 48)
			if err != nil {
				t.Fatal(err)
			}
			if len(frames) != len(want) {
				t.Fatalf("got %d frames, want %d", len(frames), len(want))
			}
			for i, index := range want {
				px := frames[i].Image.RGBAAt(32, 24)
				if frames[i].Index != index || (index == 2 && px.R < 245) ||
					(index == 45 && px.G < 245) || (index == 90 && px.B < 245) {
					t.Errorf("sample %d: want frame %d, got index %d with color %#v", i, index, frames[i].Index, px)
				}
			}
		})
	}
}

func TestReviewPaths(t *testing.T) {
	root := destination(t)
	dir := root.Name()
	if err := root.Mkdir("dir.mp4", 0700); err != nil {
		t.Fatal(err)
	}
	if err := root.WriteFile("junk.mp4", []byte("not a video"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("junk.mp4", filepath.Join(dir, "link.mp4")); err == nil {
		if _, err := OpenVideo(t.Context(), root, "link.mp4"); err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"../x.mp4", "folder/clip.webm", "../junk.mp4", "pipe:0", "C:clip.mp4", "t.png", "dir.mp4", "junk.mp4"} {
		if _, err := OpenVideo(t.Context(), root, name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
}
