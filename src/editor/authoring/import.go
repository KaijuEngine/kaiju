package authoring

import (
	"context"
	"errors"
	"fmt"

	db "kaijuengine.com/editor/project/project_database/content_database"
)

func (d *Document) prepareImport(ctx context.Context, a args) (*db.ProjectImport, error) {
	if d.Files == nil || d.Cache == nil {
		return nil, errors.New("project assets unavailable")
	}
	for key, v := range a {
		if key == "metadata" {
			if _, ok := v.(bool); !ok {
				return nil, errors.New("metadata must be boolean")
			}
			continue
		}
		if key != "source" && key != "path" && key != "revision" {
			return nil, fmt.Errorf("unknown import option %q", key)
		}
		if _, ok := v.(string); !ok {
			return nil, fmt.Errorf("%s must be a string", key)
		}
	}
	source, _ := a["source"].(string)
	dest, _ := a["path"].(string)
	p, err := db.PlanProjectImportContext(ctx, d.Files, source, dest)
	if err != nil {
		return nil, err
	}
	if rev, ok := a["revision"]; ok && rev != p.Revision {
		return nil, errors.New("import inputs changed, plan the import again")
	}
	if p.Kind == "Html" || p.Kind == "Css" {
		if err := validateUIPath(d, p.Path); err != nil {
			return nil, err
		}
		if p.Size > maxUISource {
			return nil, errors.New("UI source exceeds 256 KiB")
		}
		if _, err := validateUISource(d, p.Path, p.SourceText()); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// PlanImport checks source paths, size, companion references and conflicts.
// It never creates a cache folder, takes a write lock or runs converters.
func (d *Document) PlanImport(a args) (args, error) {
	return d.PlanImportContext(context.Background(), a)
}

func (d *Document) PlanImportContext(ctx context.Context, a args) (args, error) {
	p, err := d.prepareImport(ctx, a)
	if err != nil {
		return nil, err
	}
	result := args{"source": p.Source, "path": p.Path, "kind": p.Kind, "size": p.Size, "dependencies": p.Dependencies, "revision": p.Revision}
	if a["metadata"] == true {
		result["metadata"], err = d.previewModelMetadata(ctx, p)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

// ImportAsset is invoked at commit after the session grants save access.
// The live adapter already owns the project lock for the editor lifetime.
func (d *Document) ImportAsset(ctx context.Context, a args) (args, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	plan, err := d.prepareImport(ctx, a)
	if err != nil {
		return nil, err
	}
	var metadata args
	if a["metadata"] == true {
		metadata, err = d.previewModelMetadata(ctx, plan)
		if err != nil {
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
	entries, err := plan.Commit(ctx, d.Cache)
	if err != nil {
		return nil, err
	}
	result := assetInfo(entries[0])
	if metadata != nil {
		result["metadata"] = metadata
	}
	ids := make([]string, len(entries))
	for i, e := range entries {
		ids[i] = e.Id()
	}
	result["ids"] = ids
	result["dependencies"] = plan.Dependencies
	result["size"] = plan.Size
	if m := entries[0].Config.Mesh; m != nil {
		result["mesh"] = m
	}
	return result, nil
}
