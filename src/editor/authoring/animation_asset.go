package authoring

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring/animationdoc"
	"kaijuengine.com/editor/project"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/systems/animation"
)

// AnimationAsset pairs an editable document with the exact source last read
// from disk. Baseline is immutable and independent of undo/redo history.
type AnimationAsset struct {
	Model    *animationdoc.Document
	ID, Path string
	Baseline []byte
}

func checkAnimationPath(d *Document, file string) error {
	if d == nil || d.Files == nil || d.Cache == nil {
		return errors.New("animation assets require a project")
	}
	if !strings.HasPrefix(file, pfs.ContentFolder+"/") || path.Ext(file) != ".kanim" {
		return errors.New("expected a .kanim file under Content/")
	}
	return db.ValidateSourcePath(d.Files, file)
}

func (d *Document) OpenAnimation(file, id string) (AnimationAsset, error) {
	var a AnimationAsset
	if d == nil || d.Files == nil || d.Cache == nil || (file == "") == (id == "") {
		return a, errors.New("specify one animation source path or asset ID in a project")
	}
	cc, err := d.asset(cmp.Or(file, id), "Animation")
	if err != nil {
		return a, err
	}
	if cc.Virtual || cc.Product != "" || file != "" && cc.Path != file || id != "" && cc.Id() != id {
		return a, errors.New("expected an animation source path or asset ID")
	}
	if err := checkAnimationPath(d, cc.Path); err != nil {
		return a, err
	}
	data, err := d.Files.ReadFile(cc.Path)
	if err != nil {
		return a, err
	}
	model, err := animationdoc.New(data)
	if err != nil {
		return a, err
	}
	return AnimationAsset{Model: model, Path: cc.Path, ID: cc.Id(), Baseline: data}, nil
}

// Save runs under the editor's writer lock or acquires one offline. A new
// asset uses an empty ID. Replacing a source requires both its current ID and
// the original bytes to match, including after a move or external edit.
func (a *AnimationAsset) Save(ctx context.Context, d *Document) (map[string]any, error) {
	if a.Model == nil {
		return nil, errors.New("no animation to save")
	}
	if err := checkAnimationPath(d, a.Path); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	clip := a.Model.Clip()
	if len(clip.Cues) > 0 || slices.ContainsFunc(clip.Tracks, func(t animation.Track) bool { return t.Component != "" }) {
		bindings, err := d.ComponentBindings(ctx)
		if err != nil {
			return nil, err
		}
		if err := project.ValidateAnimationProperties(a.Model.Plan(), bindings.ComponentSchema); err != nil {
			return nil, err
		}
	}
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	out := args{"path": a.Path, "kind": "Animation"}
	data := a.Model.Data()
	if a.ID == "" {
		if err := mcp.BeginCommit(ctx); err != nil {
			return nil, err
		}
		cc, err := db.CreateDocumentAt(d.Files, d.Cache, a.Path, data)
		if err != nil {
			return nil, err
		}
		a.ID = cc.Id()
		out["ids"] = []string{a.ID}
	} else {
		folder := path.Dir(a.Path)
		key := db.ManifestPath(folder)
		d.Files.Lock(key)
		defer d.Files.Unlock(key)
		cc, err := d.Cache.Read(a.ID)
		if err != nil || cc.Path != a.Path || cc.Config.Type != "Animation" {
			return nil, errors.New("animation source moved, reopen it")
		}
		manifest, err := db.ReadManifest(d.Files, folder)
		if err != nil {
			return nil, err
		}
		current, err := d.Files.ReadFile(a.Path)
		if err != nil {
			return nil, err
		}
		if manifest.Files[path.Base(a.Path)].ID != a.ID || !bytes.Equal(current, a.Baseline) {
			return nil, errors.New("animation changed on disk, reopen it or save a copy")
		}
		if err := mcp.BeginCommit(ctx); err != nil {
			return nil, err
		}
		if err := d.Cache.WriteDocument(d.Files, a.ID, data); err != nil {
			return nil, err
		}
		out["updated"] = true
	}
	a.Model.MarkSaved()
	a.Baseline = bytes.Clone(data)
	out["id"], out["revision"] = a.ID, a.Model.Revision()
	return out, nil
}
