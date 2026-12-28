// Copyright (c) 2015-present Brent Farris. MIT License.
package terrainvt

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
	"slices"

	m "kaijuengine.com/materials"
	"kaijuengine.com/matrix"
)

// GPUWriterTexture describes the same sampled image as the CPU callback.
// RGBA8 allows a fast copy of mip zero for uncompressed data textures.
type GPUWriterTexture struct {
	Width, Height, Cols, Rows int
	Nearest, BaseOnly, Float  bool
	RGBA8                     []byte
}

// GPUWriter stores one relocatable word stream per material instance.
// A nonempty Unsupported explains why the page needs the CPU evaluator.
type GPUWriter struct {
	Words       []uint32
	Unsupported string
}

const gpuWriterWords = 8 * 1024 * 1024 / 4

func (g *GPUWriter) InstructionCount() int {
	if g == nil || len(g.Words) == 0 || g.Words[0] > 512 {
		return 0
	}
	return int(g.Words[0])
}

// Validate bounds every index and offset the compute program can follow.
// The batch renderer calls it once per distinct writer before submission.
func (g *GPUWriter) Validate() error {
	count := g.InstructionCount()
	if count == 0 || g.Unsupported != "" || len(g.Words) < 8+5*count || len(g.Words) > gpuWriterWords {
		return fmt.Errorf("invalid GPU RVT writer program")
	}
	w := g.Words
	var initialized [32]bool
	initialized[0] = true
	for i := range count {
		at := 8 + 5*i
		code, dst, width := w[at]&255, (w[at]>>8)&255, (w[at]>>16)&255
		if int(code) >= len(writerOpcodes) || dst == 0 || dst >= 32 || width < 1 || width > 4 {
			return fmt.Errorf("invalid GPU RVT writer instruction %d", i)
		}
		if code != 0 {
			for j := range 4 {
				src := (w[at+1] >> (8 * j)) & 255
				if src >= 32 || !initialized[src] {
					return fmt.Errorf("invalid GPU RVT writer operand %d", i)
				}
			}
		}
		initialized[dst] = true
		if op := writerOpcodes[code]; op == "sample" || op == "sample_level" {
			addr := w[at+2]
			if addr < uint32(8+5*count) || addr >= uint32(len(w)) || !validWriterTexture(w[addr:]) {
				return fmt.Errorf("invalid GPU RVT writer texture at instruction %d", i)
			}
		}
	}
	for _, reg := range w[1:8] {
		if reg >= 32 || !initialized[reg] {
			return fmt.Errorf("invalid GPU RVT writer output register")
		}
	}
	return nil
}

func validWriterTexture(words []uint32) bool {
	if len(words) < 7 {
		return false
	}
	w, h, n, flags := words[0], words[1], words[2], words[3]
	if w == 0 || h == 0 || w > gpuWriterWords/h || n == 0 || n > uint32(bits.Len32(max(w, h))) || 6+n > uint32(len(words)) || flags > 3 || words[4] == 0 || words[5] == 0 {
		return false
	}
	start := 6 + n
	for i := range n {
		if words[6+i] != start {
			return false
		}
		pixels := w * h
		if flags&2 != 0 {
			pixels *= 4
		}
		start += pixels
		if start > uint32(len(words)) {
			return false
		}
		w, h = max(1, w/2), max(1, h/2)
	}
	return true
}

// Opcode order matches renderer/src/rvt_writer.glsl. The runtime program
// is repacked at bind time and is never serialized into the material.
var writerOpcodes = []string{
	"const", "uv", "world_position", "normal", "vertex_color", "view", "vec2", "vec3", "vec4", "color",
	"make_uv", "rgb", "xyz", "x", "y", "z", "w", "rvt_world_normal", "decode_normal", "decode_object_normal",
	"fresnel", "reflect", "refract", "sample", "sample_level", "srgb_to_linear", "luminance", "rotate_uv", "polar_uv", "atan2",
	"gradient", "noise", "checker", "greater", "less", "equal", "and", "or", "not", "select",
	"cross", "dot", "length", "normalize", "add", "sub", "mul", "div", "pow", "min",
	"max", "clamp", "saturate", "one_minus", "abs", "floor", "fract", "sin", "cos", "sqrt",
	"exp", "log", "mix", "step", "smoothstep",
}

func unsupportedWriter(format string, args ...any) *GPUWriter {
	return &GPUWriter{Unsupported: fmt.Sprintf(format, args...)}
}

