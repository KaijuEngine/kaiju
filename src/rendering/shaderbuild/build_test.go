package shaderbuild

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"kaijuengine.com/rendering"
)

func TestSplitFlags(t *testing.T) {
	args, err := splitFlags(`-DOIT -DWORLD_TEXT -I"C:\Shader tools\inc" -DVALUE='1 + 2' -O`)
	want := []string{"-DOIT", "-DWORLD_TEXT", `-IC:\Shader tools\inc`, "-DVALUE=1 + 2", "-O"}
	if err != nil || !slices.Equal(args, want) {
		t.Fatalf("split compiler flags = %q, %v", args, err)
	}
	for _, bad := range []string{`-DNAME="broken`, "-o bad.spv", "-obad.spv", "-MD", "-MF dep.txt", "-S", "-E", "@other.txt"} {
		if _, err := splitFlags(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestComputeBuild(t *testing.T) {
	if _, err := exec.LookPath("glslc"); err != nil {
		t.Skip("glslc is not available")
	}
	dir := filepath.Join(t.TempDir(), "shader source")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "example.comp")
	header := filepath.Join(dir, "test.glsl")
	if err := os.WriteFile(header, []byte("#define Z 3\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`#version 450
#include "test.glsl"
layout(local_size_x=X, local_size_y=Y, local_size_z=Z) in;
void main(){}
`), 0644); err != nil {
		t.Fatal(err)
	}
	data := rendering.ShaderData{Name: "compute", Compute: "example.comp", ComputeFlags: "-DX=2 -DY=4", EnableDebug: true}
	deps, err := Dependencies(path, data.ComputeFlags, data.EnableDebug)
	if err != nil || !slices.Contains(deps, path) || !slices.Contains(deps, header) {
		t.Fatalf("watched dependencies = %q, %v", deps, err)
	}
	resolve := func(p string) string { return filepath.Join(dir, p) }
	reflected, binaries, err := Build(data, resolve)
	if err != nil {
		t.Fatal(err)
	}
	if len(binaries) != 1 || len(binaries["Compute"]) == 0 || len(reflected.LayoutGroups) != 1 || reflected.LayoutGroups[0].WorkGroups != [3]uint32{2, 4, 3} {
		t.Fatalf("unexpected compute reflection: %+v", reflected)
	}
	data.Vertex = "example.vert"
	if _, binaries, err = Build(data, resolve); err == nil || binaries != nil {
		t.Fatal("mixed compute and graphics build should fail")
	}
}
