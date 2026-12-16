package stages

import (
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/rendering"
)

func TestStoredStageDrawsFollowEntityActivity(t *testing.T) {
	parent := engine.NewEntity(nil)
	item := engine.NewEntity(nil)
	item.SetParent(parent)
	sibling := engine.NewEntity(nil)
	sibling.SetParent(parent)
	left := stagePropertyDraw(t, false)
	right := rendering.ReflectDuplicateDrawInstance(left)
	item.StoreShaderData(left)
	sibling.StoreShaderData(right)

	// Attach another draw and a linked pass while the pickup is hidden.
	item.Deactivate()
	extra := stagePropertyDraw(t, false)
	item.StoreShaderData(extra)
	shadow := stagePropertyDraw(t, false)
	rendering.LinkDrawInstanceLifecycle(left, shadow)
	view := &rendering.RenderView{}
	check := func(label string, wantItem, wantSibling bool) {
		t.Helper()
		for _, d := range []rendering.DrawInstance{left, extra, shadow, right} {
			want := wantItem
			if d == right {
				want = wantSibling
			}
			base := d.Base()
			got := base.UpdateModelForView(view, nil, geometry.AABB{})
			if got != want || base.IsInViewForView(view) != want || d.IsInView() != want {
				t.Fatalf("%s: draw %p visibility = %t, want %t", label, d, got, want)
			}
		}
	}
	check("pickup", false, true)
	parent.Deactivate()
	check("group hidden", false, false)
	parent.Activate()
	check("pickup stays hidden", false, true)
	item.SetActive(true)
	check("retry", true, true)
	parent.Deactivate()
	check("both hidden", false, false)
	// Direct shader activation must not expose draws through an inactive owner.
	left.Activate()
	check("explicit activation", false, false)
	parent.Activate()
	check("group restored", true, true)
	extra.Deactivate()
	item.Deactivate()
	item.Activate()
	if extra.IsInView() || !left.IsInView() {
		t.Fatal("entity activation lost independent draw visibility")
	}
}
