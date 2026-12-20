package materials

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestOperationCatalog(t *testing.T) {
	catalog := Operations()
	if len(catalog) == 0 {
		t.Fatal("empty operation catalog")
	}
	if _, ok := Lookup("lerp"); ok {
		t.Fatal("a search term was accepted as a serialized operation name")
	}
	data, err := json.Marshal(catalog)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []Operation
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(decoded, catalog) {
		t.Error("catalog is not losslessly serializable")
	}
	for i, op := range catalog {
		if i > 0 && op.Name <= catalog[i-1].Name {
			t.Errorf("out of order: %s", op.Name)
		}
		if op.Name == "" || op.Description == "" || op.Category == "" || len(op.Signatures) == 0 || len(op.Stages) == 0 {
			t.Errorf("missing metadata on %q", op.Name)
		}
		names := map[string]bool{}
		for _, pin := range op.Inputs {
			if pin.Name == "" || names[pin.Name] {
				t.Errorf("%s: missing or duplicate pin %q", op.Name, pin.Name)
			}
			names[pin.Name] = true
		}
		for j, sig := range op.Signatures {
			if sig.Output == "" || len(sig.Inputs) != len(op.Inputs) {
				t.Fatalf("%s: inconsistent signature %+v", op.Name, sig)
			}
			for _, other := range op.Signatures[:j] {
				if slices.Equal(sig.Inputs, other.Inputs) {
					t.Errorf("%s: ambiguous overloads for %v", op.Name, sig.Inputs)
				}
			}
			for p, arg := range sig.Inputs {
				if arg == "" || op.Inputs[p].Default != nil && arg != Float {
					t.Errorf("%s: invalid type or scalar default on %s", op.Name, op.Inputs[p].Name)
				}
			}
			for _, stage := range []Stage{Vertex, Fragment, Compute} {
				got, err := Infer(op.Name, stage, sig.Inputs)
				if slices.Contains(op.Stages, stage) {
					if err != nil || got != sig.Output {
						t.Errorf("%s %s %v: got %s, %v, want %s", stage, op.Name, sig.Inputs, got, err, sig.Output)
					}
				} else if err == nil {
					t.Errorf("%s allowed in %s", op.Name, stage)
				}
			}
			// Replace every pin with an unknown type in turn. This also
			// checks the diagnostics for partially matching overloads.
			for p := range sig.Inputs {
				args := slices.Clone(sig.Inputs)
				args[p] = "unknown"
				if _, err := Infer(op.Name, op.Stages[0], args); err == nil || !strings.Contains(err.Error(), "("+op.Inputs[p].Name+")") {
					t.Errorf("%s failed to identify invalid pin %s: %v", op.Name, op.Inputs[p].Name, err)
				}
			}
		}
	}
}

func TestOperationMetadataIsolation(t *testing.T) {
	before := Operations()
	for _, op := range Operations() {
		op.Stages[0] = "unknown"
		op.Signatures[0].Output = ""
		if len(op.Signatures[0].Inputs) > 0 {
			op.Signatures[0].Inputs[0] = ""
		}
		if len(op.Requires) > 0 {
			op.Requires[0] = ""
		}
		if len(op.Aliases) > 0 {
			op.Aliases[0] = ""
		}
		for i := range op.Inputs {
			op.Inputs[i].Name = ""
			if d := op.Inputs[i].Default; d != nil {
				*d = 123
			}
		}
	}
	if !reflect.DeepEqual(Operations(), before) {
		t.Fatal("authoring tools can corrupt the compiler's operation table")
	}
}

