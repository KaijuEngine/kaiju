package rendering

import (
	"encoding/binary"
	"image"
	"testing"

	"kaijuengine.com/engine/assets"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestStreamingBudgetViews(t *testing.T) {
	var streams streamingTextures
	views := make([]RenderViewFrame, 4)
	for i := range views {
		views[i].Enabled = true
		views[i].Options.Lighting.StreamingPoolMiB = 8 + i
		views[i].Options.Lighting.StreamingUploadsPerFrame = 8 - i
	}
	views[0].Enabled = false
	views[3].Options.NativeUI = true
	streams.configure(views)
	if streams.budget.poolMiB != 9 || streams.budget.limit() != 6 {
		t.Fatalf("wrong shared profile %+v", streams.budget)
	}
	if streams.budget.side(1024, 1024, 1) != 8 || streams.budget.side(1024, 1024, 2) != 4 || streams.budget.side(1024, 1024, 100) != 2 {
		t.Fatal("atlas target did not adapt to active streams")
	}
	streams.configure(nil)
	if streams.budget.limit() <= 0 || streams.budget.poolBytes() <= 0 {
		t.Fatal("invalid automatic settings")
	}
}

func TestStreamingBudgetSleepWake(t *testing.T) {
	var g GPUDevice
	g.PhysicalDevice.Features.FragmentStoresAndAtomics = true
	g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange = virtualFeedbackBytes
	data, err := vt.Encode(image.NewNRGBA(image.Rect(0, 0, 513, 251)), vt.Linear)
	if err != nil {
		t.Fatal(err)
	}
	db := assets.NewMockDB(map[string][]byte{vt.AssetKey("rock"): data, vt.AssetKey("moss"): data})
	tc := NewTextureCache(&g, db)
	defer tc.releaseVirtualTextures()
	v, err := tc.streamingTexture("rock")
	if err != nil {
		t.Fatal(err)
	}
	tex, table, atlas := v.fallback, v.table, v.atlas
	big := v.stats.Bytes
	tc.virtual.budget.poolMiB = 1
	if !tc.balanceStream("rock", v, 1) || v.stats.Capacity != 4 || v.stats.Bytes >= big {
		t.Fatalf("did not shrink atlas %+v", v.stats)
	}
	tc.virtual.frame = streamingIdleFrames
	if !tc.balanceStream("rock", v, 1) || !v.stats.Dormant || v.cache != nil || v.stats.Resident != 0 {
		t.Fatalf("cache not retired %+v", v.stats)
	}
	if v.stats.Bytes != 20+tex.Width*tex.Height*4 || table.Width != 2 || table.Height != 2 || atlas.Width != 1 ||
		binary.LittleEndian.Uint16(table.pendingData.Mem[4:]) != v.id || binary.LittleEndian.Uint16(table.pendingData.Mem) != 512 {
		t.Fatal("dormant stream lost header or retained detail images")
	}
	if tc.balanceStream("rock", v, 0) {
		t.Fatal("idle stream woke without demand")
	}
	tc.virtual.budget.poolMiB = 5
	v.lastRequest = tc.virtual.frame
	if !tc.balanceStream("rock", v, 0) || v.stats.Dormant || v.stats.Bytes != big || v.stats.Resident != 2 {
		t.Fatalf("did not restore atlas %+v", v.stats)
	}
	if v.fallback != tex || v.table != table || v.atlas != atlas || len(tc.pendingTextures) != 3 {
		t.Fatal("resize invalidated material references or retained obsolete uploads")
	}
	other, err := tc.streamingTexture("moss")
	if err != nil || !other.stats.Dormant || other.cache != nil {
		t.Fatal("allocated detail for unseen over-budget texture", err)
	}
	// Reimport must refresh the fallback and feedback header in place,
	// without admitting an unseen stream back into a full pool.
	newData, err := vt.Encode(image.NewNRGBA(image.Rect(0, 0, 649, 202)), vt.Linear)
	if err != nil {
		t.Fatal(err)
	}
	db.AddFile(vt.AssetKey("moss"), newData)
	if err := tc.reloadStream("moss"); err != nil {
		t.Fatal(err)
	}
	reloaded := tc.virtual.entries["moss"]
	if !reloaded.stats.Dormant || reloaded.cache != nil || reloaded.stats.Resident != 0 {
		t.Fatalf("reimport woke an unseen texture %+v", reloaded.stats)
	}
	if reloaded.id != other.id || reloaded.table != other.table || reloaded.atlas != other.atlas ||
		reloaded.fallback != other.fallback || binary.LittleEndian.Uint16(other.table.pendingData.Mem) != 648 {
		t.Fatal("reimport lost live bindings or left stale dimensions")
	}
	tc.releaseVirtualTextures()
	if len(g.virtualFeedback.streams) != 0 {
		t.Fatal("cache teardown retained active or dormant feedback IDs")
	}
}

type streamAssetIndex struct {
	*assets.MockDatabase
	product string
}

func (db *streamAssetIndex) VirtualTextureProduct(string) string { return db.product }

func TestVirtualTextureDisableReleasesFeedback(t *testing.T) {
	var g GPUDevice
	g.PhysicalDevice.Features.FragmentStoresAndAtomics = true
	g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange = virtualFeedbackBytes
	data, err := vt.Encode(image.NewNRGBA(image.Rect(0, 0, 360, 210)), vt.Linear)
	if err != nil {
		t.Fatal(err)
	}
	db := &streamAssetIndex{assets.NewMockDB(map[string][]byte{vt.AssetKey("rock"): data}), "pages"}
	tc := NewTextureCache(&g, db)
	defer tc.releaseVirtualTextures()
	v, err := tc.streamingTexture("rock")
	if err != nil {
		t.Fatal(err)
	}
	// A temporary missing file isn't a change in the importer settings.
	db.RemoveFile(vt.AssetKey("rock"))
	if err := tc.reloadStream("rock"); err != nil || tc.virtual.entries["rock"] != v {
		t.Fatal("lost live stream during a temporary read failure", err)
	}
	db.product = ""
	if err := tc.reloadStream("rock"); err != nil {
		t.Fatal(err)
	}
	if len(tc.virtual.entries) != 0 || len(tc.virtual.order) != 0 || len(g.virtualFeedback.streams) != 0 {
		t.Fatal("disabled stream still owns a feedback ID")
	}
	if v.table.Width != 1 || v.atlas.Width != 1 {
		t.Fatal("old material retained feedback metadata or a detail pool")
	}
	db.AddFile(vt.AssetKey("rock"), data)
	db.product = "pages"
	restored, err := tc.streamingTexture("rock")
	if err != nil {
		t.Fatal(err)
	}
	if restored.fallback != v.fallback || restored.atlas != v.atlas || restored.table != v.table || len(tc.pendingTextures) != 3 ||
		restored.id == 0 || binary.LittleEndian.Uint16(v.table.pendingData.Mem[4:]) != restored.id {
		t.Fatal("re-enabling lost existing material bindings or leaked uploads")
	}
}
