// Copyright (c) 2015-present Brent Farris. MIT License.
package authoring

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/rendering/lighting"
)

func TestGIProductionLifecycle(t *testing.T) {
	for _, platform := range []string{"android", "js"} {
		t.Run(platform, func(t *testing.T) { testGIProductionLifecycle(t, platform) })
	}
}

func testGIProductionLifecycle(t *testing.T, platform string) {
	root := fixture(t)
	d := open(t, root, "")
	call(t, d, "stage.create", args{"kind": "cube", "name": "Wall"})
	call(t, d, "stage.create", args{"kind": "light", "name": "Sun", "fields": args{"BakeMode": "baked"}})
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	cfg := lighting.Default()
	p := cfg.Default
	p.BakedGI = lighting.BakedGI{Backend: "cpu", Samples: 8, MemoryMiB: 1}
	cfg = cfg.With(d.Stage.Id, platform, p, false)
	preview, err := d.BakeGI(ctx, cfg, platform, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.SaveLighting(lighting.Default(), preview); err == nil || !strings.Contains(err.Error(), "preview") {
		t.Fatalf("preview save: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := d.BakeGI(canceled, cfg, platform, false, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel: %v", err)
	}
	var done, total int
	final, err := d.BakeGI(ctx, cfg, platform, false, func(n, count int) { done, total = n, count })
	if err != nil {
		t.Fatal(err)
	}
	if done != total || total == 0 {
		t.Fatalf("progress %d/%d", done, total)
	}
	b := final.GIFor(d.Stage.Id, platform)
	if b == nil || b.Field == nil || b.Preview {
		t.Fatal("production result not attached")
	}
	if err = d.SaveLighting(lighting.Default(), final); err != nil {
		t.Fatal(err)
	}
	loaded := open(t, root, d.Stage.Id)
	c, err := lighting.ReadProject(loaded.Files)
	if err != nil {
		t.Fatal(err)
	}
	saved := c.GIFor(loaded.Stage.Id, platform)
	if saved == nil || saved.Field != nil {
		t.Fatal("manifest did not round trip independently")
	}
	f, err := saved.ReadField(loaded.Files)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Words) != len(b.Field.Words) {
		t.Fatal("saved field changed size")
	}
	if err = loaded.CheckGI(ctx, c, platform); err != nil {
		t.Fatal(err)
	}
	raw, err := loaded.Files.ReadFile(loaded.source.path)
	if err != nil {
		t.Fatal(err)
	}
	packageStage := func(platform string) ([]byte, error) {
		return db.PackageGI(loaded.Files, loaded.Stage.Id, platform, raw, c)
	}
	data, err := packageStage(platform)
	if err != nil || len(data) != saved.Bytes {
		t.Fatalf("release data %d bytes: %v", len(data), err)
	}
	if data, err := packageStage("windows"); err != nil || data != nil {
		t.Fatalf("unrelated scope: %v", err)
	}
	if err := loaded.Files.WriteFile(saved.Path(), data[:len(data)-1], 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := packageStage(platform); err == nil {
		t.Fatal("corrupt GI data reached archive")
	}
	if err := loaded.Files.WriteFile(saved.Path(), data, 0644); err != nil {
		t.Fatal(err)
	}
	loaded.Stage.Entities[0].Position[0] += 2
	if err := loaded.CheckGI(ctx, c, platform); err == nil || !strings.Contains(err.Error(), "static geometry") {
		t.Fatal("moved wall did not invalidate bake")
	}
	report, err := loaded.ValidateProject(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range report.Warnings {
		if w.Code == "gi.bake" && w.Asset == loaded.Stage.Id && strings.Contains(w.Message, platform) && strings.Contains(w.Message, "stale") {
			found = true
		}
	}
	if !found || !report.Valid {
		t.Fatalf("expected nonblocking Stage warning: %+v", report)
	}
	if err := loaded.Save(); err != nil {
		t.Fatalf("stale data blocked editing: %v", err)
	}
	raw, err = loaded.Files.ReadFile(loaded.source.path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := packageStage(platform); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("stale release: %v", err)
	}
	next, err := loaded.BakeGI(ctx, c, platform, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = loaded.SaveLighting(c, next); err != nil {
		t.Fatal(err)
	}
	c = next
	if _, err := packageStage(platform); err != nil {
		t.Fatal(err)
	}
	if prev, err := loaded.Files.ReadFile(saved.Path()); err != nil || !bytes.Equal(prev, data) {
		t.Fatal("previous product overwritten")
	}
	// An in-memory field is absent from disk and must not cause a false conflict.
	if err := loaded.SaveLighting(next, next.WithGI(loaded.Stage.Id, platform, nil)); err != nil {
		t.Fatal(err)
	}
}

func TestGIJobObsoleteResult(t *testing.T) {
	d := open(t, fixture(t), "")
	call(t, d, "stage.create", args{"kind": "cube", "name": "Wall"})
	if err := d.Save(); err != nil {
		t.Fatal(err)
	}
	var jobs GIJobs
	defer jobs.Shutdown()
	cfg := lighting.Default()
	cfg.Default.BakedGI = lighting.BakedGI{Backend: "cpu", Samples: 8}
	old, err := jobs.Start(d, cfg, "", false)
	if err != nil {
		t.Fatal(err)
	}
	d.Stage.Entities[0].Position[0]++
	<-old.done
	if _, err = old.Apply(t.Context(), d, cfg); err == nil || !strings.Contains(err.Error(), "static geometry") {
		t.Fatalf("edit during job: %v", err)
	}
	d.Stage.Entities[0].Position[0]--
	latest, err := jobs.Start(d, cfg, "", true)
	if err != nil {
		t.Fatal(err)
	}
	<-latest.done
	preview, err := latest.Apply(t.Context(), d, cfg)
	if err != nil {
		t.Fatal(err)
	}
	got, err := old.Apply(t.Context(), d, preview)
	if err == nil || !strings.Contains(err.Error(), "superseded") || got.GIFor(d.Stage.Id, "") != latest.data {
		t.Fatalf("previous production overwrote preview: %v", err)
	}
	cfg.Default.BakedGI.Samples = 65536
	cancelled, err := jobs.Start(d, cfg, "", false)
	if err != nil {
		t.Fatal(err)
	}
	cancelled.Cancel()
	<-cancelled.done
	if _, err = cancelled.Apply(t.Context(), d, cfg); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled bake: %v", err)
	}
}
