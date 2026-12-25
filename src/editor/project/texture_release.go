// Copyright (c) 2015-present Brent Farris. MIT License.

package project

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"kaijuengine.com/editor/project/compression"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/assets/content_archive"
	"kaijuengine.com/rendering/textures"
)

var webTexturePart = regexp.MustCompile(`^textures-(bc7|astc|fallback)\.dat(\.[0-9]{3,})?\.gz$`)

func (p *Project) prepareTextures(files []content_archive.SourceContent, assets []db.CachedContent, target archiveTarget, webTextures []int, out string) error {
	root := p.FileSystem()
	policy, err := compression.Load(root)
	if err != nil {
		return err
	}
	platform := target.platform
	if target.web {
		platform = "web"
	} else if platform == "" {
		platform = runtime.GOOS
	}
	_, sdkErr := root.ReadEngineFile("rendering/textures/blocks.go")
	// Older SDKs can still read raster candidates. Never send them a
	// cooked block chain or a base-only raster envelope.
	uses := compression.Uses(root, p.CacheDatabase().List())
	sources := map[string]db.CachedContent{}
	for _, a := range assets {
		if a.Config.Type == "Texture" {
			sources[a.Id()] = a
		}
	}
	var stock []int
	for _, i := range webTextures {
		if _, ok := sources[files[i].Key]; !ok {
			stock = append(stock, i)
		}
	}
	if len(stock) > 0 {
		cookWebTextures(files, stock)
	}
	reports := make([]compression.Report, len(files))
	failures := make([]error, len(files))
	jobs := make(chan int)
	var group sync.WaitGroup
	for range min(3, runtime.GOMAXPROCS(0)) {
		group.Go(func() {
			for i := range jobs {
				f := &files[i]
				a := sources[f.Key]
				raw, err := root.ReadFile(a.ContentPath())
				if err != nil {
					failures[i] = err
					continue
				}
				r := compression.Inspect(a, policy, platform, uses[f.Key], raw)
				r, result, err := compression.Cached(context.Background(), root, r, raw, sdkErr == nil)
				if err != nil {
					failures[i] = err
					continue
				}
				if r.Encoding != "original" {
					f.RawData = result
				}
				reports[i] = r
			}
		})
	}
	for i, f := range files {
		if _, ok := sources[f.Key]; ok {
			jobs <- i
		}
	}
	close(jobs)
	group.Wait()
	var packed []int
	var input, output, originalGPU, gpu, review int64
	for i, r := range reports {
		if failures[i] != nil {
			return fmt.Errorf("texture %s: %w", files[i].Key, failures[i])
		}
		if r.Encoding == "portable" {
			packed = append(packed, i)
		}
		if r.Review {
			review++
		}
		input += int64(r.Input)
		output += int64(r.Output)
		originalGPU += int64(r.OriginalGPU)
		gpu += int64(r.GPU)
	}
	if input > 0 {
		slog.Info("Texture release", "target", platform, "sources", len(sources), "blocks", len(packed), "needsReview", review, "input", input, "output", output, "estimatedOriginalGPU", originalGPU, "estimatedGPU", gpu)
	}
	if len(packed) > 0 && target.web && target.variants != nil && policy.Resolve(db.CachedContent{}, "web").Values["delivery"] == "specialized" {
		return p.writeTexturePacks(files, packed, filepath.Dir(out), target.variants)
	}
	return nil
}

// Keep the common archive independent of adapter choice. Its indexed
// placeholder keys are overlaid by a single separately downloaded pack.
func (p *Project) writeTexturePacks(files []content_archive.SourceContent, indices []int, dir string, parts *[]webPart) error {
	for kind, name := range []string{"fallback", "bc7", "astc"} {
		tmp := filepath.Join(dir, "textures-"+name)
		if err := os.Mkdir(tmp, 0755); err != nil {
			return err
		}
		set := make([]content_archive.SourceContent, 0, len(indices))
		for _, i := range indices {
			f := files[i]
			c, err := textures.ParseBlocks(f.RawData)
			if err != nil {
				return err
			}
			if kind != 0 {
				f.RawData = c.Encode(byte(kind))
			}
			set = append(set, f)
		}
		if err := content_archive.CreateArchiveFromFiles(nil, filepath.Join(tmp, "game.dat"), set, []byte(p.Settings.ArchiveEncryptionKey)); err != nil {
			return err
		}
		chunks, err := splitWebArchive(tmp, p.Settings.EffectiveWebChunkSizeMB())
		if err != nil {
			return err
		}
		for _, part := range chunks {
			dest := "textures-" + name + strings.TrimPrefix(part.Name, "game")
			if err = os.Rename(filepath.Join(tmp, part.Name), filepath.Join(dir, dest)); err != nil {
				return err
			}
			*parts = append(*parts, webPart{dest, part.Bytes})
		}
	}
	for _, i := range indices {
		files[i].RawData = []byte{0}
	}
	return nil
}
