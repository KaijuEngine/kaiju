// Copyright (c) 2015-present Brent Farris. MIT License.

package materials

import (
	"hash/fnv"
	"strconv"
)

// VirtualTexture describes an opted-in texture asset. The editable graph
// keeps its original texture parameter, including its sampler and UVs.
type VirtualTexture struct {
	Width, Height      int
	UDIMCols, UDIMRows int
	Linear             bool
	TextureID          uint32
}

// NeedsGrid reports whether ordinary sampling of the original 1001 tile
// would omit part of a UDIM set.
func (v VirtualTexture) NeedsGrid() bool { return v.UDIMCols > 1 || v.UDIMRows > 1 }

// VirtualTextureID uses the canonical asset ID so path aliases and different
// materials requesting the same product produce the same feedback token.
func VirtualTextureID(id string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(id))
	return max(1, h.Sum32())
}

// VirtualSample identifies an ordinary combined sampler. Its original slot
// remains available as a coarse fallback and for unstreamed Stage overrides.
type VirtualSample struct {
	Slot               int
	Nearest            bool
	UDIMCols, UDIMRows int
}

func (e *rendererEmitter) virtualSample(source string, args []string, table int, sample VirtualSample) string {
	uv := args[2]
	dx, dy, level := "vec2(0.0)", "vec2(0.0)", "0.0"
	explicit := len(args) > 3
	if explicit {
		level = args[3]
	} else if e.Stage == Fragment {
		// Take gradients before the repeat seam or any divergent page lookup.
		dx, dy = callExpr("dFdx", uv), callExpr("dFdy", uv)
	}
	grid := callExpr("vec2", strconv.Itoa(max(1, sample.UDIMCols))+".0", strconv.Itoa(max(1, sample.UDIMRows))+".0")
	return callExpr("kaijuVirtualSample", source, "textures["+strconv.Itoa(table)+"]", "textures["+strconv.Itoa(table+1)+"]",
		uv, dx, dy, level, strconv.FormatBool(explicit || e.Stage == Vertex), strconv.FormatBool(sample.Nearest), grid)
}

// SamplesRVT identifies fragment programs that need a GPU request channel
// even when there are no streaming texture slots.
func (m Module) SamplesRVT() bool {
	if m.Stage == Fragment {
		for _, ins := range m.Instructions {
			if isRVTSample(ins.Op) {
				return true
			}
		}
	}
	return false
}

const virtualFeedbackGLSL = `
#define KAIJU_VT_FEEDBACK
layout(std430, set=0, binding=30) buffer KaijuVTFeedback {
    uint requests[];
} kaijuVTFeedback;

void kaijuRecordVT(sampler2D pageTable, ivec2 header, ivec2 page, int mip) {
    uvec2 idBytes = uvec2(texelFetch(pageTable, header, 0).rg * 255.0 + 0.5);
    uint id = idBytes.x | (idBytes.y << 8);
    if (id == 0u || id > 1023u) return;
    uint word = (id << 22) | (uint(min(mip, 15)) << 18) | (uint(page.y) << 9) | uint(page.x);
    uint bucket = (word * 2654435769u) >> 18;
    // A fixed hash alone can starve the same page on every frame.
    for (uint probe = 0u; probe < 3u; ++probe) {
        uint previous = atomicCompSwap(kaijuVTFeedback.requests[bucket], 0u, word);
        if (previous == 0u || previous == word) return;
        bucket = (bucket + 1u) & 16383u;
    }
    atomicExchange(kaijuVTFeedback.requests[bucket], word);
}

void kaijuRequestVT(sampler2D pageTable, ivec2 page, int mip) {
    if (any(notEqual(ivec2(gl_FragCoord.xy) & 3, ivec2(0)))) return;
    kaijuRecordVT(pageTable, ivec2(1, 0), page, mip);
}
`

const runtimeFeedbackGLSL = `
void kaijuRequestRVT(sampler2D pageTable, vec3 point, vec2 uv, float tileTexels, float virtualSide, bool valid) {
    // Compute gradients before divergent bounds tests. Request missing
    // coverage too, so a surface can refine from an empty parent page.
    ivec2 dims = textureSize(pageTable, 0);
    vec2 texels = point.xz * (virtualSide * tileTexels);
    vec2 dx = dFdx(texels), dy = dFdy(texels);
    float rho2 = max(dot(dx, dx), dot(dy, dy));
    if (any(notEqual(ivec2(gl_FragCoord.xy) & 3, ivec2(0))) ||
        !valid || virtualSide < 8.0 || virtualSide > 512.0 ||
        !all(greaterThanEqual(point, vec3(0.0))) || !all(lessThanEqual(point, vec3(1.0)))) return;
    int mip = int(clamp(0.5 * log2(max(rho2, 1.0)), 0.0, float(findMSB(int(virtualSide)))));
    kaijuRecordVT(pageTable, ivec2(7, dims.y - 1), ivec2(uv) >> mip, mip);
}
`

