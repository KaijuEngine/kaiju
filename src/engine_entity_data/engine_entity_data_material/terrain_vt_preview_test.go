// Copyright (c) 2015-present Brent Farris. MIT License.

package engine_entity_data_material

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/terrainvt"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestRVTPreviewInstanceCoverageAndIsolation(t *testing.T) {
	cfg := vt.DefaultAsset()
	cfg.TileSize, cfg.VirtualSide = 8, 8
	data, err := vt.EncodeAsset(cfg)
	if err != nil {
		t.Fatal(err)
	}
	host := engine.NewHost("RVT", nil, assets.NewMockDB(map[string][]byte{"asset": data}))
	*host.TextureCache() = rendering.NewTextureCache(nil, host.AssetDatabase())
	stage, preview := engine.NewEntity(host.WorkGroup()), engine.NewEntity(host.WorkGroup())
	volume := RVTVolume{Asset: "asset", Enabled: true, HidePrimitives: true, Maximum: matrix.Vec3{8, 2, 8}}
	closeStage, err := AttachRVTVolume(host, stage, volume)
	if err != nil {
		t.Fatal(err)
	}
	defer closeStage()
	if !RVTVolumeHidesPrimitives(host, "asset") {
		t.Fatal("active Stage volume should hide conditional writers")
	}
	stage.Deactivate()
	if RVTVolumeHidesPrimitives(host, "asset") {
		t.Fatal("inactive Stage volume hid conditional writers")
	}
	stage.Activate()
	verts, idx := rendering.MeshPlaneData()
	models := []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity()}
	models[0].SetTranslation(matrix.Vec3{.5, 1, .5})
	models[1].Scale(matrix.Vec3{.2, .2, .2})
	models[1].SetTranslation(matrix.Vec3{6.5, 1, 6.5})
	group, err := NewRVTPreviewInstances(host, verts, idx, nil, terrainvt.WriterSettings{MinCoverage: 3, SkipMips: 7}, models)
	if err != nil {
		t.Fatal(err)
	}
	volume.HidePrimitives = false
	if _, err := AttachRVTPreviewVolume(host, preview, volume, "asset", group); err == nil {
		t.Fatal("preview accepted Stage key")
	}
	stop, err := AttachRVTPreviewVolume(host, preview, volume, "private", group)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	entry, _ := terrainVolumes.Load(volumeKey{host, "private", true})
	v := entry.(*terrainVolume)
	v.members = append(v.members, &volumeParticipant{owner: preview, bind: func(*rendering.Texture, *rendering.Texture) {}})
	v.update()
	v.members = nil
	if v.cache == nil || v.cache.Stats().Resident == 0 {
		t.Fatal("preview not built")
	}
	if v.cache.Table.NRGBAAt(0, 0).B == 0 || v.cache.Table.NRGBAAt(6, 6).B != 0 {
		t.Fatal("min coverage did not filter the small placement independently")
	}
	if _, err := BakeRVT(host, "private", 1); err == nil {
		t.Fatal("preview should not affect Stage bakes")
	}
	stop()
	if !RVTVolumeHidesPrimitives(host, "asset") {
		t.Fatal("preview touched Stage visibility")
	}
	if _, ok := terrainVolumes.Load(volumeKey{host, "private", true}); ok {
		t.Fatal("private preview survived detach")
	}
}
