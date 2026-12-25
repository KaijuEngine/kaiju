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

	"kaijuengine.com/editor/project/compression"
	"kaijuengine.com/engine/assets/content_archive"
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

func smallerWebTexture(exe string, raw []byte, mask bool) []byte {
	return compression.SmallerWebTexture(context.Background(), exe, raw, mask)
}
