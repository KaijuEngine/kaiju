// Copyright (c) 2015-present Brent Farris. MIT License.
package project

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering/lighting"
)

func TestGIReleaseArchive(t *testing.T) {
	p := guidProject(t)
	fs := p.FileSystem()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(fs.MkdirAll("build", 0755))
	must(fs.MkdirAll(pfs.StockFolder, 0755))
	p.Settings.EntryPointStage = "room"
	const source = `{"Id":"room"}`
	guidAsset(t, p, "Stage", "room", source, "")
	cfg := lighting.Default()
	profile := cfg.Default
	profile.BakedGI.Enabled = true
	cfg = cfg.With("room", "android", profile, false)
	save := func() {
		raw, err := json.Marshal(cfg)
		must(err)
		guidWrite(t, p, lighting.ProjectPath, string(raw))
	}
	save()
	path := filepath.Join(fs.Name(), "build", "game.dat")
	pack := func(platform string, dev bool) error {
		return p.packageTarget(nil, nil, path, archiveTarget{platform: platform, development: dev})
	}
	must(pack("windows", false))
	if err := pack("android", false); err == nil || !strings.Contains(err.Error(), "missing GI bake") {
		t.Fatalf("release without bake: %v", err)
	}
	must(pack("android", true))
	field, err := lighting.NewProbeField([]lighting.ProbeGrid{{Size: [3]int{3, 3, 3}, Spacing: 1}})
	must(err)
	raw, err := field.MarshalBinary()
	must(err)
	b := &lighting.GIBake{Digest: lighting.GIDigest(raw), Fingerprint: lighting.GIDigest([]byte(source)), Version: lighting.GIBakeVersion, Bytes: len(raw), Probes: 27, Regions: 1, Field: field}
	cfg = cfg.WithGI("room", "android", b)
	save()
	must(db.WriteGIBake(fs, b))
	// The authoring package tests full material and transform fingerprints.
	// Here verify the packager forwards the archived Stage and fails closed.
	before := db.CheckGISnapshot
	t.Cleanup(func() { db.CheckGISnapshot = before })
	stale := false
	db.CheckGISnapshot = func(_ *pfs.FileSystem, id, platform string, data []byte, _ lighting.Config) error {
		if id != "room" || platform != "android" || string(data) != source {
			t.Fatalf("unexpected snapshot: %s %s %q", id, platform, data)
		}
		if stale {
			return errors.New("static geometry changed")
		}
		return nil
	}
	check := func(want bool) {
		t.Helper()
		ar, err := assets.NewArchiveDatabase(path, nil)
		must(err)
		defer ar.Close()
		settings, err := ar.Read(lighting.AssetKey)
		must(err)
		c, err := lighting.Decode(settings)
		must(err)
		manifest := c.GIFor("room", "android")
		if (manifest != nil) != want || ar.Exists(b.AssetKey()) != want {
			t.Fatalf("unexpected archived product: %+v", manifest)
		}
		if manifest != nil {
			_, err = manifest.Load(ar)
			must(err)
		}
	}
	must(pack("android", false))
	check(true)
	stale = true
	if err := pack("android", false); err == nil || !strings.Contains(err.Error(), "static geometry") {
		t.Fatalf("stale archive: %v", err)
	}
	check(true)
	must(pack("android", true))
	check(false)
	must(pack("windows", false))
	check(false)
}
