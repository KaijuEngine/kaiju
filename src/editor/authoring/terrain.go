package authoring

import (
	"errors"
	"fmt"
	"path"
	"strings"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/terrain"
	"kaijuengine.com/engine_entity_data/content_id"
	"kaijuengine.com/matrix"
)

// One loaded model per script snapshot keeps tight placement loops cheap
// without retaining all queried terrain assets across unrelated requests.
type terrainReader struct {
	id    string
	model *terrain.Terrain
}

func (d *Document) terrainAsset(key string) (db.CachedContent, *matrix.Transform, error) {
	cc, err := d.asset(key, "Terrain")
	if err == nil {
		return cc, nil, nil
	}
	l, findErr := d.find(key)
	if findErr != nil {
		return cc, nil, fmt.Errorf("unknown terrain %q", key)
	}
	for _, b := range l.get().DataBinding {
		if componentNames[b.RegistraionKey] != "terrain" {
			continue
		}
		var id string
		switch v := b.Fields["Id"].(type) {
		case content_id.Terrain:
			id = string(v)
		case string:
			id = v
		}
		cc, err = d.asset(id, "Terrain")
		if err != nil {
			return cc, nil, err
		}
		return cc, l.transform(), nil
	}
	return cc, nil, fmt.Errorf("entity %q has no terrain component", key)
}

func (d *Document) sampleTerrain(key string, a args) (args, error) {
	if d.Files == nil {
		return nil, errors.New("terrain sampling requires project files")
	}
	x, err := number(a["x"])
	if err != nil {
		return nil, fmt.Errorf("x: %w", err)
	}
	z, err := number(a["z"])
	if err != nil {
		return nil, fmt.Errorf("z: %w", err)
	}
	cc, transform, err := d.terrainAsset(key)
	if err != nil {
		return nil, err
	}
	if d.sample == nil || d.sample.id != cc.Id() {
		if cc.Product == "" && !strings.EqualFold(path.Ext(cc.Path), ".terrain") {
			return nil, errors.New("raw heightmaps require a processed terrain asset")
		}
		raw, err := d.Files.ReadFile(cc.ContentPath())
		if err != nil {
			return nil, err
		}
		asset, err := terrain.DeserializeAsset(raw)
		if err != nil {
			return nil, err
		}
		model, err := terrain.NewModelFromAsset(asset)
		if err != nil {
			return nil, err
		}
		d.sample = &terrainReader{cc.Id(), model}
	}
	model := d.sample.model
	point := matrix.NewVec3(x, 0, z)
	if transform != nil {
		point = transform.InverseWorldMatrix().TransformPoint(point)
		if point.IsNaN() || point.IsInf(0) {
			return nil, errors.New("singular terrain transform")
		}
	}
	local := point.XZ()
	point.SetY(model.HeightAtLocal(local))
	if transform != nil {
		point = transform.WorldMatrix().TransformPoint(point)
	}
	layers := make([]string, model.LayerCount())
	weights := make([]matrix.Float, len(layers))
	for i := range layers {
		layers[i] = model.LayerSet.Layers[i].Name
		weights[i] = model.SampleLayerWeightAtLocal(i, local)
	}
	size := model.Config.WorldSize
	inside := matrix.Abs(local.X()) <= size.X()/2 && matrix.Abs(local.Y()) <= size.Y()/2
	return args{"id": cc.Id(), "height": point.Y(), "position": point, "layers": layers, "weights": weights, "inside": inside}, nil
}
