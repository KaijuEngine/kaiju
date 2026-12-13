package session

import (
	"context"
	"testing"

	"kaijuengine.com/matrix"
)

func TestViewportOverlay(t *testing.T) {
	a, b := []any{int64(-2), 1.5, int64(0)}, []any{3.0, -2.0, 4.0}
	lines, err := ParseViewportOverlay([]any{
		Args{"from": a, "to": b, "color": []any{0.5, int64(1), int64(0)}},
		Args{"from": b, "to": a},
	})
	if err != nil || len(lines) != 2 || lines[0].Points[0] != (matrix.Vec3{-2, 1.5, 0}) ||
		lines[0].Color != matrix.NewColor(.5, 1, 0, 1) || lines[1].Color != matrix.ColorWhite() {
		t.Fatalf("invalid segments %+v, %v", lines, err)
	}
	if clear, err := ParseViewportOverlay(Args{}); err != nil || len(clear) != 0 {
		t.Fatal("empty Lua table should clear the overlay")
	}
	for _, bad := range []any{
		"invalid", make([]any, 257), []any{Args{"from": a}},
		[]any{Args{"from": a, "to": []any{2.0, 3.0, 1e20}}},
		[]any{Args{"from": a, "to": b, "color": []any{0.0, 0.0, 1.2}}},
	} {
		if _, err := ParseViewportOverlay(bad); err == nil {
			t.Errorf("accepted invalid overlay: %v", bad)
		}
	}
}

func TestViewportCallbackValidationPrecedesCommit(t *testing.T) {
	var batch fakeToolBatch
	s := Session{Mode: "editor", Tools: &Toolbox{}, Operations: []Operation{{Name: "stage.create", Effect: Edit}},
		Begin: func(context.Context) Batch { return &batch }}
	p, err := PrepareExtension(t.Context(), "org.test.bad", `return kaiju.editor.tool{
		name="Bad",ui={viewport=true}, execute=function() end,
		onEvent=function(e)
			kaiju.stage.current():create("cube")
			return {overlay={{from=vec3()}}}
		end
	}`)
	if err != nil {
		t.Fatal(err)
	}
	s.Tools.InstallExtension(p)
	if _, err := s.RunExtensionEvent(t.Context(), p, Args{"kind": "draw"}); err == nil || batch.created != 0 {
		t.Fatal("draw callback was able to mutate the stage")
	}
	if _, err := s.RunExtensionEvent(t.Context(), p, Args{"kind": "viewport"}); err == nil || batch.created != 1 || batch.commits != 0 {
		t.Fatalf("invalid overlay allowed stage edit to commit (%+v, %v)", batch, err)
	}
}
