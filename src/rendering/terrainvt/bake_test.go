package terrainvt

import (
	"bytes"
	"errors"
	"testing"

	"kaijuengine.com/matrix"
	vt "kaijuengine.com/rendering/virtual_texture"
)

func TestBakedRVTMatchesLiveAndInvalidates(t *testing.T) {
	source := cachePlane(0, 0, 8)
	calls := 0
	for i := range source {
		source[i].Writer = func(s Sample) Sample { calls++; s.Specular = .7; s.Mask = .7; return s }
	}
	materials := map[uint64][32]byte{0: {12}}
	for _, layout := range []string{vt.LayoutColorHeight, vt.LayoutSurface, vt.LayoutExtended} {
		cfg := vt.DefaultAsset()
		cfg.VirtualSide, cfg.PhysicalSide, cfg.Layout, cfg.TileSize = 8, 2, layout, 128
		makeCache := func() *Cache {
			c, err := NewRVT(matrix.Vec3{}, matrix.Vec3{8, 2, 8}, source, cfg)
			if err != nil {
				t.Fatal(err)
			}
			return c
		}
		live := makeCache()
		if _, err := live.Bake(2, nil); err == nil {
			t.Fatal("missing material fingerprint accepted")
		}
		bake, err := live.Bake(2, materials)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := BakeInfo(bake); err != nil || n != 2 {
			t.Fatal(n, err)
		}
		live.Update(matrix.Vec3{}, 1)
		restored := makeCache()
		if err := restored.SetBake(bake, materials); err != nil {
			t.Fatal(err)
		}
		calls = 0
		if !restored.Update(matrix.Vec3{}, 1) || calls != 0 || restored.Stats().BakedLevels != 2 || restored.Stats().BakedBytes != len(bake) || !bytes.Equal(live.Atlas.Pix, restored.Atlas.Pix) {
			t.Fatal("baked tile and live tile differed", layout, calls, restored.Stats())
		}
		if err := restored.SetWriter(0, source); err != nil {
			t.Fatal(err)
		}
		restored.Update(matrix.Vec3{}, 1)
		if restored.Stats().BakedLevels != 0 || calls == 0 {
			t.Fatal("writer did not invalidate bake")
		}
		if err := restored.SetBake(bake, map[uint64][32]byte{0: {23}}); !errors.Is(err, ErrStaleBake) {
			t.Fatal("material change ignored", err)
		}
		moved := cachePlane(0, 0, 7)
		if err := restored.SetWriter(0, moved); err != nil {
			t.Fatal(err)
		}
		if err := restored.SetBake(bake, materials); !errors.Is(err, ErrStaleBake) {
			t.Fatal("mesh change ignored", err)
		}
		bake[len(bake)-1] ^= 1
		if _, err := BakeInfo(bake); err == nil {
			t.Fatal("corrupt bake accepted")
		}
	}
}

func TestRVTBakeIdentityAndSettings(t *testing.T) {
	source := cachePlane(0, 0, 8)
	c := rvtFixture(t, source, 2)
	for _, levels := range []int{0, -1, 4, 99} {
		if _, err := c.Bake(levels, nil); err == nil {
			t.Fatal("invalid level count", levels)
		}
	}
	data, err := c.Bake(2, nil)
	if err != nil {
		t.Fatal(err)
	}
	other := rvtFixture(t, nil, 2)
	if err := other.SetWriter(321, source); err != nil {
		t.Fatal(err)
	}
	if err := other.SetBake(data, nil); err != nil {
		t.Fatal("matched on per-process writer ID", err)
	}
	if err := other.TakeWriterWithSettings(321, source, WriterSettings{SkipMips: 1}); err != nil {
		t.Fatal(err)
	}
	if err := other.SetBake(data, nil); !errors.Is(err, ErrStaleBake) {
		t.Fatal("settings change ignored")
	}
}
