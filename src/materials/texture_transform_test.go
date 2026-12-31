// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import "testing"

func TestTextureTransformOrderAndRotation(t *testing.T) {
	// Khronos TextureTransformTest: first scale, then rotate in UV
	// coordinates, then translate. GLSL and WGSL matrices take columns.
	for _, tc := range []struct {
		wgsl bool
		want string
	}{
		{false, "mat2(vec2(cos(r), -sin(r)), vec2(sin(r), cos(r))) * (uv * scale) + offset"},
		{true, "mat2x2f(vec2f(cos(r), -sin(r)), vec2f(sin(r), cos(r))) * (uv * scale) + offset"},
	} {
		e := emitter{wgsl: tc.wgsl}
		got, err := e.expression(Instruction{Op: "transform_uv", Type: UV}, []string{"uv", "scale", "r", "offset"})
		if err != nil || got != tc.want {
			t.Errorf("transform = %q, %v, want %q", got, err, tc.want)
		}
	}
}
