// Copyright (c) 2015-present Brent Farris. MIT License.

package project

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/rendering/textures"
)

// Use the same optional FFmpeg installation as video export. Never change
// imported assets or require a codec on the web server.
func cookWebTextures(files []content_archive.SourceContent, indices []int) {
	tool := os.Getenv("KAIJU_FFMPEG")
	if tool == "" {
		tool = "ffmpeg"
	}
	exe, err := exec.LookPath(tool)
	if err != nil {
		slog.Info("Web export keeping original textures (FFmpeg unavailable)")
		return
	}
	// Bound the number of simultaneous full-resolution decodes.
	jobs := make(chan int)
	var wg sync.WaitGroup
	for range min(6, runtime.GOMAXPROCS(0), len(indices)) {
		wg.Go(func() {
			for i := range jobs {
				f := &files[i]
				if raw, err := os.ReadFile(f.FullPath); err == nil {
					if strings.HasSuffix(f.Key, ".strikes.zip") {
						f.RawData = smallerWebStrikes(exe, raw)
					} else {
						f.RawData = smallerWebTexture(exe, raw, false)
					}
				}
			}
		})
	}
	for _, i := range indices {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	count := 0
	for _, i := range indices {
		if files[i].RawData != nil {
			count++
		}
	}
	slog.Info("Losslessly optimized web textures and fonts", "converted", count, "total", len(indices))
}

// Keep all sizes and copy metrics verbatim. Only replace smaller, verified
// coverage masks, leaving the regular font cache and layout unchanged.
func smallerWebStrikes(exe string, raw []byte) []byte {
	src, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	dst := zip.NewWriter(&buf)
	for _, f := range src.File {
		if size, ok := strings.CutSuffix(f.Name, ".png"); ok && f.UncompressedSize64 <= 64<<20 {
			r, err := f.Open()
			if err != nil {
				return nil
			}
			data, err := io.ReadAll(r)
			r.Close()
			if err != nil {
				return nil
			}
			if encoded := smallerWebTexture(exe, data, true); encoded != nil && uint64(len(encoded)) < f.CompressedSize64 {
				w, err := dst.CreateHeader(&zip.FileHeader{Name: size + ".webp", Method: zip.Store})
				if err != nil {
					return nil
				}
				if _, err = w.Write(encoded); err != nil {
					return nil
				}
				continue
			}
		}
		if dst.Copy(f) != nil {
			return nil
		}
	}
	if dst.Close() != nil || buf.Len() >= len(raw) {
		return nil
	}
	return buf.Bytes()
}

// Return nil to retain the original. Never quantize 16-bit sources or
// change grayscale storage. Verify straight RGBA including RGB at alpha zero
// because material data maps can use all four channels independently.
func smallerWebTexture(exe string, raw []byte, mask bool) []byte {
	if len(raw) < 1024 || !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) || raw[24] != 8 {
		return nil
	}
	if mask && raw[25] != 0 || !mask && raw[25] != 2 && raw[25] != 6 {
		return nil
	}
	before, err := textures.ReadDataPNG(raw)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-nostdin", "-loglevel", "error", "-threads", "1", "-filter_threads", "1",
		"-f", "image2pipe", "-c:v", "png", "-i", "pipe:0", "-frames:v", "1",
		"-pix_fmt", "bgra", "-c:v", "libwebp", "-lossless", "1", "-f", "webp", "pipe:1")
	hideEncoderWindow(cmd)
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	if err != nil || len(out) >= len(raw) || len(out) < 16 || string(out[12:16]) != "VP8L" {
		return nil
	}
	after, err := textures.ReadDataPNG(out)
	if err != nil || before.Width != after.Width || before.Height != after.Height || !bytes.Equal(before.Mem, after.Mem) {
		return nil
	}
	return out
}
