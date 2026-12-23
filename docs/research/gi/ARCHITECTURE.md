# Architecture and invariants

The research code lives in [gilab](../../../src/integration_testing/gilab). Frozen v1 is E17 Visibility as selected at E20. The mesh fixture uses triangle instances, TinyBVH, dot-product cosine sampling, bounded surface storage, fine and persistent lighting layers, and a five-bounce reference. E26 indexes visibility. Its region graph corrects a fine solver that still visits thousands of histories.

## Generation two hypothesis

For fixed diffuse transport, outgoing light satisfies L = D + T L. D is reflected direct radiance. T includes geometry, visibility and the receiver's reflectance. An equivalent irradiance convention puts donor albedo into T and applies the final albedo at lookup. Do not apply albedo twice. Exact change obeys ΔL = ΔD + ΔT L_old + T_new ΔL. A truncated bounce series and a compressed matrix approximate this model. Never build a dense global inverse.

Evaluate stored transport as the main solve. Compare local surface rows with coarser distant exchange, a competing compressed response and a hybrid retaining accurate fine-path measurements where aggregation fails. Keep camera sampling separate from transport whenever possible. Bound storage by the working region. Treat escaped energy as zero in closed-sky fixtures. Never renormalize lost or blocked paths into extra light. Check sample validity at visibility discontinuities. A change to geometry or materials must invalidate derived data or explicitly use a safe rebuild.

Measure construction at runtime with no external bake. A later optional serialized operator may move this work offline. E28 tackles reversible dynamic overlays and E29 many-source injection. Design contiguous stages for NEON/AVX or persistent compute buffers, then prove the allocation with measured work and end-to-end cost. TinyBVH already supplies SIMD intersections. No assumption that Go transport loops are vectorized.

## After E27

Keep the tested operators as controls in [meshgi](../../../src/integration_testing/gilab/meshgi/operator27.go). The [diagnostic](../../../src/integration_testing/gilab/meshgi/resolve27_test.go) evaluates a sampled hit with its own direct term plus the donor's remaining radiance after removing the donor's direct term. With a missing donor the tail is zero. This avoids double counting. It improves the side and oblique views in two reference streams. The next architecture should share this first-bounce information over visible regions, account for hidden receivers and measure approximation error separately from coverage and lag. No candidate is enabled in the shipping renderer.

## Fixed layer outcome

[First-hit alternatives](experiments/fixed-layer.md) share a world grid for incoming light. The first term F includes lamp illumination reflected by the first hit, before final receiver albedo. Propagate F four more times with a cosine operator containing each donor albedo. Preserve zeros for escapes and unsupported paths. Apply the final receiver albedo once. Reuse the texture across camera changes only while the lighting and layout are invariant. The test fixture rebuilds on geometry or screen change.

Separate two requirements in the next design. Hidden reflectors need stable energy transfer on connected mesh surfaces, including both sides of thin partitions. Visible receivers need accurate location, normal and material at the actual hit. Test per-order energy and visibility independently before combining them. Keep arbitrary hit lookup and include off-screen paths even with screen-assisted display. The high-sample diagnostic in visiblefirst_test.go is an offline intervention only.
