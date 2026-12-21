// Copyright (c) 2015-present Brent Farris. MIT License.

// Package dxil cooks Direct3D shaders from the same SPIR-V modules that
// drive Vulkan and Kaiju's reflection. Packaged games load compiled bytecode.
package dxil

//go:generate go run ./internal/gen

// Register maps a SPIR-V texture, sampler or storage binding to the start
// of its D3D register range. Each set retains its own register space.
// Constant buffers keep their original b register.
func Register(binding uint32) uint32 { return binding * registerStride }

const registerStride = 32
