//go:build (windows || linux || darwin) && !android && !ios

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Cross-compile this package's Android-only test. Send the small SPIR-V
// module as hex because some adb versions truncate binary standard input.
func TestBasisTextureAndroidASTC(t *testing.T) {
	if os.Getenv("KAIJU_TEST_ANDROID_ASTC") != "1" {
		t.Skip("set KAIJU_TEST_ANDROID_ASTC=1 for an attached arm64 Android device")
	}
	// Pin all subsequent calls, including cleanup, to one device.
	// get-serialno honors ANDROID_SERIAL and refuses ambiguous devices.
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "adb", "get-serialno").Output()
	serial := strings.TrimSpace(string(out))
	if err != nil || serial == "" || serial == "unknown" {
		t.Fatalf("connect one authorized device or set ANDROID_SERIAL: %v", err)
	}
	adb := func(args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "adb", append([]string{"-s", serial}, args...)...)
	}
	if abi, err := adb("shell", "getprop", "ro.product.cpu.abilist64").CombinedOutput(); err != nil || !bytes.Contains(abi, []byte("arm64-v8a")) {
		t.Fatalf("expected an arm64 Android device, got %s (%v)", abi, err)
	}
	if emulator, err := adb("shell", "getprop", "ro.kernel.qemu").Output(); err != nil || strings.TrimSpace(string(emulator)) == "1" {
		t.Fatalf("expected physical Android hardware (%v)", err)
	}

	compiler := exec.CommandContext(ctx, "glslc", "-fshader-stage=compute", "-", "-o", "-")
	compiler.Stdin = strings.NewReader(astcSampleShader)
	compiler.Stderr = os.Stderr
	spv, err := compiler.Output()
	if err != nil {
		t.Fatal("glslc: ", err)
	}
	binary := filepath.Join(t.TempDir(), "astc.test")
	build := exec.CommandContext(ctx, "go", "test", "-c", "-ldflags=-s -w", "-o", binary, ".")
	build.Env = append(os.Environ(), "GOOS=android", "GOARCH=arm64", "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build Android test: %v\n%s", err, out)
	}

	dir := "/data/local/tmp/kaiju-astc-" + rand.Text()
	if out, err := adb("shell", "mkdir", dir).CombinedOutput(); err != nil {
		t.Fatalf("create test directory: %v\n%s", err, out)
	}
	remote := dir + "/astc.test"
	t.Cleanup(func() {
		// The test context has already been cancelled when cleanup runs.
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "adb", "-s", serial, "shell", "rm", "-f", remote, "&&", "rmdir", dir)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("cleanup %s: %v\n%s", dir, err, out)
		}
	})
	if out, err := adb("push", binary, remote).CombinedOutput(); err != nil {
		t.Fatalf("adb push: %v\n%s", err, out)
	}
	cmd := adb("shell", "-T", "chmod", "700", remote, "&&", "KAIJU_TEST_ASTC_SHADER="+hex.EncodeToString(spv),
		remote, "-test.v", "-test.run=^TestBasisTextureAndroidASTC$", "-test.timeout=90s")
	result, err := cmd.CombinedOutput()
	t.Logf("Android Vulkan\n%s", result)
	if err != nil {
		t.Fatalf("Android ASTC test failed: %v", err)
	}
	// An empty selection or a skipped device test can still exit with 0.
	for _, name := range basisTextureNames {
		if !bytes.Contains(result, []byte("--- PASS: TestBasisTextureAndroidASTC/"+name+" (")) {
			t.Fatalf("missing Android ASTC result for %s", name)
		}
	}
}

// Pack each mip immediately after the previous level, largest first.
const astcSampleShader = `#version 450
layout(local_size_x=8, local_size_y=8) in;
layout(binding=0) uniform sampler2D img;
layout(std430, binding=1) writeonly buffer Samples { uint rgba[]; };
void main() {
    ivec2 xy = ivec2(gl_LocalInvocationID.xy);
    int offset = 0;
    for (int mip = 0; mip < 4; mip++) {
        int w = 8 >> mip;
        if (xy.x < w && xy.y < w)
            rgba[offset + xy.y*w + xy.x] = packUnorm4x8(texelFetch(img, xy, mip));
        offset += w*w;
    }
}`
