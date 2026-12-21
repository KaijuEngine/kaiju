// The instance table follows TLAS packing order. Its entries index records
// in the same buffer, leaving the 24-bit custom index for cutout tests.
layout(std430, set=0, binding=8) readonly buffer RayInstanceData { uint words[]; } hitData;
layout(std430, set=0, binding=9) readonly buffer RayTexels { uint words[]; } hitTexels;
#ifdef KAIJU_DXR
// DXR indexes a shared mesh buffer in words. Its native vertex stream
// places UVs and colors before normals (see d3d12.Vertex).
layout(std430, binding=11) readonly buffer MeshWords { uint words[]; } meshWords;
#define RayMeshData uint
#define RAY_WORD(mesh,i) meshWords.words[(mesh)+(i)]
#else
layout(buffer_reference, std430, buffer_reference_align=4) readonly buffer RayMeshData { uint words[]; };
#define RAY_WORD(mesh,i) mesh.words[i]
#endif

struct RayMaterial {
    vec3 albedo;
    vec3 emission;
    vec3 normal;
    float roughness;
    float metallic;
    float ao;
};

struct RayVertex {
    vec3 position;
    vec3 normal;
    vec2 uv;
    vec3 tint;
};

vec3 hitUnit(vec3 v, vec3 fallback) {
    float d = dot(v,v);
    return d > 1e-20 ? v * inversesqrt(d) : fallback;
}

vec3 hitLinear(vec3 v) {
    // Match the stock PBR transfer function for authored UNORM textures.
    return mix(pow((v + 0.055) / 1.055, vec3(2.4)), v / 12.92, lessThanEqual(v, vec3(0.04045)));
}

vec3 hitSample(uint tile, vec2 uv, vec3 fallback) {
    if (tile == 0u) return fallback;
    uvec2 size = uvec2(hitTexels.words[tile], hitTexels.words[tile+1u]);
    vec2 p = fract(uv) * vec2(size) - 0.5;
    uvec2 a = uvec2(ivec2(floor(p)) + ivec2(size)) % size;
    uvec2 b = (a + 1u) % size;
    uint row0 = tile + 2u + a.y * size.x;
    uint row1 = tile + 2u + b.y * size.x;
    return mix(
        mix(unpackUnorm4x8(hitTexels.words[row0+a.x]).rgb,
            unpackUnorm4x8(hitTexels.words[row0+b.x]).rgb, fract(p.x)),
        mix(unpackUnorm4x8(hitTexels.words[row1+a.x]).rgb,
            unpackUnorm4x8(hitTexels.words[row1+b.x]).rgb, fract(p.x)), fract(p.y));
}

vec4 hitJointColumn(uint i) {
    return uintBitsToFloat(uvec4(hitData.words[i], hitData.words[i+1u],
        hitData.words[i+2u], hitData.words[i+3u]));
}

vec3 hitVec3(RayMeshData mesh, uint i) {
    return uintBitsToFloat(uvec3(RAY_WORD(mesh,i),RAY_WORD(mesh,i+1u),RAY_WORD(mesh,i+2u)));
}

RayVertex hitVertex(RayMeshData mesh, uint vertex, uint record) {
    // virtual_geometry.Vertex layout is checked by TestRayMaterialLayout.
    uint i = vertex * 27u;
    RayVertex v;
    v.position = hitVec3(mesh, i);
#ifdef KAIJU_DXR
    v.normal = hitVec3(mesh, i+9u);
    v.uv = uintBitsToFloat(uvec2(RAY_WORD(mesh,i+3u), RAY_WORD(mesh,i+4u)));
    v.tint = hitVec3(mesh, i+5u);
#else
    v.normal = hitVec3(mesh, i+3u);
    v.uv = uintBitsToFloat(uvec2(RAY_WORD(mesh,i+10u), RAY_WORD(mesh,i+11u)));
    v.tint = hitVec3(mesh, i+12u);
#endif
    uint joints = hitData.words[record+14u];
    if (joints != 0u) {
        mat4 skin = mat4(0.0);
        for (uint j = 0u; j < 4u; ++j) {
            uint id = RAY_WORD(mesh,i+16u+j);
            float w = uintBitsToFloat(RAY_WORD(mesh,i+20u+j));
            if (w == 0.0) continue;
            mat4 joint = mat4(1.0);
            if (id < joints) {
                uint s = record+16u+id*16u;
                joint = mat4(hitJointColumn(s), hitJointColumn(s+4u), hitJointColumn(s+8u), hitJointColumn(s+12u));
            }
            skin += w*joint;
        }
        v.position = (skin*vec4(v.position,1.0)).xyz;
        v.normal = hitUnit(transpose(inverse(mat3(skin))) * v.normal, v.normal);
    }
    return v;
}

