// The short fallback descriptor has at most four words. Its contents
// belong to a different buffer and must never be read as a GI header.
layout(std430, set=0, binding=12) readonly buffer SurfaceIllumination {
	uint words[];
} surfaceGI;

// Word 2 is zero for the vertex lattice, a grid size for the spatial
// lookup or this tag for the packed chart stream.
const uint giVisibleTag = 0x56495331u;
const uint giCacheTag = 0x53434636u;
const uint giChartTag = 0x43485254u;