// The table stores a two-texel header followed by vertically stacked mip
// grids. Slots contain a 128-pixel page with four texels of gutter per edge.
// Both resources are RGBA8 UNORM. Color inputs use the graph's usual decode.
const virtualSamplerGLSL = `
vec4 kaijuVirtualLevel(sampler2D pageTable, sampler2D atlas, ivec2 baseSize,
                       vec2 uv, int requested, int last, bool nearest, bool feedback) {
    ivec2 tableSize = textureSize(pageTable, 0);
    ivec2 atlasSize = textureSize(atlas, 0);
    int row = 1;
    for (int i = 0; i <= last; ++i) {
        ivec2 dims = max(baseSize >> i, ivec2(1));
        if (i >= requested) {
            vec2 pixel = fract(uv) * vec2(dims);
            ivec2 tile = min(ivec2(pixel), dims - 1) / 128;
            ivec2 address = tile + ivec2(0, row);
#ifdef KAIJU_VT_FEEDBACK
            // A dormant texture retains just its header and coarse source.
            // It still needs a request even when the address has no row.
            if (feedback && i == requested) kaijuRequestVT(pageTable, tile, i);
#endif
            if (any(greaterThanEqual(address, tableSize))) break;
            ivec4 entry = ivec4(texelFetch(pageTable, address, 0) * 255.0 + 0.5);
            if (entry.a == 255 && entry.b >= i && entry.b <= last &&
                all(lessThan(entry.rg, atlasSize / 136))) {
                // Ancestor tiles can have a different fractional position,
                // especially when either source dimension is odd.
                ivec2 resident = max(baseSize >> entry.b, ivec2(1));
                vec2 local = mod(fract(uv) * vec2(resident), 128.0);
                vec2 physical = vec2(entry.rg * 136 + 4) + local;
                if (nearest) return texelFetch(atlas, ivec2(physical), 0);
                return textureLod(atlas, physical / vec2(atlasSize), 0.0);
            }
        }
        row += (dims.y + 127) / 128;
    }
    // An invalid table or a missing mip tail must not sample an unrelated slot.
    return vec4(-1.0);
}

vec4 kaijuVirtualSample(sampler2D source, sampler2D pageTable, sampler2D atlas,
                        vec2 uv, vec2 dx, vec2 dy, float level, bool explicitLevel, bool nearest, vec2 grid) {
    ivec2 tableSize = textureSize(pageTable, 0);
    // A 1x1 sentinel preserves ordinary Stage replacement UVs. A 2x1
    // marker selects the stitched fallback on devices without feedback.
    // Dormant 2x2 headers retain their original grid and feedback ID.
    if (tableSize.x > 1) {
        // Kaiju starts at the upper left. UDIM 1001 is at the lower left.
        uv = (uv + vec2(0.0, grid.y - 1.0)) / grid;
        dx /= grid;
        dy /= grid;
    }
    if (all(greaterThan(tableSize, ivec2(1)))) {
        ivec4 header = ivec4(texelFetch(pageTable, ivec2(0), 0) * 255.0 + 0.5);
        ivec2 dims = header.rb + 256 * header.ga + 1;
        int last = findMSB(max(dims.x, dims.y));
        vec2 gx = dx * vec2(dims), gy = dy * vec2(dims);
        float rho2 = max(dot(gx, gx), dot(gy, gy));
        float lod = clamp(explicitLevel ? level : 0.5 * log2(max(1.0, rho2)), 0.0, float(last));
        int lo = int(lod + (nearest ? 0.5 : 0.0));
        vec4 color = kaijuVirtualLevel(pageTable, atlas, dims, uv, lo, last, nearest, true);
        if (color.a >= 0.0) {
            if (nearest || lo >= last || fract(lod) == 0.0) return color;
            vec4 other = kaijuVirtualLevel(pageTable, atlas, dims, uv, lo + 1, last, false, true);
            return other.a < 0.0 ? color : mix(color, other, fract(lod));
        }
    }
    if (explicitLevel) return textureLod(source, uv, level);
    return textureGrad(source, uv, dx, dy);
}
`
