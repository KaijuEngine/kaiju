package shaderbuild

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
)

func TestOptimizedCustomShaderKeepsModelRecord(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("glslc is not available")
	}
	dir := t.TempDir()
	resolve := func(name string) string { return filepath.Join(dir, name) }
	for name, code := range map[string]string{
		"model.vert": `#version 450
layout(location=0) in vec3 position;
layout(location=8) in mat4 model;
void main(){ gl_Position = vec4(position, 1); }`,
		"model.frag": `#version 450
layout(location=0) out vec4 color;
void main(){ color = vec4(1); }`,
	} {
		if err := os.WriteFile(resolve(name), []byte(code), 0644); err != nil {
			t.Fatal(err)
		}
	}
	data := rendering.ShaderData{Name: "model", Vertex: "model.vert", Fragment: "model.frag", VertexFlags: "-O"}
	optimized, _, err := Build(data, resolve)
	if err != nil {
		t.Fatal(err)
	}
	sd := optimized.Compile()
	if !sd.UsesProperties() || sd.Stride() != 64 || len(sd.ToAttributeDescription(8)) != 0 {
		t.Fatalf("optimized model-only shader lost its host record: %+v", sd.InstanceLayout)
	}
	// Changing an unpublished compute draft to graphics must clear the
	// obsolete stage before property validation checks the pipeline type.
	optimized.ComputeSpv = "old-compute"
	optimized.VertexFlags = ""
	next, _, err := Build(optimized, resolve)
	if err != nil {
		t.Fatal(err)
	}
	cache := rendering.NewShaderCache(nil, nil)
	cache.Shader(sd)
	if next.ComputeSpv != "" || cache.ValidateReload(next.Compile()) != nil {
		t.Fatal("restoring the model input changed the draw contract")
	}
}

func TestCustomPropertyBuildAndReload(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("glslc is not available")
	}
	dir := t.TempDir()
	resolve := func(p string) string { return filepath.Join(dir, p) }
	write := func(path, src string) {
		t.Helper()
		if err := os.WriteFile(resolve(path), []byte(src), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("custom.vert", `#version 450
layout(location=0) in vec3 position;
layout(location=8) in mat4 model;
layout(location=12) in vec4 tint;
#ifdef RETYPE
layout(location=13) in uint strength;
#else
layout(location=13) in float strength;
#endif
layout(location=14) in vec3 bias;
layout(location=15) in mat4 hiddenMatrix;
layout(location=19) in float hiddenArray[2];
layout(location=0) out vec4 color;
void main(){
    gl_Position = model * vec4(position + bias, 1);
    color = tint;
#ifndef SKIP
    color *= float(strength);
#endif
}`)
	write("custom.frag", `#version 450
layout(location=0) in vec4 color;
layout(location=0) out vec4 outputColor;
void main(){ outputColor = color; }`)
	d, _, err := Build(rendering.ShaderData{Name: "custom", Vertex: "custom.vert", Fragment: "custom.frag"}, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Properties) != 3 || !d.Properties[0].Color || d.Properties[1].Label != "strength" || d.Properties[2].ID != "loc14" {
		t.Fatalf("unexpected reflected inputs %+v", d.Properties)
	}
	d.Properties[1].Label = "Intensity"
	d.Properties[1].Default[0] = 1
	cache := rendering.NewShaderCache(nil, nil)
	shader, _ := cache.Shader(d.Compile())
	draw := shader_data_registry.CreateForShader(shader).(*rendering.PropertyDrawInstance)
	if err := draw.SetProperty("loc13", 0.25); err != nil {
		t.Fatal(err)
	}
	if err := draw.SetProperty("loc14", []any{1, 2, 3}); err != nil {
		t.Fatal(err)
	}
	for _, flags := range []string{"-O -DSKIP", "-O"} {
		d.VertexFlags = flags
		next, _, err := Build(d, resolve)
		if err != nil {
			t.Fatal(err)
		}
		sd := next.Compile()
		if err := cache.ValidateReload(sd); err != nil {
			t.Fatal(err)
		}
		cache.ReloadShader(sd)
		fields := draw.Properties()
		if len(fields) != 3 || !fields[0].Color || fields[1].Label != "Intensity" || fields[1].Active != (flags == "-O") {
			t.Fatalf("%s metadata: %+v", flags, fields)
		}
		if v, _ := draw.Property("loc13"); v != float32(0.25) {
			t.Fatalf("%s lost intensity: %v", flags, v)
		}
		if v, _ := draw.Property("loc14"); v != (matrix.Vec3{1, 2, 3}) {
			t.Fatalf("%s lost bias: %v", flags, v)
		}
		found := false
		for _, a := range sd.ToAttributeDescription(8) {
			if a.Location == 14 {
				found = a.Offset == 84
			}
		}
		if !found {
			t.Fatalf("bias missing or repacked in %s", flags)
		}
		d = next
	}
	d.VertexFlags = "-DRETYPE"
	if _, _, err := Build(d, resolve); err == nil {
		t.Fatal("accepted incompatible live input")
	}
	if v, _ := draw.Property("loc13"); v != float32(0.25) {
		t.Fatalf("failed rebuild changed live data: %v", v)
	}
}
