# Directional and spot donor verification

**Four CPU tests passed after two fixes.** The tests cover source conversion, the lighting formula at an unobstructed donor, shadow rays, and updates to a 16-order renderer atlas. I checked against the [PBR source](../../../../src/editor/editor_embedded_content/editor_content/renderer/src/pbr_lighting.glsl) without launching a GPU or measuring frame times.

Run from `src` with the default float32 build.

```powershell
go test -count=1 -p 1 -v -run '^Test(SunVisibilityAndSpotFalloff|SourceTransitions|SourceShaderProbe|SurfaceSourceChannels)$' ./rendering/gi/incident ./rendering
```

## Independent direct-light calculation

The [field probe](../../../../src/rendering/gi/incident/source_test.go) samples a donor at (0,0,1) facing −Z. Sun direction (−4,0,3) and radiance (5,0,0) give a cosine of 0.6 and contribution (3,0,0). Its ray misses the small opposing triangle.

The spot at (−0.3,0,0.6) points along +Z. Its distance is 0.5, the projected cosine is 0.8 and attenuation denominator is 1 + 0.5 + 4 × 0.25 = 2.5. Cone cosines 0.9 and 0.7 give a weight of 0.5. At 95% of cluster radius, the shader's smoothstep multiplies by a further 0.5. Applying those factors to (25,50,75) gives (2,4,6). Compare linear donor illumination before material reflectance, division by π and transport.

| Combined case | Expected RGB | [Field](../../../../src/rendering/gi/incident/field.go) RGB |
|---|---|---|
| Radius 0.5 / 0.95 | 5, 4, 6 | 5.000004, 4.000007, 6.000011 |
| Exactly at range 0.5 | 3, 0, 0 | 3, 0, 0 |
| Unbounded | 7, 8, 12 | 7.000001, 8.000003, 12.000004 |

All three errors have vector length below 0.0001. The existing tests also check blocked rays, cone falloff, blackout, invalid inputs and return to daylight.

## Renderer conversion

The [renderer test](../../../../src/rendering/surface_gi_sources_test.go) uses two facing square meshes, 168 directions, 0.35 donor cells and temporal propagation enabled. A red directional light and a blue spot enter through [surfaceGPU.update](../../../../src/rendering/surface_gi_vulkan.go). The test reads the actual atlas words before upload. It rejects nonfinite or negative samples and checks active channels and exact restoration.

| Operation | Positive sites R, G, B | Cumulative solves |
|---|---|---:|
| Both lights, clustering off | 60, 0, 60 | 1 |
| Shift only the directional shadow camera position | 60, 0, 60 | 1 |
| Enable clustering with spot radius 0.45 | 60, 0, 0 | 2 |
| Set radius to −1 | 60, 0, 60 | 3 |
| Spot only | 0, 0, 60 | 4 |
| Remove all lights | 0, 0, 0 | 5 |
| Restore both | 60, 0, 60 | 6 |

Feedback age remained zero. Moving the directional position, switching to an unbounded range and returning from darkness all reproduced the initial atlas exactly.

## Failures reproduced and corrected

- With the unbounded spot directed along (−0.00005,0,0), the original field normalized the vector and returned zero. For squared length ≤10⁻⁸, the shader uses a receiver-dependent fallback, giving (8,16,24) at this donor. The field now rejects that direction before changing its solution. This makes the unsupported case explicit. It does not emulate the fallback.
- [Light.SetClusterRange](../../../../src/rendering/light.go) specifies that nonpositive radii are unbounded. Passing −1 while clustering was enabled initially rejected the entire light list with `incident: invalid point light`. The renderer now converts negative radii to zero before submission. The repeated atlas check passed.

The measured build consumes the selected [view light list](../../../../src/rendering/global_shader_data.go), limited to 20 entries. These checks do not establish camera-independent selection in larger scenes, shader execution on hardware, or equivalence between geometric donor visibility and raster shadow filtering. They also leave near-coincident point and spot positions untested.

## Emissive surfaces

The compact profile samples the native PBR emissive map or the stock Studio emissiveMap with its emission scale. Each visible first hit integrates that linear emitted radiance with receiver cosine and proposal density. There is no emitter diffuse factor. The resulting incident RGB per site joins the reflected direct term before further propagation. The sampler is discarded after construction. A changed material or multiplier rebuilds the solution. An optional array costs 12 bytes per site at float32 when any value is positive.

Run `go test -count=1 ./rendering/gi/incident ./rendering -run 'TestEmissiveIntegral|TestCold|TestSurfaceGIEmissiveEdit|TestSurfaceGIOriginalFaceIndices'` from src. An otherwise black square emitting red at strength two illuminates a black receiver without lamps. The center should receive 1.10825 red with a 0.03 quadrature allowance. Inserting a black blocker makes the receiver dark. A map with red 128 at strength three samples about 0.64758 linear red. The renderer edit test checks positive output and a fresh blackout after removing emission. These tests cover stock factors on synthetic geometry. They do not evaluate arbitrary graph nodes, minification or a changing source in a playable mobile room.

## Post-measurement source changes

The ordinary host now collects active world sources in pool order for GI-enabled views independently of the camera-selected direct light list. The frame owns the values. More than 20 active diffuse lights cause an explicit fallback. Sky-only views keep their own key. The view still applies the primary directional override. Legacy orders-zero diagnostics remain reflection-only and omit material emission.

Stock PBR donor evaluation includes interpolated mesh RGB. Recompile Studio materials so unsupported custom expressions do not advertise surface GI support. Successfully published surface lighting suppresses screen-space bounce for that frame. A pending hardware GI pass takes priority. Allocation retries preserve the validated CPU field. Reported storage still excludes deferred retirement, global mesh and texture caches, allocator overhead and transient work. Repeat the packaged tests after recooking.
