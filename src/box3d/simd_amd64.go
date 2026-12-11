// SPDX-FileCopyrightText: 2026 Erin Catto
// SPDX-License-Identifier: MIT

//go:build amd64

package box3d

import "golang.org/x/sys/cpu"

// b3HasAVX2 is initialized once from CPUID/XGETBV via golang.org/x/sys/cpu.
// Box3D's AVX2 path uses strictly non-FMA VMULPS+VADDPS so W8 is bit-exact with W4.
var b3HasAVX2 bool

func init() {
	b3HasAVX2 = cpu.X86.HasAVX2
}

func b3DetectSIMDWidth() int {
	if b3HasAVX2 {
		return b3SIMDWidth8
	}
	return b3SIMDWidth4
}

// IsAVX2Available reports whether the CPU supports AVX2 8-wide SIMD execution.
func IsAVX2Available() bool {
	return b3HasAVX2
}
