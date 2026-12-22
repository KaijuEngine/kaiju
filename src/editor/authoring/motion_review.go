package authoring

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"kaijuengine.com/engine/motion/motionexport"
)

func (d *Document) OpenMotionVideo(ctx context.Context, name string) (*motionexport.Video, error) {
	root, err := d.motionRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return motionexport.OpenVideo(ctx, root, name)
}

// ListMotion visits the Motion directory only. Its sorted entries let callers
// discover reopenable names even after restarting the editor or MCP session.
func (d *Document) ListMotion(ctx context.Context, offset, limit int) (args, error) {
	if offset < 0 || limit < 1 || limit > 256 {
		return nil, errors.New("motion.list: expected offset >= 0 and limit in 1..256")
	}
	items := []args{}
	result := args{"items": items, "total": 0}
	root, err := d.motionRoot()
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	total := 0
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		file := e.Name()
		name, kind := file, ""
		switch {
		case e.IsDir():
			if _, err := MotionFile(file); err != nil {
				continue
			}
			first, err := root.Lstat(file + "/000000.png")
			if err != nil || !first.Mode().IsRegular() {
				continue
			}
			kind = "sequence"
		case !e.Type().IsRegular():
			continue
		case strings.HasSuffix(file, ".motion.json"):
			name = strings.TrimSuffix(file, ".motion.json")
			if _, err := MotionFile(name); err != nil {
				continue
			}
			kind = "composition"
		default:
			ext := filepath.Ext(file)
			if _, err := MotionFile(strings.TrimSuffix(file, ext)); err != nil {
				continue
			}
			kind = strings.ToLower(strings.TrimPrefix(ext, "."))
			if kind != "png" && kind != "mp4" && kind != "webm" {
				continue
			}
		}
		total++
		if total <= offset || len(items) == limit {
			continue
		}
		item := args{"name": name, "path": MotionDir + "/" + file, "kind": kind}
		if !e.IsDir() {
			info, err := e.Info()
			if err != nil {
				return nil, err
			}
			item["bytes"] = info.Size()
		}
		items = append(items, item)
	}
	result["items"], result["total"] = items, total
	return result, nil
}
