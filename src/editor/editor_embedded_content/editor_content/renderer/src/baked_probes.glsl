// Sampling policy travels with the view, including material previews.
// The same field and visibility tests run in either stage.
const float vertexProbeMode = 128.;
layout(location = LAYOUT_BAKED_PROBE) FRAG_INOUT vec4 vertexProbe;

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

#ifdef VERTEX_SHADER
void sampleVertexProbe(vec3 pos, vec3 normal) {
    vertexProbe = vec4(0.);
    if (-sceneIndirect.z >= vertexProbeMode && skyTint.w <= 0. && (fragFlags & 4u) == 0u)
        vertexProbe = bakedIrradiance(pos, normal);
}
#endif
