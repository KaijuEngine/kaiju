package authoring

import (
	"context"
	"errors"
	"fmt"
	"path"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	response "kaijuengine.com/engine_entity_data/engine_entity_data_material"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// BakeRVT runs on the editor thread. Snapshot live writers only after the
// script has succeeded and the adapter has rechecked the project/save grant.
// Clearing the product also works after its volume was removed from Stage.
func (d *Document) BakeRVT(ctx context.Context, h *engine.Host, id, revision string, levels int) (args, error) {
	if id == "" || revision == "" {
		return nil, errors.New("provide a saved RVT ID and revision")
	}
	if levels < 0 || levels > 6 {
		return nil, errors.New("choose 1 to 6 low mips or zero to clear")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	initial, err := d.OpenRVT("", id)
	if err != nil {
		return nil, err
	}
	if initial.Revision != revision {
		return nil, errors.New("RVT changed, reopen before baking")
	}
	var data []byte
	if levels > 0 {
		if h == nil || h.AssetDatabase() == nil {
			return nil, errors.New("open a Stage with an active RVT volume first")
		}
		cfg, err := vt.ReadRVT(id, h.AssetDatabase())
		if err != nil || cfg != initial.Settings {
			return nil, errors.New("reload the RVT asset in Stage before baking")
		}
		data, err = response.BakeRVT(h, id, levels)
		if err != nil {
			return nil, err
		}
	}
	key := db.ManifestPath(path.Dir(initial.Path))
	d.Files.Lock(key)
	defer d.Files.Unlock(key)
	current, err := d.OpenRVT("", id)
	if err != nil || current.Path != initial.Path || current.Revision != revision {
		return nil, errors.New("RVT moved or changed, reopen before baking")
	}
	previous, err := db.ReadRVTBake(d.Files, id)
	if err != nil {
		return nil, err
	}
	raw, err := d.Files.ReadFile(initial.Path)
	if err != nil {
		return nil, err
	}
	if rvtRevision(raw, previous) != revision {
		return nil, errors.New("RVT changed, reopen before baking")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := db.WriteRVTBake(d.Files, id, data); err != nil {
		return nil, err
	}
	if _, live := response.RVTStats(h, id); live {
		if err := response.SetRVTBake(h, id, data); err != nil {
			return nil, errors.Join(fmt.Errorf("activate RVT low mips: %w", err), db.WriteRVTBake(d.Files, id, previous))
		}
	}
	return args{"kind": "RVT", "id": id, "revision": rvtRevision(raw, data), "bakedLevels": levels, "bakedBytes": len(data)}, nil
}
