// Post runs on the resolved color grid. Positions, normals and distortion
// remain in the active raster rectangle of the shared attachments.
ivec2 rasterTexel(ivec2 pixel, ivec2 outputSize) {
	#ifndef KAIJU_CAMERA_COMPUTE
	// Direct targets share the active raster with the composite. Only
	// temporal upscaling needs to map from a larger output grid.
	if (postLens.w < 0.0) return pixel;
#endif
	vec2 extent = abs(postRuntime.xy);
	if (max(extent.x, extent.y) <= 1.0) return pixel;
	return min(ivec2((vec2(pixel)+0.5) * extent / vec2(outputSize)), ivec2(extent)-1);
}
