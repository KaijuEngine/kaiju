package materials

import (
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"testing"

	"kaijuengine.com/matrix"
)

func TestPackCompiledMaterial(t *testing.T) {
	d := New("Uniforms", DomainUnlit)
	d.Parameters = []Parameter{
		{ID: "vector", Type: Vec3, Default: []matrix.Float{1, 2, 3}},
		{ID: "enabled", Type: Bool, Default: []matrix.Float{1}},
		{ID: "basis", Type: Mat3, Default: []matrix.Float{1, 2, 3, 4, 5, 6, 7, 8, 9}},
		{ID: "count", Type: Int, Default: []matrix.Float{-7}},
		{ID: "alpha", Type: Float},
		{ID: "unused", Type: Color},
	}
	for _, p := range d.Parameters {
		d.Nodes = append(d.Nodes, Node{ID: p.ID, Op: "param", Ref: p.ID})
	}
	d.Nodes = append(d.Nodes,
		Constant("zero", Int, 0),
		Apply("positive", "greater", "count", "zero"),
		Apply("active", "and", "enabled", "positive"),
		Apply("transformed", "mul", "basis", "vector"),
		Apply("pick", "select", "active", "transformed", "vector"),
		Apply("color", "rgb", "pick"),
	)
	d.Outputs["color"], d.Outputs["opacity"] = "color", "alpha"
	program, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	r := program.Reflection
	if len(r.Fields) != 5 || r.UniformSize != 112 {
		t.Fatalf("unexpected layout: %+v", r)
	}
	f := math.Float32bits
	// One 16-byte slot each for alpha, count, enabled and vector, plus
	// three padded columns for the basis. Check the entire block for gaps.
	want := []uint32{
		0, 0, 0, 0,
		f(1), f(2), f(3), 0,
		f(4), f(5), f(6), 0,
		f(7), f(8), f(9), 0,
		0xfffffff9, 0, 0, 0,
		1, 0, 0, 0,
		f(1), f(2), f(3), 0,
	}
	verify := func(overrides map[string][]matrix.Float, expected []uint32) {
		t.Helper()
		data, err := r.Pack(overrides)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]uint32, len(data)/4)
		if _, err := binary.Decode(data, binary.LittleEndian, got); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, expected) {
			t.Fatalf("packed words %x, expected %x", got, expected)
		}
	}
	verify(nil, want)
	changed := slices.Clone(want)
	changed[0], changed[16], changed[20], changed[26] = f(0.5), 9, 0, f(-4)
	verify(map[string][]matrix.Float{"enabled": {0}, "count": {9}, "alpha": {0.5}, "vector": {1, 2, -4}}, changed)
	verify(nil, want)
	if _, err := r.Pack(map[string][]matrix.Float{"unused": {1, 0, 0}}); err == nil {
		t.Fatal("override for optimized-out field accepted")
	}
}

func TestPackMat4AndVector(t *testing.T) {
	r := Reflection{UniformSize: 80, Fields: []Field{
		{Name: "matrix", Type: Mat4, Size: 64},
		{Name: "uv", Type: UV, Offset: 64, Size: 16},
	}}
	data, err := r.Pack(map[string][]matrix.Float{
		"matrix": {1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		"uv":     {17, 18},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		want := float32(i + 1)
		if i >= 18 {
			want = 0
		}
		if got := math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:])); got != want {
			t.Errorf("word %d is %v, want %v", i, got, want)
		}
	}
	if data, err := (Reflection{}).Pack(nil); err != nil || len(data) != 0 {
		t.Fatalf("empty reflection: %x %v", data, err)
	}
}

func TestPackRejectsInvalidValues(t *testing.T) {
	r := Reflection{UniformSize: 64, Fields: []Field{
		{Name: "b", Type: Bool, Size: 16},
		{Name: "i", Type: Int, Offset: 16, Size: 16},
		{Name: "rgb", Type: Color, Offset: 32, Size: 16},
		{Name: "x", Type: Float, Offset: 48, Size: 16},
	}, Resources: []Resource{{Name: "tex", Type: Texture2D, Binding: 1}}}
	for _, tc := range []struct {
		id    string
		value []matrix.Float
	}{
		{"b", []matrix.Float{2}}, {"i", []matrix.Float{0.5}}, {"i", []matrix.Float{2147483648}},
		{"rgb", []matrix.Float{1, 2}}, {"x", nil}, {"x", []matrix.Float{matrix.Inf(1)}},
		{"x", []matrix.Float{matrix.NaN()}}, {"tex", []matrix.Float{1}}, {"missing", nil},
	} {
		data, err := r.Pack(map[string][]matrix.Float{tc.id: tc.value})
		var diag *Diagnostic
		if data != nil || !errors.As(err, &diag) || diag.Path != "parameters/"+tc.id {
			t.Errorf("invalid override %q=%v returned %x %v", tc.id, tc.value, data, err)
		}
	}
	_, err := r.Pack(map[string][]matrix.Float{"z": nil, "a": nil})
	var diag *Diagnostic
	if !errors.As(err, &diag) || diag.Path != "parameters/a" {
		t.Errorf("unstable diagnostic %v", err)
	}
}

func TestPackRejectsInvalidLayout(t *testing.T) {
	for _, r := range []Reflection{
		{UniformSize: -1},
		{UniformSize: 16, Fields: []Field{{Name: "x", Type: Float, Offset: -1, Size: 16}}},
		{UniformSize: 16, Fields: []Field{{Name: "x", Type: Mat3, Size: 16}}},
		{UniformSize: 16, Fields: []Field{{Name: "x", Type: Light, Size: 16}}},
		{UniformSize: 32, Fields: []Field{{Name: "x", Type: Float, Size: 16}, {Name: "x", Type: Float, Offset: 16, Size: 16}}},
		{UniformSize: 16, Fields: []Field{{Name: "x", Type: Color, Size: 16, Default: []matrix.Float{0}}}},
	} {
		if data, err := r.Pack(nil); err == nil || data != nil {
			t.Errorf("accepted corrupt reflection %+v", r)
		}
	}
}