RayMaterial rayMaterial(uint instanceID, uint primitive, vec2 barycentrics,
                        mat4x3 worldToObject, vec3 rayDirection) {
    RayMaterial result = RayMaterial(vec3(0.5), vec3(0.0), -rayDirection, 1.0, 0.0, 1.0);
    uint rec = hitData.words[instanceID];
    if (rec == 0u || primitive >= hitData.words[rec+5u]) return result;
#ifdef KAIJU_DXR
    uint vertices = hitData.words[rec], indices = hitData.words[rec+2u];
#else
    RayMeshData vertices = RayMeshData(uvec2(hitData.words[rec],hitData.words[rec+1u]));
    RayMeshData indices = RayMeshData(uvec2(hitData.words[rec+2u],hitData.words[rec+3u]));
#endif
    uint i = primitive*3u;
    uvec3 ids = uvec3(RAY_WORD(indices,i),RAY_WORD(indices,i+1u),RAY_WORD(indices,i+2u));
    if (any(greaterThanEqual(ids, uvec3(hitData.words[rec+4u])))) return result;
    RayVertex a = hitVertex(vertices, ids.x, rec);
    RayVertex b = hitVertex(vertices, ids.y, rec);
    RayVertex c = hitVertex(vertices, ids.z, rec);
    vec3 w = vec3(1.0-barycentrics.x-barycentrics.y, barycentrics);
    vec2 uv = w.x*a.uv + w.y*b.uv + w.z*c.uv;
    vec3 tint = unpackUnorm4x8(hitData.words[rec+10u]).rgb * (w.x*a.tint + w.y*b.tint + w.z*c.tint);
    vec3 diffuse = hitSample(hitData.words[rec+6u],uv,vec3(1.0));
    if (hitData.words[rec+15u] == 0u) diffuse = hitLinear(diffuse);
    result.albedo = clamp(diffuse * tint, 0.0, 1.0);
    vec3 orm = hitSample(hitData.words[rec+8u], uv, vec3(1.0));
    result.ao = orm.r;
    result.metallic = clamp(orm.b * uintBitsToFloat(hitData.words[rec+11u]),0.0,1.0);
    result.roughness = clamp(orm.g * uintBitsToFloat(hitData.words[rec+12u]),0.045,1.0);
    float strength = uintBitsToFloat(hitData.words[rec+13u]);
    if (strength > 0.0)
        result.emission = strength * hitLinear(hitSample(hitData.words[rec+9u],uv,vec3(0.0)));

    vec3 e1 = b.position-a.position, e2 = c.position-a.position;
    mat3 nmat = transpose(mat3(worldToObject));
    vec3 n = hitUnit(nmat*(w.x*a.normal+w.y*b.normal+w.z*c.normal),
        hitUnit(nmat*cross(e1,e2), -rayDirection));
    // Reconstruct the tangent frame from the actual hit triangle. This also
    // handles mirrored UVs and retains smooth normals when UVs degenerate.
    vec3 mapValue = hitSample(hitData.words[rec+7u],uv,vec3(1.0));
    vec3 tn = mapValue * 2.0 - 1.0;
    if (any(lessThan(mapValue,vec3(0.999))) && dot(tn,tn) > 0.0001) {
        vec2 d1 = b.uv-a.uv, d2 = c.uv-a.uv;
        float orientation = sign(d1.x*d2.y-d1.y*d2.x);
        mat3 model = inverse(mat3(worldToObject));
        vec3 t = model * (e1*d2.y - e2*d1.y) * orientation;
        vec3 bitangent = model * (e2*d1.x - e1*d2.x) * orientation;
        t = hitUnit(t - n*dot(t,n),vec3(0.0));
        vec3 perpendicular = cross(n,t);
        bitangent = perpendicular * sign(dot(perpendicular,bitangent));
        n = hitUnit(mat3(t,bitangent,n) * tn, n);
    }
    result.normal = dot(n,rayDirection)>0.0 ? -n : n;
    return result;
}
