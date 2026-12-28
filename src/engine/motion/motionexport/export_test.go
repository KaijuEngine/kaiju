package motionexport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/engine/motion"
	"kaijuengine.com/matrix"
)

func destination(t *testing.T) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func TestValidate(t *testing.T) {
	still := Options{Width: 25, Height: 37}
	for _, name := range []string{"", ".", "a/b", "../x.png", "C:x.mp4", `a\b.png`, ".png", "a.png.bak", "clip.mp4", "clip"} {
		if Validate(name, still) == nil {
			t.Errorf("accepted %q", name)
		}
	}
	for _, o := range []Options{
		{Width: 64, Height: 0, FPS: 30, Frames: 1},
		{Width: 64, Height: 4098, FPS: 30, Frames: 1},
		{Width: 64, Height: 64, FPS: 241, Frames: 1},
		{Width: 64, Height: 64, FPS: 30, Frames: 36001},
		{Width: 64, Height: 64, FPS: 30, Frames: 1, Time: math.NaN()},
		{Width: 64, Height: 64, FPS: 30, Frames: 1, Time: math.Inf(1)},
		{Width: 4096, Height: 4096, FPS: 30, Frames: 513},
		{Width: 64, Height: 63, FPS: 30, Frames: 3},
	} {
		if Validate("clip.mp4", o) == nil || Validate("still.png", o) == nil {
			t.Errorf("accepted %+v", o)
		}
	}
}

func TestPNGSequence(t *testing.T) {
	root := destination(t)
	ctx := t.Context()
	var times []float64
	c := motion.New(40, 24).OnFrame(func(c *motion.Canvas, seconds float64) error {
		times = append(times, seconds)
		c.Rect(matrix.Float(seconds)*20, 4, 10, 12).Fill("#FF000080")
		return nil
	})
	o := Options{Width: 80, Height: 64, FPS: 10, Frames: 4, Time: .1}
	if result, err := Write(ctx, c, root, "seq", o); err != nil || result != Result(o) {
		t.Fatalf("sequence: %+v %v", result, err)
	}
	if len(times) != o.Frames {
		t.Fatal(times)
	}
	for i, v := range times {
		if v != o.Time+float64(i)/float64(o.FPS) {
			t.Fatalf("unexpected times %v", times)
		}
	}
	o.Time, o.FPS, o.Frames = times[2], 0, 0
	if result, err := Write(ctx, c, root, "still.png", o); err != nil || result.Frames != 1 {
		t.Fatalf("still: %+v %v", result, err)
	}
	p, err := root.ReadFile("still.png")
	if err != nil {
		t.Fatal(err)
	}
	q, err := root.ReadFile("seq/000002.png")
	if err != nil || !bytes.Equal(p, q) {
		t.Fatalf("still differs from sequence: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(p))
	if err != nil || img.Bounds() != image.Rect(0, 0, 80, 64) {
		t.Fatalf("invalid raster: %v", err)
	}
	_, _, _, edge := img.At(20, 2).RGBA()
	r, _, _, alpha := img.At(20, 20).RGBA()
	if edge != 0 || alpha != 128*257 || alpha != r {
		t.Fatalf("alpha or fitting error: edge=%d red=%d alpha=%d", edge, r, alpha)
	}
	o.Time = 0
	if _, err := Write(ctx, c, root, "still.png", o); !errors.Is(err, os.ErrExist) {
		t.Fatal("expected no overwrite", err)
	}
	if got, err := root.ReadFile("still.png"); err != nil || !bytes.Equal(got, p) {
		t.Fatal("existing output modified", err)
	}
}

func TestRollback(t *testing.T) {
	root := destination(t)
	o := Options{Width: 64, Height: 64, FPS: 10, Frames: 3}
	c := motion.New(64, 64)
	fail := errors.New("rejected")
	if _, err := WriteWithCommit(t.Context(), c, root, "denied", o, func() error { return fail }); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c.OnFrame(func(c *motion.Canvas, t float64) error {
		if t > 0 {
			cancel()
		}
		return nil
	})
	if _, err := Write(ctx, c, root, "cancelled", o); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	c.OnFrame(func(c *motion.Canvas, t float64) error { return fail })
	if _, err := Write(t.Context(), c, root, "bad.png", Options{Width: 16, Height: 16}); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	t.Setenv("KAIJU_FFMPEG", filepath.Join(root.Name(), "missing"))
	if _, err := Write(t.Context(), c, root, "missing.mp4", o); err == nil {
		t.Fatal("expected start error")
	}
	if files, err := os.ReadDir(root.Name()); err != nil || len(files) != 0 {
		t.Fatal("partial outputs", files, err)
	}
}

func TestFFmpeg(t *testing.T) {
	if testing.Short() {
		t.Skip("encodes and decodes two short clips")
	}
	for _, exe := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(exe); err != nil {
			t.Skip(err)
		}
	}
	root := destination(t)
	o := Options{Width: 80, Height: 48, FPS: 24, Frames: 6, Time: .25}
	c := motion.New(80, 48).OnFrame(func(c *motion.Canvas, seconds float64) error {
		if seconds >= .25 && seconds < .375 {
			c.Rect(0, 0, 80, 48).Fill("#FF000080")
		} else {
			c.Rect(0, 0, 80, 48).Fill("#0000FF")
		}
		return nil
	})
	for _, name := range []string{"clip.mp4", "clip.webm", "stream.mp4", "stream.webm"} {
		t.Run(name, func(t *testing.T) {
			ext := filepath.Ext(name)
			codec := map[string]string{".mp4": "h264", ".webm": "vp9"}[ext]
			if strings.HasPrefix(name, "stream") {
				f, err := create(root, name)
				if err != nil {
					t.Fatal(err)
				}
				if err := errors.Join(o.encode(t.Context(), c, f, ext, "ffmpeg", false, func(int) {}), f.Close()); err != nil {
					t.Fatal(err)
				}
			} else if _, err := Write(t.Context(), c, root, name, o); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(root.Name(), name)
			var meta struct {
				Streams []struct {
					Width, Height int
					Codec         string `json:"codec_name"`
					FPS           string `json:"avg_frame_rate"`
				}
			}
			probe, err := exec.CommandContext(t.Context(), "ffprobe", "-v", "error", "-show_streams", "-of", "json", path).CombinedOutput()
			if err != nil || json.Unmarshal(probe, &meta) != nil || len(meta.Streams) != 1 {
				t.Fatalf("ffprobe: %v %s", err, probe)
			}
			s := meta.Streams[0]
			if s.Codec != codec || s.Width != 80 || s.Height != 48 || s.FPS != "24/1" {
				t.Fatalf("unexpected stream %+v", s)
			}
			raw, err := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-i", path, "-fps_mode", "passthrough", "-pix_fmt", "rgb24", "-f", "rawvideo", "pipe:1").Output()
			n := 80 * 48 * 3
			if err != nil || len(raw) != o.Frames*n {
				t.Fatalf("decode: %v, %d bytes", err, len(raw))
			}
			for i := range o.Frames {
				p := raw[i*n : i*n+3]
				if i < 3 && (p[0] < 120 || p[0] > 135 || p[2] > 8) || i >= 3 && (p[2] < 245 || p[0] > 8) {
					t.Errorf("frame %d: unexpected color %v", i, p)
				}
			}
		})
	}
}
