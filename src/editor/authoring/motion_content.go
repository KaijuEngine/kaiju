package authoring

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"kaijuengine.com/editor/project"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/motion/motiondoc"
)

// MotionSource identifies a saved baseline. Draft revisions can change many
// times independently of this revision before a save.
type MotionSource struct{ ID, Path, Revision string }

func checkMotionPath(d *Document, file string) error {
	if d == nil || d.Files == nil || d.Cache == nil {
		return errors.New("motion assets require a project")
	}
	if !strings.HasPrefix(file, pfs.ContentFolder+"/") || path.Ext(file) != ".kmotion" {
		return errors.New("expected a .kmotion path under Content/")
	}
	return db.ValidateSourcePath(d.Files, file)
}

func (d *Document) OpenMotionAsset(file, id string) (MotionSource, motiondoc.Document, error) {
	var src MotionSource
	if (file == "") == (id == "") {
		return src, nil, errors.New("expected a Motion path or ID")
	}
	key := file
	if id != "" {
		key = id
	}
	cc, err := d.asset(key, "Motion")
	if err != nil {
		return src, nil, err
	}
	if cc.Virtual || cc.Product != "" || file != "" && cc.Path != file || id != "" && cc.Id() != id {
		return src, nil, errors.New("expected exact Motion path or ID")
	}
	if err = checkMotionPath(d, cc.Path); err != nil {
		return src, nil, err
	}
	f, err := d.Files.Open(cc.Path)
	if err != nil {
		return src, nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, (8<<20)+1))
	if err != nil {
		return src, nil, err
	}
	doc, err := motiondoc.Decode(raw)
	if err != nil {
		return src, nil, err
	}
	if _, ok := doc["version"]; !ok {
		return src, nil, errors.New("expected a versioned .kmotion document")
	}
	return MotionSource{cc.Id(), cc.Path, fmt.Sprintf("%x", sha256.Sum256(raw))}, doc, nil
}

// SaveMotionAsset is called only at Content commit. A new path is always
// create-only. Updating requires the original manifest identity and bytes.
func (d *Document) SaveMotionAsset(ctx context.Context, src MotionSource, data []byte) (args, error) {
	if err := checkMotionPath(d, src.Path); err != nil {
		return nil, err
	}
	if (src.ID == "") != (src.Revision == "") {
		return nil, errors.New("updating Motion requires an opened asset and its revision")
	}
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	sources := project.MotionSources{Files: d.Files, Index: d.Cache}
	comp, err := sources.Compile(data, nil)
	if err != nil {
		return nil, err
	}
	comp.Canvas.Close()
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	out := args{"path": src.Path, "kind": "Motion", "revision": fmt.Sprintf("%x", sha256.Sum256(data))}
	if src.ID == "" {
		cc, err := db.CreateDocumentAt(d.Files, d.Cache, src.Path, data)
		if err != nil {
			return nil, err
		}
		out["id"], out["ids"] = cc.Id(), []string{cc.Id()}
		return out, nil
	}
	if slices.Contains(sources.Inputs, src.ID) {
		return nil, errors.New("cyclic Motion reference")
	}
	dir := path.Dir(src.Path)
	key := db.ManifestPath(dir)
	d.Files.Lock(key)
	defer d.Files.Unlock(key)
	manifest, err := db.ReadManifest(d.Files, dir)
	if err != nil {
		return nil, err
	}
	current, _, err := d.OpenMotionAsset("", src.ID)
	if err != nil || current != src || manifest.Files[path.Base(src.Path)].ID != src.ID {
		return nil, errors.New("Motion source changed or moved, reopen before saving")
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = d.Cache.WriteDocument(d.Files, src.ID, data); err != nil {
		return nil, err
	}
	out["id"], out["updated"] = src.ID, true
	return out, nil
}
