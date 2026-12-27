package offscreen

import (
	"bytes"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestInvalidModule(t *testing.T) {
	if err := Run([]byte("bad"), []uint32{9}, 1, 1); err == nil {
		t.Fatal("accepted an invalid shader")
	}
}

func TestComputeReadback(t *testing.T) {
	if os.Getenv("KAIJU_TEST_VULKAN") == "" {
		t.Skip("set KAIJU_TEST_VULKAN=1 to run a compute pass")
	}
	compiler, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("Vulkan SDK glslc unavailable")
	}
	const shader = `#version 450
layout(local_size_x=1,local_size_y=1) in;
layout(std430, set=0,binding=0) buffer Words { uint data[]; };
void main() {
    uint i=gl_GlobalInvocationID.y*gl_NumWorkGroups.x+gl_GlobalInvocationID.x;
    data[i] += i + 1u;
}`
	cmd := exec.Command(compiler, "-fshader-stage=compute", "-", "-o", "-")
	cmd.Stdin = strings.NewReader(shader)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	spirv, err := cmd.Output()
	if err != nil {
		t.Fatalf("glslc: %v: %s", err, stderr.String())
	}
	data := []uint32{2, 3, 4, 5, 6, 7}
	for range 2 {
		if err := Run(spirv, data, 3, 2); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(data, []uint32{4, 7, 10, 13, 16, 19}) {
		t.Fatalf("got %v", data)
	}
	switch runtime.GOOS {
	case "windows", "linux", "darwin":
		for _, id := range []string{"invalid", "ffffffff:ffffffff"} {
			t.Setenv("KAIJU_GPU_ID", id)
			if err := Run(spirv, data, 3, 2); err == nil || !strings.Contains(err.Error(), "KAIJU_GPU_ID") {
				t.Fatalf("expected adapter selection error for %q, got %v", id, err)
			}
		}
	}
}
