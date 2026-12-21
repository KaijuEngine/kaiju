package dxil

import (
	"bytes"
	"os"
	"os/exec"
	"testing"
)

const renderer = "../../editor/editor_embedded_content/editor_content/renderer"

func TestRegisters(t *testing.T) {
	in := []byte("register(b0, space0) register(t1, space0) register(s2, space0) register(u10, space2)\ncbuffer Push\ncbuffer SPIRV_Cross_NumWorkgroups")
	want := "register(b0, space0) register(t32, space0) register(s64, space0) register(u320, space2)\ncbuffer Push : register(b0, space1)\ncbuffer SPIRV_Cross_NumWorkgroups : register(b1, space1)"
	if got := string(remap(in)); got != want {
		t.Errorf("unexpected register map: %s", got)
	}
}

func TestCompile(t *testing.T) {
	if _, err := Compile(nil, "Geometry"); err == nil {
		t.Fatal("accepted unsupported stage")
	}
	if _, err := Compile(nil, "Compute"); err == nil {
		t.Fatal("accepted empty binary")
	}
	for _, tool := range []string{"dxc", "spirv-cross"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
	read := func(file string) []byte {
		b, err := os.ReadFile(renderer + "/spv/" + file + ".spv")
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	check := func(b []byte, err error) {
		t.Helper()
		if err != nil || !bytes.HasPrefix(b, []byte("DXBC")) {
			t.Fatalf("expected DXIL container, got %d bytes, %v", len(b), err)
		}
	}
	vs := read("pbr.vert")
	check(Compile(vs, "Vertex"))
	check(CompileFragment(read("pbr_transparent.frag"), vs))
	check(Compile(read("vfx_schedule.comp"), "Compute"))
	if _, err := Compile(vs, "Fragment"); err == nil {
		t.Fatal("accepted wrong stage")
	}
}
