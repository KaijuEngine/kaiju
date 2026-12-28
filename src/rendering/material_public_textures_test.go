// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"
	"testing"
)

func TestPublicTextureIDsExcludePrivateStreamingSlots(t *testing.T) {
	d := MaterialData{
		Textures: []MaterialTextureData{{Texture: "stone"}, {Texture: "moss"}, {Texture: "stone"}, {Texture: "stone"}},
		Program:  &MaterialProgram{VirtualTextures: []VirtualTextureBinding{{Slot: 0, Table: 2, Atlas: 3}}},
	}
	root := Material{
		Textures:      []*Texture{{Key: "#svt/fallback"}, {Key: "moss"}, {Key: "#svt/table"}, {Key: "#svt/atlas"}},
		programConfig: &materialProgramConfig{virtual: d.Program.VirtualTextures, textures: d.Textures, sentinel: &Texture{Key: "#svt/disabled"}},
	}
	if d.PublicTextureCount() != 2 || root.VirtualDefault(0, "stone") != root.Textures[0] || root.VirtualDefault(1, "moss") != nil {
		t.Fatal("public slot layout does not match artist overrides")
	}
	live := root.CreateInstance([]*Texture{root.Textures[0], {Key: "sand"}})
	if keys := live.PublicTextureIDs(); !slices.Equal(keys, []string{"stone", "sand"}) {
		t.Fatalf("private keys escaped into Stage: %v", keys)
	}
	custom := root.CreateInstance([]*Texture{{Key: "cliff"}, root.Textures[1]})
	if keys := custom.PublicTextureIDs(); !slices.Equal(keys, []string{"cliff", "moss"}) {
		t.Fatalf("custom override lost: %v", keys)
	}
	if custom.Textures[2] != root.programConfig.sentinel || custom.Textures[3] != root.programConfig.sentinel {
		t.Fatal("ordinary override sampled the original atlas")
	}
	replacement := &streamImages{key: "gravel", table: &Texture{Key: "#svt/gravel/table"}, atlas: &Texture{Key: "#svt/gravel/atlas"}}
	other := root.CreateInstance([]*Texture{{Key: "#svt/gravel/fallback", stream: replacement}, root.Textures[1]})
	if keys := other.PublicTextureIDs(); !slices.Equal(keys, []string{"gravel", "moss"}) ||
		other.Textures[2] != replacement.table || other.Textures[3] != replacement.atlas {
		t.Fatalf("streaming replacement lost its public asset ID or sampled the wrong atlas: %v", keys)
	}
}
