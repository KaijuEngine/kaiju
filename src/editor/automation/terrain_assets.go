package automation

import (
	"context"
	"errors"
	"maps"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	db "kaijuengine.com/editor/project/project_database/content_database"
)

// A Content ID survives a move. It is distinct from the document ID used
// to associate published terrain with entities on Stage.
func terrainAsset(d *Document, id string) (db.CachedContent, error) {
	if d == nil || d.Files == nil || d.Cache == nil || id == "" {
		return db.CachedContent{}, errors.New("provide a Terrain asset ID in an open project")
	}
	cc, err := d.Cache.Read(id)
	if err != nil || cc.Missing || cc.Virtual || cc.Product != "" || !cc.MatchesType("Terrain") {
		return db.CachedContent{}, errors.New("expected a saved Terrain asset ID from assets.list")
	}
	return cc, nil
}

func terrainSourceArgs(d *Document, a Args) (Args, error) {
	value, ok := a["assetId"]
	if !ok {
		return a, nil
	}
	if _, ok := a["path"]; ok {
		return nil, errors.New("specify either path or assetId")
	}
	id, _ := value.(string)
	cc, err := terrainAsset(d, id)
	if err != nil {
		return nil, err
	}
	a = maps.Clone(a)
	delete(a, "assetId")
	a["path"] = cc.Path
	return a, nil
}

func includeTerrainAsset(d *Document, out Args) {
	file, _ := out["path"].(string)
	if file != "" && d != nil && d.Cache != nil {
		if cc, err := d.Cache.Resolve(file); err == nil && cc.Path == file && cc.MatchesType("Terrain") {
			out["assetId"] = cc.Id()
		}
	}
}

func organizeTerrainAsset(b *batch, name string, a Args) (any, error) {
	if err := b.independent(); err != nil {
		return nil, err
	}
	key := "folder"
	if name == "assets.rename" {
		key = "name"
	}
	if err := materialOptions(name, a, "id", key); err != nil {
		return nil, err
	}
	target, _ := a[key].(string)
	if target == "" {
		return nil, errors.New("provide a destination " + key)
	}
	id, _ := a["id"].(string)
	before, err := terrainAsset(b.doc, id)
	if err != nil {
		return nil, err
	}
	b.write = func(ctx context.Context, d *Document) (Args, error) {
		if !b.live {
			release, err := authoring.AcquireEditorLock(d.Files.Root.Name())
			if err != nil {
				return nil, err
			}
			defer release()
		}
		cc, err := terrainAsset(d, id)
		if err != nil || before.Path != cc.Path {
			return nil, errors.New("terrain asset moved, inspect again")
		}
		if err := mcp.BeginCommit(ctx); err != nil {
			return nil, err
		}
		if name == "assets.move" {
			cc, err = d.Cache.Move(id, target, d.Files)
		} else {
			cc, err = d.Cache.Rename(id, target, d.Files)
		}
		if err != nil {
			return nil, err
		}
		return Args{"id": id, "kind": "Terrain", "path": cc.Path, "name": cc.Config.Name, "renamed": true}, nil
	}
	return true, nil
}