func TestSemanticTypes(t *testing.T) {
	for _, tc := range []struct {
		op   string
		args []Type
		want Type
	}{
		{"sample", []Type{Texture2D, Sampler, UV}, Vec4},
		{"sample", []Type{ColorTexture, Sampler, UV}, Color},
		{"decode_normal", []Type{Vec4}, TangentNormal},
		{"object_normal", nil, ObjectNormal},
		{"mul", []Type{ObjectNormal, Float}, Vec3},
		{"mul", []Type{Float, ObjectNormal}, Vec3},
		{"decode_object_normal", []Type{Vec4}, ObjectNormal},
		{"atan2", []Type{Float, Float}, Float},
		{"polar_uv", []Type{UV}, UV},
		{"transform_normal", []Type{Mat3, TangentNormal}, WorldNormal},
		{"dot", []Type{WorldNormal, WorldDirection}, Float},
		{"light_direction", []Type{Light}, WorldDirection},
		{"light_intensity", []Type{Light}, Color},
		{"reflect", []Type{WorldDirection, WorldNormal}, WorldDirection},
		{"transform_position", []Type{Mat4, ObjectPosition}, WorldPosition},
		{"sub", []Type{WorldPosition, WorldPosition}, WorldDirection},
		{"project", []Type{Mat4, WorldPosition}, Vec4},
		{"mul", []Type{Mat3, Vec3}, Vec3},
		{"mul", []Type{Color, Float}, Color},
		{"mul", []Type{Float, UV}, UV},
		{"select", []Type{Bool, WorldNormal, WorldNormal}, WorldNormal},
		{"surface", []Type{Color, Float}, Surface},
	} {
		if got, err := Infer(tc.op, Fragment, tc.args); err != nil || got != tc.want {
			t.Errorf("%s%v: got %s %v, want %s", tc.op, tc.args, got, err, tc.want)
		}
	}
}

func TestRejectedConnections(t *testing.T) {
	for _, tc := range []struct {
		op      string
		stage   Stage
		args    []Type
		message string
	}{
		{"nonexistent", Fragment, nil, "unknown operation"},
		{"noise", Vertex, nil, "expects 1"},
		{"position", Vertex, []Type{Float}, "expects 0"},
		{"dot", Fragment, []Type{WorldNormal, TangentNormal}, "direction.world"},
		{"dot", Fragment, []Type{WorldNormal, ObjectNormal}, "direction.world"},
		{"object_normal", Compute, nil, "compute"},
		{"atan2", Fragment, []Type{Float, UV}, "x"},
		{"polar_uv", Fragment, []Type{Vec2}, "uv"},
		{"dot", Fragment, []Type{WorldPosition, WorldNormal}, "position.world"},
		{"fresnel", Fragment, []Type{TangentNormal, WorldDirection, Float}, "normal.world"},
		{"reflect", Fragment, []Type{WorldDirection, Vec3}, "normal.world"},
		{"surface", Fragment, []Type{Vec3, Float}, "color"},
		{"mul", Fragment, []Type{Mat3, Vec4}, "vec3"},
		{"mix", Fragment, []Type{Color, Vec3, Float}, "color"},
		{"add", Vertex, []Type{ObjectPosition, WorldPosition}, "vec3"},
		{"sample", Fragment, []Type{ColorTexture, Sampler, Vec2}, "uv"},
		{"select", Vertex, []Type{Float, Int, Int}, "condition"},
		{"select", Vertex, []Type{Bool, Color, Vec3}, "ifFalse"},
		{"uv", Compute, nil, "compute"},
		{"index", Fragment, nil, "fragment"},
		{"sample", Vertex, []Type{Texture2D, Sampler, UV}, "fragment"},
		{"time", "unknown", nil, "unknown"},
	} {
		got, err := Infer(tc.op, tc.stage, tc.args)
		if err == nil || got != "" || !strings.Contains(err.Error(), tc.message) {
			t.Errorf("%s %s%v: got %q, %v, expected diagnostic containing %q", tc.stage, tc.op, tc.args, got, err, tc.message)
		}
	}
}

func TestOperationRequirements(t *testing.T) {
	for name, cap := range map[string]Capability{
		"sample": Derivatives, "ddx": Derivatives, "ddy": Derivatives, "fwidth": Derivatives,
		"scene_color": SceneColor, "scene_depth": SceneDepth,
	} {
		op, _ := Lookup(name)
		if !slices.Equal(op.Stages, []Stage{Fragment}) || !slices.Equal(op.Requires, []Capability{cap}) {
			t.Errorf("%s missing stage or capability restriction", name)
		}
	}
	if got, err := Infer("sample_level", Compute, []Type{Texture2D, Sampler, UV, Float}); err != nil || got != Vec4 {
		t.Errorf("explicit LOD in compute: %s %v", got, err)
	}
}
