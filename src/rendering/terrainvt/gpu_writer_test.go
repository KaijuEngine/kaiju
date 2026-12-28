// Copyright (c) 2015-present Brent Farris. MIT License.
package terrainvt

import (
	"math"
	"slices"
	"strings"
	"testing"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

func TestRVTGPUWriterResourcesAndRegisters(t *testing.T) {
	p := &m.RVTProgram{Module: m.Module{Stage: m.Fragment, Outputs: map[string]int{"rvt_color": 4, "rvt_height": 6, "rvt_mask": 7},
		Instructions: []m.Instruction{
			{Op: "param", Name: "rock", Type: m.ColorTexture},
			{Op: "param", Name: "filter", Type: m.Sampler},
			{Op: "uv", Type: m.UV},
			{Op: "param", Name: "scale", Type: m.Float},
			{Op: "sample_level", Type: m.Color, Args: []int{0, 1, 2, 3}},
			{Op: "noise", Type: m.Float, Args: []int{2}},
			{Op: "mul", Type: m.Float, Args: []int{5, 3}},
			{Op: "one_minus", Type: m.Float, Args: []int{5}},
		}}, Samples: map[int]int{4: 0}}
	texture := GPUWriterTexture{Width: 2, Height: 1, RGBA8: []byte{255, 0, 0, 0, 0, 255, 0, 0}}
	lookup := func(_ matrix.Vec2, level matrix.Float) matrix.Vec4 { return matrix.Vec4{.5, .5, 0, level} }
	compile := func() (Writer, *GPUWriter) {
		t.Helper()
		cpu, gpu, err := CompileWriters(p, func(string) (any, bool) { return matrix.Float(.5), true }, []TextureSample{lookup}, []GPUWriterTexture{texture})
		if err != nil {
			t.Fatal(err)
		}
		return cpu, gpu
	}
	cpu, gpu := compile()
	if gpu.Unsupported != "" || len(gpu.Words) == 0 {
		t.Fatal(gpu.Unsupported)
	}
	w := gpu.Words
	if err := gpu.Validate(); err != nil || gpu.InstructionCount() != 6 {
		t.Fatal("invalid GPU program", err)
	}
	for _, i := range []int{0, 1, 8, 19, 20, 38, 39, 40, 41, 44, 45} {
		corrupt := GPUWriter{Words: slices.Clone(w)}
		corrupt.Words[i] = ^uint32(0)
		if corrupt.Validate() == nil {
			t.Fatalf("accepted corrupt word %d", i)
		}
	}
	for size := range len(w) {
		if bad := (&GPUWriter{Words: w[:size]}); bad.Validate() == nil {
			t.Fatalf("accepted truncated writer with %d words", size)
		}
	}
	if w[0] != 6 || w[1] == 0 || w[5] == 0 || w[6] == 0 || w[5] == w[6] || w[1] == w[5] || w[1] == w[6] || w[2]|w[3]|w[4]|w[7] != 0 {
		t.Fatal("outputs", w[:8])
	}
	if w[8]&255 != 1 || w[18]&255 != 24 || w[18]>>24 != 1 || w[23]&255 != 31 {
		t.Fatal("missing UV, sRGB lookup or noise", w)
	}
	for i := 14; i <= 17; i++ {
		if math.Float32frombits(w[i]) != .5 {
			t.Fatal("scalar was not broadcast")
		}
	}
	if w[20] != 38 || !slices.Equal(w[38:], []uint32{2, 1, 2, 0, 1, 1, 8, 10, 0xff, 0xff00, 0xff008080}) {
		t.Fatal("missing mip chain", w)
	}
	v := cpu(Sample{UV: matrix.Vec2{.52, .7}})
	if v.Position[1] <= 0 || matrix.Abs(v.Position[1]*2+v.Mask-1) > .0001 {
		t.Fatal("noise dependency", v)
	}
	p.Instructions[3] = m.Instruction{Op: "const", Type: m.Float, Value: []matrix.Float{0}}
	_, gpu = compile()
	if gpu.Validate() != nil || gpu.Words[40] != 1 || len(gpu.Words) != 47 {
		t.Fatal("unused mips retained for fixed level zero", gpu)
	}
	texture.Width, texture.Height = 4096, 4096
	cpu, gpu = compile()
	if !strings.Contains(gpu.Unsupported, "8 MiB") || len(gpu.Words) != 0 || cpu == nil {
		t.Fatal("missing bounded fallback", gpu)
	}
}

func TestRVTGPUWriterRegisterLimit(t *testing.T) {
	p := &m.RVTProgram{Module: m.Module{Stage: m.Fragment, Outputs: map[string]int{}}}
	for i := range 32 {
		p.Instructions = append(p.Instructions, m.Instruction{Op: "const", Type: m.Float, Value: []matrix.Float{matrix.Float(i)}})
	}
	last := 0
	for i := 1; i < 32; i++ {
		p.Instructions = append(p.Instructions, m.Instruction{Op: "add", Type: m.Float, Args: []int{last, i}})
		last = len(p.Instructions) - 1
	}
	p.Outputs["rvt_height"] = last
	cpu, gpu, err := CompileWriters(p, nil, nil, []GPUWriterTexture{})
	if err != nil || !strings.Contains(gpu.Unsupported, "live values") || cpu(Sample{}).Position[1] != 496 {
		t.Fatal(gpu, err)
	}
	// A much longer chain can reuse the same register.
	p.Instructions = p.Instructions[:1]
	for i := range 511 {
		p.Instructions = append(p.Instructions, m.Instruction{Op: "one_minus", Type: m.Float, Args: []int{i}})
	}
	p.Outputs["rvt_height"] = 511
	_, gpu, err = CompileWriters(p, nil, nil, []GPUWriterTexture{})
	if err != nil || gpu.Unsupported != "" || gpu.Words[0] != 512 || gpu.Words[5] != 1 {
		t.Fatal("last-use register allocation", err)
	}
}
