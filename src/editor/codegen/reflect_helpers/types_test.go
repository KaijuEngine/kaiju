package reflect_helpers

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestVectorDefaultsUseMatrixPrecision(t *testing.T) {
	// The fraction is lost if an F64 default passes through float32.
	const x = 1000000.015625
	for name, want := range map[string]any{
		"Vec2": matrix.Vec2{x, -2},
		"Vec3": matrix.Vec3{x, -2, 3},
		"Vec4": matrix.Vec4{x, -2, 3, 4},
	} {
		if got := StringToTypeValue(name, "1000000.015625,-2,3,4"); got != want {
			t.Errorf("%s default got %v, want %v", name, got, want)
		}
	}
}
