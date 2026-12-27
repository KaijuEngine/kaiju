// Copyright (c) 2015-present Brent Farris. MIT License.

package dxil

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"kaijuengine.com/rendering/coordinates"
	"kaijuengine.com/rendering/spirv"
)

// Compile invokes spirv-cross and dxc at build time. Stage is one of the
// engine's shader stage names. For linked graphics use CompileFragment so
// optimized-out fragment varyings don't change the signature packing.
func Compile(spv []byte, stage string) ([]byte, error) {
	switch stage {
	case "Vertex":
		return compile(spv, spirv.Vertex, "vs_6_0", nil)
	case "Fragment":
		return compile(spv, spirv.Fragment, "ps_6_0", nil)
	case "Compute":
		return compile(spv, spirv.Compute, "cs_6_0", nil)
	default:
		return nil, fmt.Errorf("DXIL: unsupported shader stage %q", stage)
	}
}

// CompileFragment preserves the producer's output layout when only a
// subset is consumed. vertex and spv must be the final SPIR-V modules.
func CompileFragment(spv, vertex []byte) ([]byte, error) {
	vs, err := translate(vertex, spirv.Vertex)
	if err != nil {
		return nil, err
	}
	return compile(spv, spirv.Fragment, "ps_6_0", vs)
}

func compile(spv []byte, model spirv.ExecutionModel, profile string, vs []byte) ([]byte, error) {
	src, err := translate(spv, model)
	if err != nil {
		return nil, err
	}
	if vs != nil {
		if src, err = linkFragment(src, vs); err != nil {
			return nil, err
		}
	}
	dir, err := os.MkdirTemp("", "kaiju-dxil-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, "shader.hlsl"), src, 0600); err != nil {
		return nil, err
	}
	cmd := exec.Command("dxc", "-E", "main", "-T", profile, "-HV", "2018",
		"-pack-prefix-stable", "-Qstrip_reflect", "-Fo", "shader.dxil", "shader.hlsl")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("dxc %s: %w: %s", profile, err, bytes.TrimSpace(out))
	}
	return os.ReadFile(filepath.Join(dir, "shader.dxil"))
}

func translate(spv []byte, model spirv.ExecutionModel) ([]byte, error) {
	m, err := spirv.Parse(spv)
	if err != nil {
		return nil, err
	}
	layout, err := m.Reflect("main", model)
	if err != nil {
		return nil, err
	}
	for _, d := range layout.Descriptors {
		if d.Count == 0 || d.Count > registerStride || d.Binding > ^uint32(0)/registerStride {
			return nil, fmt.Errorf("DXIL: unsupported set %d binding %d with count %d", d.Set, d.Binding, d.Count)
		}
	}
	args := []string{"-", "--hlsl", "--shader-model", "60", "--entry", "main"}
	if model == spirv.Vertex {
		args = append(args, coordinates.Direct3DVertexY, "--hlsl-flatten-matrix-vertex-input-semantics")
	}
	cmd := exec.Command("spirv-cross", args...)
	cmd.Stdin = bytes.NewReader(spv)
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	src, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("spirv-cross: %w: %s", err, strings.TrimSpace(diagnostics.String()))
	}
	return remap(bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))), nil
}

var (
	resourceRegister = regexp.MustCompile(`\bregister\([tsu][0-9]+`)
	implicitBuffer   = regexp.MustCompile(`(?m)^cbuffer \w+$`)
)

func remap(src []byte) []byte {
	src = resourceRegister.ReplaceAllFunc(src, func(match []byte) []byte {
		const prefix = len("register(t")
		n, _ := strconv.ParseUint(string(match[prefix:]), 10, 32)
		return strconv.AppendUint(bytes.Clone(match[:prefix]), uint64(Register(uint32(n))), 10)
	})
	// SPIRV-Cross doesn't assign registers to its synthesized cbuffers.
	src = implicitBuffer.ReplaceAllFunc(src, func(match []byte) []byte {
		if string(match) == "cbuffer SPIRV_Cross_NumWorkgroups" {
			return []byte(string(match) + " : register(b1, space1)")
		}
		return []byte(string(match) + " : register(b0, space1)")
	})
	if bytes.Contains(src, []byte("umulExtended(")) {
		src = append([]byte(umulExtended), src...)
	}
	return src
}

// SPIRV-Cross leaves OpUMulExtended as a GLSL call. Implement it with
// 16-bit limbs to avoid requiring hardware shaderInt64 in the VFX scheduler.
const umulExtended = `
void umulExtended(uint a, uint b, out uint high, out uint low)
{
    uint a0 = a & 65535u, a1 = a >> 16u;
    uint b0 = b & 65535u, b1 = b >> 16u;
    uint cross0 = a1 * b0 + ((a0 * b0) >> 16u);
    uint cross1 = a0 * b1 + (cross0 & 65535u);
    high = a1 * b1 + (cross0 >> 16u) + (cross1 >> 16u);
    low = a * b;
}
`
