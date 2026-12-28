package motionexport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Video describes an actual constant-rate Motion export. Probe and decode
// use the same open file, even if another process replaces its path.
type Video struct {
	file                       *os.File
	Codec                      string
	Width, Height, Frames, FPS int
	Bytes                      int64
}

func (v *Video) Close() error { return v.file.Close() }

func (v *Video) Duration() float64 { return float64(v.Frames) / float64(v.FPS) }

// OpenVideo verifies the decoded frame count rather than trusting the
// requested export settings or container header. The caller must Close it.
func OpenVideo(ctx context.Context, root *os.Root, name string) (*Video, error) {
	ext := strings.ToLower(filepath.Ext(name))
	if !filename.MatchString(name) || !filepath.IsLocal(name) || (ext != ".mp4" && ext != ".webm") {
		return nil, errors.New("motion review: expected a local .mp4 or .webm export name")
	}
	stat, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !stat.Mode().IsRegular() || stat.Size() == 0 {
		return nil, errors.New("motion review: expected a nonempty regular file")
	}
	file, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	v := &Video{file: file, Bytes: stat.Size(), Codec: "h264"}
	if ext == ".webm" {
		v.Codec = "vp9"
	}
	if err := v.probe(ctx); err != nil {
		file.Close()
		return nil, err
	}
	return v, nil
}

// Restrict demuxing to the selected container, codec and inherited file.
// Older FFmpeg releases used pipe for the engine's streaming exports.
func (v *Video) run(ctx context.Context, tool string, dst io.Writer, options ...string) error {
	exe := os.Getenv("KAIJU_" + strings.ToUpper(tool))
	if exe == "" {
		exe = tool
	}
	format := "mov"
	if v.Codec == "vp9" {
		format = "matroska"
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for _, protocol := range []string{"fd", "pipe"} {
		if _, err := v.file.Seek(0, io.SeekStart); err != nil {
			return err
		}
		args := []string{"-v", "error", "-protocol_whitelist", protocol, "-max_alloc", "134217728", "-max_pixels", "16777216",
			"-codec_whitelist", v.Codec, "-threads", "4", "-f", format}
		if tool == "ffmpeg" {
			args = append(args, "-nostdin", "-xerror")
		}
		args = append(args, "-i", protocol+":")
		cmd := exec.CommandContext(ctx, exe, append(args, options...)...)
		var log diagnostics
		cmd.Stdin, cmd.Stdout, cmd.Stderr = v.file, dst, &log
		cmd.WaitDelay = 2 * time.Second
		err := cmd.Run()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil && protocol == "fd" && strings.Contains(log.String(), "Protocol not found") {
			continue
		}
		if err != nil {
			return fmt.Errorf("motion review: %s: %w %s", tool, err, log.String())
		}
		if log.Len() > 0 {
			return fmt.Errorf("motion review: %s: %s", tool, log.String())
		}
		return nil
	}
	return errors.New("motion review: no supported FFmpeg input protocol")
}

func (v *Video) probe(ctx context.Context) error {
	var out diagnostics
	err := v.run(ctx, "ffprobe", &out, "-select_streams", "v:0", "-count_frames", "-show_entries",
		"stream=codec_name,width,height,avg_frame_rate,nb_read_frames", "-of", "json")
	if err != nil {
		return err
	}
	var data struct {
		Streams []struct {
			Width, Height int
			Codec         string `json:"codec_name"`
			Rate          string `json:"avg_frame_rate"`
			Count         string `json:"nb_read_frames"`
		}
	}
	if err := json.Unmarshal([]byte(out.String()), &data); err != nil || len(data.Streams) != 1 {
		return errors.New("motion review: expected one video stream")
	}
	s := data.Streams[0]
	if s.Codec != v.Codec || !strings.HasSuffix(s.Rate, "/1") {
		return errors.New("motion review: expected a Motion export with integer frame rate")
	}
	v.FPS, _ = strconv.Atoi(strings.TrimSuffix(s.Rate, "/1"))
	v.Frames, _ = strconv.Atoi(s.Count)
	v.Width, v.Height = s.Width, s.Height
	return Validate(filepath.Base(v.file.Name()), Options{Width: v.Width, Height: v.Height, FPS: v.FPS, Frames: v.Frames})
}

// Frame is sampled at Index/FPS seconds after the start of the exported file.
type Frame struct {
	Index int
	Image *image.RGBA
}

// Decode selects the frame visible at each requested second. Decode distant
// frames in one pass, preserving duplicates and the caller's original order.
func (v *Video) Decode(ctx context.Context, times []float64, w, h int) ([]Frame, error) {
	if len(times) < 1 || len(times) > 16 || w < 1 || h < 1 || w > 4096 || h > 4096 || w*h*len(times) > 4096*4096 {
		return nil, errors.New("motion review: expected 1..16 frames within a 4096x4096 sheet")
	}
	frames := make([]Frame, len(times))
	indices := make([]int, len(times))
	for i, t := range times {
		if !(t >= 0 && t < v.Duration()) {
			return nil, fmt.Errorf("motion review: time[%d] must be in [0,%g)", i+1, v.Duration())
		}
		// Compare frame starts directly. Multiplying a timestamp such as
		// 123/60 by the rate can round to the wrong side of the boundary.
		index := sort.Search(v.Frames, func(n int) bool {
			return float64(n)/float64(v.FPS) > t
		}) - 1
		indices[i], frames[i].Index = index, index
	}
	slices.Sort(indices)
	indices = slices.Compact(indices)
	tests := make([]string, len(indices))
	for i, n := range indices {
		tests[i] = fmt.Sprintf("eq(n\\,%d)", n)
	}
	filter := "select=" + strings.Join(tests, "+") + fmt.Sprintf(",scale=%d:%d:force_original_aspect_ratio=decrease,pad=%d:%d:(ow-iw)/2:(oh-ih)/2", w, h, w, h)
	// Review returns a packed sequence. Close gaps left by select so the
	// raw video output cannot repeat a frame to fill the skipped time.
	filter += fmt.Sprintf(",setpts=N/(%d*TB)", v.FPS)
	pixels := make([]byte, w*h*4*len(indices))
	dst := frameBuffer{data: pixels}
	err := v.run(ctx, "ffmpeg", &dst, "-map", "0:v:0", "-vf", filter, "-r", strconv.Itoa(v.FPS), "-frames:v", strconv.Itoa(len(indices)),
		"-pix_fmt", "rgba", "-f", "rawvideo", "pipe:1")
	if err != nil {
		return nil, err
	}
	if len(dst.data) != 0 {
		return nil, errors.New("motion review: missing video frames")
	}
	for i, f := range frames {
		j, _ := slices.BinarySearch(indices, f.Index)
		offset := j * w * h * 4
		frames[i].Image = &image.RGBA{Pix: pixels[offset : offset+w*h*4], Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	}
	return frames, nil
}

type frameBuffer struct{ data []byte }

func (b *frameBuffer) Write(p []byte) (int, error) {
	n := copy(b.data, p)
	b.data = b.data[n:]
	if n != len(p) {
		return n, io.ErrShortWrite
	}
	return n, nil
}
