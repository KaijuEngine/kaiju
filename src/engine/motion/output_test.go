package motion

import (
	"errors"
	"testing"

	"kaijuengine.com/engine"
	"kaijuengine.com/rendering"
)

func TestOutputLifetime(t *testing.T) {
	h := engine.NewHost("output", nil, nil)
	for _, size := range [][2]int{{0, 1}, {1, -1}, {8193, 1}, {8192, 2049}} {
		if _, err := NewOutput(h, size[0], size[1]); err == nil {
			t.Fatalf("accepted %v", size)
		}
	}
	o, err := NewOutput(h, 640, 320)
	if err != nil {
		t.Fatal(err)
	}
	defer o.Close()
	opts := o.view.Options()
	if !opts.NativeUI || !opts.UIIsolation || opts.LayerMask != rendering.RenderLayerUI || opts.Target != o.target || opts.Sort >= 0 {
		t.Fatal("expected a dedicated UI target before the world")
	}
	if changed, err := o.Refresh(); !changed || err != nil || o.Texture() != nil {
		t.Fatal("initial refresh", changed, err)
	}
	var seen []*rendering.Texture
	o.OnTextureChanged(func(tex *rendering.Texture) { seen = append(seen, tex) })
	first, second := new(rendering.Texture), new(rendering.Texture)
	o.publish(first)
	o.publish(first)
	if err := o.Resize(0, 1); err == nil || o.Texture() != first {
		t.Fatal("invalid resize detached binding")
	}
	if err := o.Resize(640, 320); err != nil || o.Texture() != first {
		t.Fatal("same-size resize detached binding")
	}
	projection := o.camera.Projection()
	if err := o.Resize(512, 1024); err != nil || o.Texture() != nil || projection == o.camera.Projection() {
		t.Fatal("resize kept old texture or projection")
	}
	o.publish(second)
	name := o.target.Name()
	o.Close()
	if _, ok := h.RenderTargets.Target(name); ok {
		t.Fatal("retained target")
	}
	if _, ok := h.RenderViews.View(name); ok {
		t.Fatal("retained view")
	}
	if len(seen) != 4 || seen[0] != first || seen[1] != nil || seen[2] != second || seen[3] != nil {
		t.Fatal(seen)
	}
	if _, err := o.Refresh(); !errors.Is(err, errClosedOutput) {
		t.Fatal(err)
	}
}
