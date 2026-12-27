// Copyright (c) 2015-present Brent Farris. MIT License.

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SPIRV-Cross translates inline queries but not the ray tracing stages.
// Keep the integrator, masks, hit shading and filters in shared GLSL. For
// the DXR library only, link the four native entry points below in place
// of the compute launcher and the first-bounce inline query.
func dxrShaders() (map[string][]byte, error) {
	dir, err := os.MkdirTemp("", "kaiju-dxr-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	out := make(map[string][]byte)
	compile := func(name, profile, source string) error {
		if err := os.WriteFile(filepath.Join(dir, "ray.hlsl"), []byte(source), 0600); err != nil {
			return err
		}
		cmd := exec.Command("dxc", "-T", profile, "-HV", "2018", "-Fo", "ray.dxil", "ray.hlsl")
		cmd.Dir = dir
		if log, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %w: %s", name, err, log)
		}
		data, err := os.ReadFile(filepath.Join(dir, "ray.dxil"))
		out[name] = data
		return err
	}
	for _, stage := range []string{"effects", "indirect", "resolve"} {
		var diag bytes.Buffer
		cmd := exec.Command("glslc", "--target-env=vulkan1.2", "-DKAIJU_DXR", "ray_"+stage+".comp", "-o", "-")
		cmd.Dir = filepath.Join(renderer, "src")
		cmd.Stderr = &diag
		spv, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("glslc: %w: %s", err, diag.String())
		}
		cmd = exec.Command("spirv-cross", "-", "--hlsl", "--shader-model", "65")
		cmd.Stdin = bytes.NewReader(spv)
		cmd.Stderr = &diag
		raw, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("spirv-cross: %w: %s", err, diag.String())
		}
		source := strings.ReplaceAll(string(raw), "\r\n", "\n")
		// t0 through t3 are the four G-buffer SRVs. Move the TLAS out
		// of that range and make the implicit push constant register explicit.
		source = strings.Replace(source, "register(t1,", "register(t10,", 1)
		source = strings.Replace(source, "cbuffer Settings\n", "cbuffer Settings : register(b0)\n", 1)
		if err := compile("dxr_"+stage, "cs_6_5", source); err != nil {
			return nil, err
		}
		if stage == "indirect" {
			before, query, ok := strings.Cut(source, "IndirectHit queryIndirect(")
			_, after, end := strings.Cut(query, "\n}\n")
			body, _, launcher := strings.Cut(after, "[numthreads(")
			if !ok || !end || !launcher {
				return nil, fmt.Errorf("DXR: cannot identify indirect query and compute entry point")
			}
			if err := compile("dxr_library", "lib_6_5", before+traceRay+body+rayEntries); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

const traceRay = `
IndirectHit queryIndirect(float3 origin, float3 direction, float limit)
{
    RayDesc ray = {origin, 0.001f, direction, limit};
    IndirectHit payload = (IndirectHit)0;
    TraceRay(geometry, RAY_FLAG_NONE, 255, 0, 0, 0, ray, payload);
    return payload;
}
`

const rayEntries = `
[shader("raygeneration")]
void RayGen() {
    gl_GlobalInvocationID = DispatchRaysIndex();
    comp_main();
}

[shader("miss")]
void Miss(inout IndirectHit payload) {
    payload.distanceToHit = -1;
}

[shader("closesthit")]
void ClosestHit(inout IndirectHit payload, BuiltInTriangleIntersectionAttributes hit) {
    payload.surface = rayMaterial(InstanceIndex(), PrimitiveIndex(), hit.barycentrics,
                                  WorldToObject4x3(), WorldRayDirection());
    payload.distanceToHit = RayTCurrent();
}

[shader("anyhit")]
void AnyHit(inout IndirectHit payload, BuiltInTriangleIntersectionAttributes hit) {
    if (!rayMaskedHit(InstanceID(), PrimitiveIndex(), hit.barycentrics))
        IgnoreHit();
}
`
