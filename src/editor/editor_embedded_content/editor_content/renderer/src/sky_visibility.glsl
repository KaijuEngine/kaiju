// RGBA8 bent direction and unoccluded solid angle, two camera-centred cascades.
layout(std430, set=0, binding=8) readonly buffer SkyProbes {
	uint probes[];
} skyProbes;

// Matches lighting.ProbeField.Sample. Each region is ordered fine to coarse.
// A negative sceneIndirect.z selects this baked field instead of screen bounce.
layout(std430, set=0, binding=14) readonly buffer BakedProbeData {
    uvec4 data[];
} bakedProbes;

// Two aligned 16-byte reads per tap. Keep the corner offsets constant so
// the compiler selects the right visibility channels without a branch.
vec4 bakedTap(uint a, vec3 f, vec3 normal, vec3 corner) {
    vec3 d = f-corner;
    vec3 t = 1.-abs(d);
    float behind = dot(d,normal);
    float w = t.x*t.y*t.z*(1.-smoothstep(0.,.25,behind));
    if (w<=0.) return vec4(0.);
    uvec4 lo = bakedProbes.data[a];
    uvec4 hi = bakedProbes.data[a+1u];
    vec4 xy = unpackUnorm4x8(hi.z);
    vec4 z = unpackUnorm4x8(hi.w);
    vec3 reach = mix(vec3(xy.xz,z.x),vec3(xy.yw,z.y),corner);
    vec3 limit = behind>0. ? mix(reach-.002,vec3(1.),greaterThanEqual(reach,vec3(1.))) : reach+.01;
    w = any(greaterThan(abs(d),limit)) ? 0. : w*z.w;
    vec2 aa = unpackHalf2x16(lo.x);
    vec2 ab = unpackHalf2x16(lo.y);
    vec2 bb = unpackHalf2x16(lo.z);
    vec2 cc = unpackHalf2x16(lo.w);
    vec2 cd = unpackHalf2x16(hi.x);
    vec2 dd = unpackHalf2x16(hi.y);
    vec3 rgb = vec3(aa,ab.x) + vec3(ab.y,bb)*normal.x
             + vec3(cc,cd.x)*normal.y + vec3(cd.y,dd)*normal.z;
    return w*vec4(rgb,1.);
}

vec4 bakedIrradiance(vec3 pos, vec3 normal) {
    vec4 result = vec4(0.);
    uint count = bakedProbes.data[0].x;
    for (uint i=0u; i<count; ++i) {
        vec4 grid = uintBitsToFloat(bakedProbes.data[1u+2u*i]);
        uvec4 size = bakedProbes.data[2u+2u*i];
        vec3 p = (pos-grid.xyz)*grid.w;
        vec3 border = min(p,vec3(size.xyz)-1.-p);
        float edge = min(border.x,min(border.y,border.z));
        if (edge<=0.) continue;
        uvec3 q = uvec3(p);
        vec3 f = fract(p);
        uint row = 2u*size.x, plane = row*size.y;
        uint a = (size.w>>2u)+2u*q.x+row*q.y+plane*q.z;
        vec4 sum = bakedTap(a,f,normal,vec3(0,0,0))
                 + bakedTap(a+2u,f,normal,vec3(1,0,0))
                 + bakedTap(a+row,f,normal,vec3(0,1,0))
                 + bakedTap(a+row+2u,f,normal,vec3(1,1,0))
                 + bakedTap(a+plane,f,normal,vec3(0,0,1))
                 + bakedTap(a+plane+2u,f,normal,vec3(1,0,1))
                 + bakedTap(a+plane+row,f,normal,vec3(0,1,1))
                 + bakedTap(a+plane+row+2u,f,normal,vec3(1,1,1));
        if (sum.w<1e-5) continue;
        float fade = (1.-result.a)*smoothstep(0.,1.,edge);
        result += fade*vec4(max(sum.xyz/sum.w,vec3(0.)),1.);
        if (result.a>=1.) break;
    }
    return result;
}

vec4 skyRow(int a, float t) {
	return mix(unpackUnorm4x8(skyProbes.probes[a]), unpackUnorm4x8(skyProbes.probes[a+1]), t);
}

vec4 skySampleGrid(vec3 cell, int level, int n) {
	vec3 q = clamp(cell - 0.5, vec3(0), vec3(float(n) - 1.001));
	ivec3 k = ivec3(q);
	vec3 f = fract(q);
	int a = 16 + level*n*n*n + k.x + n*(k.y + n*k.z);
	vec4 z0 = mix(skyRow(a, f.x), skyRow(a+n, f.x), f.y);
	a += n*n;
	vec4 z1 = mix(skyRow(a, f.x), skyRow(a+n, f.x), f.y);
	return mix(z0, z1, f.z);
}

float skyCoverage(vec3 p, float n) {
	vec3 edge = min(p, vec3(n) - p);
	return smoothstep(1.0, n*0.21, min(edge.x, min(edge.y, edge.z)));
}

vec4 skyVisibility(vec3 pos, vec3 normal) {
	int n = int(skyParams.x);
	// Rays start one cell above the probe. Never interpolate a probe below
	// the receiver cell, even at a grid boundary or on a normal-mapped floor.
	vec3 offset = vec3(normal.x*0.3, 0.5, normal.z*0.3);
	vec3 coarse = (pos - skyGrids[1].xyz) * skyGrids[1].w + offset;
	float farWeight = skyCoverage(coarse, float(n));
	vec4 clearSky = vec4(.5, 1, .5, 1);
	if (farWeight <= 0.0) return clearSky;
	vec4 sky = mix(clearSky, skySampleGrid(coarse, 1, n), farWeight);
	vec3 fine = (pos - skyGrids[0].xyz) * skyGrids[0].w + offset;
	float nearWeight = skyCoverage(fine, float(n));
	if (nearWeight > 0.0) {
		vec4 detail = skySampleGrid(fine, 0, n);
		// Preserve distant roof coverage without multiplying the two estimates.
		detail.w = min(detail.w, mix(sky.w, 1.0, .3));
		sky = mix(sky, detail, nearWeight);
	}
	return sky;
}