// Header is the instruction count and seven output registers. Each
// instruction is five words, either opcode + four floats or opcode +
// packed sources and an optional texture offset relative to the program.
func packGPUWriter(p *m.RVTProgram, initial []matrix.Vec4, textures []TextureSample, images []GPUWriterTexture) *GPUWriter {
	out := make([]uint32, 8, 8+len(initial)*5)
	last := make([]int, len(initial))
	reg := make([]uint32, len(initial))
	var used [32]bool
	used[0] = true // zero operand and unconnected output
	for i, ins := range p.Instructions {
		for _, a := range ins.Args {
			last[a] = i
		}
	}
	for _, id := range p.Outputs {
		last[id] = len(initial)
	}
	refs := make(map[int][]int)
	maxMip := make(map[int]int)
	for id, ins := range p.Instructions {
		op := ins.Op
		width := componentCount(ins.Type)
		if op == "param" {
			if ins.Type == m.Texture2D || ins.Type == m.Sampler || ins.Type == m.ColorTexture {
				continue
			}
			op = "const"
		}
		if op == "length" || op == "dot" {
			width = componentCount(p.Instructions[ins.Args[0]].Type)
		}
		code := slices.Index(writerOpcodes, op)
		if code < 0 {
			return unsupportedWriter("GPU RVT writer does not support %s", op)
		}
		var data [4]uint32
		for i, a := range ins.Args {
			data[0] |= reg[a] << (8 * i)
			if last[a] == id && reg[a] != 0 {
				used[reg[a]] = false
			}
		}
		dst := slices.Index(used[:], false)
		if dst < 0 {
			return unsupportedWriter("GPU RVT writer exceeds 31 simultaneously live values at instruction %d", id)
		}
		used[dst], reg[id] = true, uint32(dst)
		word := uint32(code | dst<<8 | width<<16)
		if op == "const" {
			for i, x := range initial[id] {
				data[i] = math.Float32bits(float32(x))
			}
		} else if slot, ok := p.Samples[id]; ok {
			refs[slot] = append(refs[slot], len(out)+2)
			if op == "sample_level" {
				// A fixed zero is common for terrain weights. Avoid
				// materializing lower mips that the graph cannot read.
				level := p.Instructions[ins.Args[3]]
				lod := 31
				if level.Op == "const" {
					lod = int(matrix.Ceil(matrix.Clamp(level.Value[0], 0, 31)))
				}
				maxMip[slot] = max(maxMip[slot], lod)
			}
			if ins.Type == m.Color {
				word |= 1 << 24
			}
		}
		out = append(out, word, data[0], data[1], data[2], data[3])
		out[0]++
	}
	for i, name := range []string{"rvt_color", "rvt_normal", "rvt_roughness", "rvt_specular", "rvt_height", "rvt_mask", "rvt_displacement"} {
		if id, ok := p.Outputs[name]; ok {
			out[1+i] = reg[id]
		}
	}
	for slot, sample := range textures {
		if len(refs[slot]) == 0 {
			continue
		}
		if slot >= len(images) {
			return unsupportedWriter("GPU RVT writer missing texture %d", slot)
		}
		img := images[slot]
		for _, i := range refs[slot] {
			out[i] = uint32(len(out))
		}
		out = img.appendWords(out, sample, maxMip[slot])
		if out == nil {
			return unsupportedWriter("GPU RVT writer exceeds 8 MiB at texture %d (%dx%d)", slot, img.Width, img.Height)
		}
	}
	return &GPUWriter{Words: out}
}

func (img GPUWriterTexture) appendWords(out []uint32, sample TextureSample, maxMip int) []uint32 {
	w, h := img.Width, img.Height
	if w < 1 || h < 1 || w > gpuWriterWords/h {
		return nil
	}
	cols, rows := max(img.Cols, 1), max(img.Rows, 1)
	levels, count := 1, w*h
	for levels <= maxMip && !img.BaseOnly && (w > 1 || h > 1) {
		w, h = max(1, w/2), max(1, h/2)
		levels++
		count += w * h
	}
	flags := uint32(0)
	if img.Nearest {
		flags |= 1
	}
	if img.Float {
		flags |= 2
		count *= 4
	}
	header := 6 + levels
	if len(out)+header+count > gpuWriterWords {
		return nil
	}
	base := len(out)
	out = slices.Grow(out, header+count)
	out = append(out, uint32(img.Width), uint32(img.Height), uint32(levels), flags, uint32(cols), uint32(rows))
	out = out[:base+header]
	w, h = img.Width, img.Height
	for mip := range levels {
		out[base+6+mip] = uint32(len(out) - base)
		if mip == 0 && !img.Float && len(img.RGBA8) >= 4*w*h {
			for i := range w * h {
				out = append(out, binary.LittleEndian.Uint32(img.RGBA8[i*4:]))
			}
		} else {
			for y := range h {
				for x := range w {
					uv := matrix.Vec2{(matrix.Float(x) + .5) * matrix.Float(cols) / matrix.Float(w), (matrix.Float(y)+.5)*matrix.Float(rows)/matrix.Float(h) - matrix.Float(rows-1)}
					pixel := sample(uv, matrix.Float(mip))
					if img.Float {
						for _, v := range pixel {
							out = append(out, math.Float32bits(float32(v)))
						}
					} else {
						var rgba uint32
						for k, v := range pixel {
							rgba |= uint32(pack(v)) << (k * 8)
						}
						out = append(out, rgba)
					}
				}
			}
		}
		w, h = max(1, w/2), max(1, h/2)
	}
	return out
}
