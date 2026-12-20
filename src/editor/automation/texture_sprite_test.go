package automation

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func writeSpriteSheetFixture(t *testing.T, root string) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 96, 48))
	fill := func(x, y, w, h int, c color.NRGBA) {
		for py := y; py < y+h; py++ {
			for px := x; px < x+w; px++ {
				img.SetNRGBA(px, py, c)
			}
		}
	}
	// 3 sprites on transparent background: two parts to combine + one standalone
	fill(4, 4, 12, 12, color.NRGBA{R: 255, G: 80, B: 80, A: 255})
	fill(20, 4, 10, 12, color.NRGBA{R: 80, G: 220, B: 120, A: 255})
	fill(48, 4, 16, 16, color.NRGBA{R: 80, G: 140, B: 255, A: 255})

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join("Content", "hero.png")
	if err := os.WriteFile(filepath.Join(root, rel), buf.Bytes(), 0644); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"content","files":{"hero.png":{"id":"hero-tex"}}}`
	if err := os.WriteFile(filepath.Join(root, "Content", ".kaiju.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	return "Content/hero.png"
}

func TestSpriteRenderModeRoundTrip(t *testing.T) {
	root, o := contentProject(t)
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `
		local s = kaiju.stage.current()
		s:create("entity", {name="Panel", components={sprite={Width=2}}})
		assert(s:get("Panel").components.sprite.RenderMode == "transparent")
		s:save("Modes")
	`)
	for _, mode := range []string{"opaque", "alpha-cutout", "transparent"} {
		run(t, h, `
			local s = kaiju.stage.current()
			s:get("Panel").components = {sprite={RenderMode="`+mode+`"}}
			s:save()
		`)
		doc, err := authoring.Open(root, "Modes")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(doc.Close)
		h = Session("headless", &Offline{Current: doc}, Permissions{Save: true}).Handler()
		run(t, h, `
			local cfg = kaiju.stage.current():get("Panel").components.sprite
			assert(cfg.RenderMode == "`+mode+`" and cfg.Width == 2)
		`)
	}
}

func TestTextureSpriteAutomationAndValidation(t *testing.T) {
	root, o := contentProject(t)
	texPath := writeSpriteSheetFixture(t, root)
	d, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	o.Current = d

	h := Session("headless", o, Permissions{Save: true}).Handler()
	readonly := Session("headless", o, Permissions{}).Handler()

	// 1. Read-only plan_detect works without Save permission.
	run(t, readonly, `
		local plan = kaiju.texture.plan_detect{path="`+texPath+`", mode="alpha"}
		assert(plan.count == 3, "expected 3 sprites, got " .. tostring(plan.count))
		assert(plan.width == 96 and plan.height == 48)
	`)

	// 2. Auto-detect sprites and save.
	run(t, h, `assert(kaiju.texture.detect_sprites{path="`+texPath+`", mode="alpha"})`)

	// 3. Combine the first two sprites into one encompassing box.
	run(t, h, `
		local m = kaiju.texture.meta{path="`+texPath+`"}
		assert(m.spriteCount == 3)
		assert(kaiju.texture.combine_sprites{path="`+texPath+`", keys={m.sprites[1].key, m.sprites[2].key}})
	`)

	// 4. Configure whole-texture nine-slice, PPU, upsert a manual sprite, and create an animation clip.
	run(t, h, `assert(kaiju.texture.set_meta{path="`+texPath+`", pixelsPerUnit=32, nineSlice={left=4, top=5, right=6, bottom=7}})`)
	run(t, h, `assert(kaiju.texture.upsert_sprite{path="`+texPath+`", key="manual", name="Manual Box", x=4, y=24, width=16, height=16, pivot={0.5, 1.0}})`)
	run(t, h, `
		local m = kaiju.texture.meta{path="`+texPath+`"}
		assert(m.spriteCount == 3)
		assert(kaiju.texture.set_animation{path="`+texPath+`", name="walk", fps=10, loop="pingpong", frames={m.sprites[1].key, "manual"}})
	`)

	// 5. Reopen project from disk to prove human editor / fresh session sees exact saved metadata.
	reopened, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	roHandler := Session("headless", &Offline{Current: reopened}, Permissions{}).Handler()
	run(t, roHandler, `
		local m = kaiju.texture.meta{path="`+texPath+`"}
		assert(m.isSprite == true)
		assert(m.pixelsPerUnit == 32)
		assert(m.nineSlice.left == 4 and m.nineSlice.bottom == 7)
		assert(m.spriteCount == 3)
		assert(m.sprites[1].width == 26)
		assert(#m.animations == 1 and m.animations[1].name == "walk" and #m.animations[1].frames == 2)
	`)

	// 6. Validate Stage sprite component references (valid passes, missing sprite/clip fails).
	metaRes, err := reopened.TextureMeta(Args{"path": texPath})
	if err != nil {
		t.Fatal(err)
	}
	texID := metaRes["id"].(string)

	offlineReopened := &Offline{Current: reopened}
	editHandler := Session("headless", offlineReopened, Permissions{Save: true}).Handler()
	run(t, editHandler, `
		local s = kaiju.stage.current()
		s:create("entity", {name="Hero", components={sprite={TextureId="`+texID+`", SpriteKey="manual", ClipName="walk", NineSlice=true}}})
	`)
	report, err := offlineReopened.Current.ValidateProject(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, issue := range report.Issues {
		if issue.Code == "sprite.missing" || issue.Code == "sprite.clip_missing" {
			t.Fatalf("unexpected sprite validation error on valid entity: %+v", issue)
		}
	}

	// Point to nonexistent sprite and clip and verify ValidateProject catches both.
	run(t, editHandler, `
		local s = kaiju.stage.current()
		s:get("Hero").components = {sprite={TextureId="`+texID+`", SpriteKey="missing_sprite", ClipName="missing_clip"}}
	`)
	report, err = offlineReopened.Current.ValidateProject(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(report.Issues)
	if !bytes.Contains(raw, []byte("sprite.missing")) || !bytes.Contains(raw, []byte("sprite.clip_missing")) {
		t.Fatalf("expected sprite.missing and sprite.clip_missing issues, got: %s", string(raw))
	}

	// 7. Test delete_animation, delete_sprites, and slice_grid.
	run(t, h, `assert(kaiju.texture.delete_animation{path="`+texPath+`", name="walk"})`)
	run(t, h, `assert(kaiju.texture.delete_sprites{path="`+texPath+`", keys={"manual"}})`)
	run(t, h, `assert(kaiju.texture.slice_grid{path="`+texPath+`", cols=4, rows=2, skipEmpty=true, replace=true})`)
	run(t, h, `
		local m = kaiju.texture.meta{path="`+texPath+`"}
		assert(m.spriteCount >= 2 and #m.animations == 0)
	`)
}
