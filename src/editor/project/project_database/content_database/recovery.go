package content_database

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"math/bits"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

// A small difference hash is a ranking signal only. Similar images, especially
// normal maps and placeholders, must never transfer identity automatically.
func differenceHash(root *pfs.FileSystem, path string) *uint64 {
	f, err := root.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil || cfg.Height <= 0 || cfg.Width <= 0 || cfg.Width > (16<<20)/cfg.Height {
		return nil
	}
	if _, err = f.Seek(0, 0); err != nil {
		return nil
	}
	img, _, err := image.Decode(f)
	if err != nil {
		return nil
	}
	bounds := img.Bounds()
	var hash uint64
	for y := range 8 {
		var previous uint32
		for x := range 9 {
			r, g, b, _ := img.At(bounds.Min.X+x*bounds.Dx()/9, bounds.Min.Y+y*bounds.Dy()/8).RGBA()
			value := r*3 + g*6 + b
			if x > 0 {
				hash <<= 1
				if value > previous {
					hash++
				}
			}
			previous = value
		}
	}
	return &hash
}

// Git is optional. Read staged rename pairs without changing the index or
// invoking external diff helpers. Untracked files still get local suggestions.
func gitRename(root *pfs.FileSystem, path string) string {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "diff", "--no-ext-diff", "--no-textconv", "--cached", "--find-renames", "--diff-filter=R", "--name-status", "-z", "--relative", "--", "Content")
	cmd.Dir = root.Name()
	data, err := cmd.Output()
	if err != nil {
		return ""
	}
	fields := bytes.Split(data, []byte{0})
	for len(fields) >= 3 {
		if string(fields[1]) == path {
			return string(fields[2])
		}
		fields = fields[3:]
	}
	return ""
}

func (c *Cache) Suggest(root *pfs.FileSystem, id string) []string {
	old, err := c.Read(id)
	if err != nil || !old.Missing {
		return nil
	}
	gitPath := gitRename(root, old.Path)
	// Other members of the same model import are useful clues after a
	// directory split, even when the texture was re-encoded.
	siblings := map[string]int{}
	if old.Config.LinkedId != "" {
		if group, err := c.ReadLinked(id); err == nil {
			for _, entry := range group {
				if !entry.Missing {
					siblings[filepath.Dir(entry.Path)]++
				}
			}
		}
	}
	scores := map[string]int{}
	var paths []string
	for _, cc := range c.List() {
		if cc.Virtual || cc.Missing || old.Config.Type != cc.Config.Type {
			continue
		}
		score := min(siblings[filepath.Dir(cc.Path)]*5, 20)
		if gitPath == cc.Path {
			score += 100
		}
		if strings.EqualFold(old.Config.Name, cc.Config.Name) {
			score += 30
		}
		if filepath.Dir(cc.Path) == filepath.Dir(old.Path) {
			score += 10
		}
		a, b := c.history[id], c.history[cc.Id()]
		if a.Hash != "" && a.Hash == b.Hash {
			score += 80
		}
		if a.Image != nil && b.Image != nil {
			score += max(0, 24-bits.OnesCount64(*a.Image^*b.Image))
		}
		if score > 0 {
			scores[cc.Path] = score
			paths = append(paths, cc.Path)
		}
	}
	slices.SortFunc(paths, func(a, b string) int {
		if scores[a] != scores[b] {
			return scores[b] - scores[a]
		}
		return strings.Compare(a, b)
	})
	return paths
}

// Change metadata only. An error cannot remove or overwrite either source.
func (c *Cache) Relink(root *pfs.FileSystem, missing, replacement string) error {
	old, err := c.Read(missing)
	if err != nil {
		return err
	}
	next, err := c.Read(replacement)
	if err != nil {
		return err
	}
	if !old.Missing || root.Exists(old.Path) || next.Missing || next.Virtual || !root.FileExists(next.Path) || old.Config.Type != next.Config.Type || next.Config.Export != "" {
		return fmt.Errorf("invalid replacement for %s", old.Path)
	}
	a, b := filepath.Dir(old.Path), filepath.Dir(next.Path)
	m, err := ReadManifest(root, a)
	if err != nil {
		return err
	}
	n := m
	if a != b {
		n, err = ReadManifest(root, b)
		if err != nil {
			return err
		}
	}
	if m.Files[filepath.Base(old.Path)].ID != missing || n.Files[filepath.Base(next.Path)].ID != replacement {
		return fmt.Errorf("folder contents changed")
	}
	delete(m.Files, filepath.Base(old.Path))
	n.Files[filepath.Base(next.Path)] = old.Config
	if a != b {
		if err := WriteManifest(root, b, n); err != nil {
			return err
		}
	}
	if err := WriteManifest(root, a, m); err != nil {
		if a != b {
			n.Files[filepath.Base(next.Path)] = next.Config
			_ = WriteManifest(root, b, n)
		}
		return err
	}
	return nil
}
