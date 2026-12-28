package engine_entity_data_material

import (
	"errors"
	"log/slog"

	"kaijuengine.com/engine"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func liveRVT(host *engine.Host, id string) (*terrainVolume, error) {
	value, ok := terrainVolumes.Load(volumeKey{host, id, true})
	if ok {
		v := value.(*terrainVolume)
		if len(v.preview) > 0 {
			return nil, errors.New("RVT instance previews cannot be baked into Stage assets")
		}
		if v.volume != nil && v.volume.IsActive() {
			v.prepare(true)
		}
		if v.cache != nil && v.volume != nil && v.volume.IsActive() && !v.dirty {
			return v, nil
		}
	}
	return nil, errors.New("RVT bake needs an active volume in the current Stage")
}

func (v *terrainVolume) bakeMaterials() (map[uint64][32]byte, error) {
	out := make(map[uint64][32]byte)
	for _, m := range v.members {
		if len(m.source) == 0 || !m.active || m.writer == nil {
			continue
		}
		digest, err := m.mat.RVTFingerprint(m.draw, v.key.host.AssetDatabase())
		if err != nil {
			return nil, err
		}
		out[m.id] = digest
	}
	return out, nil
}

// BakeRVT snapshots the active projected writers on the host's main thread.
// Persist this product separately, under virtual_texture.BakeKey(assetID).
func BakeRVT(host *engine.Host, assetID string, levels int) ([]byte, error) {
	v, err := liveRVT(host, assetID)
	if err != nil {
		return nil, err
	}
	material, err := v.bakeMaterials()
	if err != nil {
		return nil, err
	}
	return v.cache.Bake(levels, material)
}

// SetRVTBake immediately activates a saved product. Passing nil detaches it.
func SetRVTBake(host *engine.Host, assetID string, data []byte) error {
	v, err := liveRVT(host, assetID)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return v.cache.SetBake(nil, nil)
	}
	material, err := v.bakeMaterials()
	if err != nil {
		return err
	}
	return v.cache.SetBake(data, material)
}

func (v *terrainVolume) loadBake() {
	db := v.key.host.AssetDatabase()
	key := vt.BakeKey(v.key.name)
	if db == nil || !db.Exists(key) {
		return
	}
	data, err := db.Read(key)
	if err == nil {
		var materials map[uint64][32]byte
		materials, err = v.bakeMaterials()
		if err == nil {
			err = v.cache.SetBake(data, materials)
		}
	}
	if err != nil {
		slog.Warn("Using live RVT rasterization", "asset", v.key.name, "error", err)
	}
}
