// Compute coverage from a single raster sample. The editor accumulates
// these samples before compositing the line over any camera effects.
const uint outlineFlag = 0x00000001u;
// Matches shader_data_registry.ShaderDataStandardOutlineGroupMask
const uint outlineGroupMask = 0x007FFF00u;
const uint occupiedFlag = 0x40000000u;
const uint selectedFlags = outlineFlag | occupiedFlag;
const vec3 outlineColor = vec3(251.0/255.0, 84.0/255.0, 43.0/255.0);
// Pixels of solid outline drawn outside of the selected silhouette, the pixel
// after that is faded to anti-alias the outer edge of the line
const float outlineWidth = 2.0;
const int outlineReach = 2;
// Fraction of camera depth that two surfaces can differ by and still be
// considered to be at the same depth (contact points, coplanar surfaces)
const float depthTolerance = 0.001;

uint gBufferFlags(vec4 pos) {
	return floatBitsToUint(pos.w);
}

bool isOccupied(uint flags) {
	return (flags & occupiedFlag) != 0u;
}

bool isSelected(uint flags) {
	return (flags & selectedFlags) == selectedFlags;
}

// Selection identity, unselected surfaces return 0 which no selection uses
uint selectionKey(uint flags) {
	return isSelected(flags) ? (flags & outlineGroupMask) | outlineFlag : 0u;
}

#include "camera_scene.glsl"

bool isCoplanar(vec4 aPos, ivec2 aTexel, vec4 bPos, ivec2 bTexel) {
	vec3 aNml = texelFetch(textures[2], sceneTexel(aTexel), 0).xyz;
	vec3 bNml = texelFetch(textures[2], sceneTexel(bTexel), 0).xyz;
	float tolerance = max(cameraDepth(aPos), cameraDepth(bPos)) * depthTolerance;
	vec3 delta = bPos.xyz - aPos.xyz;
	return abs(dot(aNml, delta)) <= tolerance && abs(dot(bNml, delta)) <= tolerance;
}

// True when the surface in front is not hidden behind the surface in back, so
// the silhouette of front should be drawn over back
bool isVisibleOver(vec4 frontPos, ivec2 frontTexel, vec4 backPos, ivec2 backTexel) {
	if (!isOccupied(gBufferFlags(backPos))) {
		return true;
	}
	if (cameraDepth(frontPos) <= cameraDepth(backPos) * (1.0 + depthTolerance)) {
		return true;
	}
	return isCoplanar(frontPos, frontTexel, backPos, backTexel);
}

float selectionCoverage(ivec2 texel, ivec2 gBufferMax, vec4 centerPos) {
	uint centerKey = selectionKey(gBufferFlags(centerPos));
	// Squared distance to the closest selected pixel whose silhouette this
	// pixel sits outside of
	float nearest = 1e9;
	// How much of the immediate neighborhood is outside of this pixel's
	// selection, used to soften the inside edge of the line
	float innerCoverage = 0.0;
	for (int y = -outlineReach; y <= outlineReach; y++) {
		for (int x = -outlineReach; x <= outlineReach; x++) {
			float dist2 = float(x*x + y*y);
			if (dist2 == 0.0 || dist2 >= (outlineWidth + 1.0) * (outlineWidth + 1.0)) {
				continue;
			}
			ivec2 neighborTexel = clamp(texel + ivec2(x, y), ivec2(0), gBufferMax);
			vec4 neighborPos = texelFetch(textures[1], sceneTexel(neighborTexel), 0);
			uint neighborKey = selectionKey(gBufferFlags(neighborPos));
			if (neighborKey == centerKey) {
				continue;
			}
			if (neighborKey != 0u && dist2 < nearest
				&& isVisibleOver(neighborPos, neighborTexel, centerPos, texel)) {
				nearest = dist2;
			}
			if (centerKey != 0u && abs(x) <= 1 && abs(y) <= 1
				&& isVisibleOver(centerPos, texel, neighborPos, neighborTexel)) {
				innerCoverage += 1.0 / 8.0;
			}
		}
	}
	return max(
		clamp(outlineWidth + 1.0 - sqrt(nearest), 0.0, 1.0), innerCoverage);
}
