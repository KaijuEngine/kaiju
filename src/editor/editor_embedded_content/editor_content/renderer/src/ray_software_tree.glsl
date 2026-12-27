// See ray_software_tree.go. All offsets are in uint words. Geometry and
// material interpolation address the same compact, already posed vertices.
vec3 softwarePoint(uint at) {
    return uintBitsToFloat(uvec3(softTree.words[at], softTree.words[at+1u], softTree.words[at+2u]));
}

struct SoftwareRay {
    vec3 origin;
    vec3 direction;
    vec3 reciprocal;
    bvec3 parallel;
};

SoftwareRay softwareRay(vec3 origin, vec3 direction) {
    bvec3 parallel = equal(direction, vec3(0.0));
    vec3 reciprocal = 1.0 / mix(direction, vec3(1.0), parallel);
    return SoftwareRay(origin, direction, reciprocal, parallel);
}

// Intersect the three slab intervals with the caller's ray segment.
// Parallel rays on the face of a box must not produce 0 * infinity.
bool softwareBox(SoftwareRay ray, uint node, float limit) {
    vec3 a = softwarePoint(node) - ray.origin;
    vec3 b = softwarePoint(node+4u) - ray.origin;
    if (any(greaterThan(mix(vec3(0.0), max(a,-b), ray.parallel), vec3(0.0)))) return false;
    a *= ray.reciprocal;
    b *= ray.reciprocal;
    vec3 enter = mix(min(a,b), vec3(0.001), ray.parallel);
    vec3 leave = mix(max(a,b), vec3(limit), ray.parallel);
    return max(max(enter.x, enter.y), max(enter.z, 0.001)) <=
           min(min(leave.x, leave.y), min(leave.z, limit));
}

// Solve a + u(b-a) + v(c-a) = origin + t*direction by scalar triple
// products. Keep both face orientations and reject degenerate triangles.
bool softwareTriangle(SoftwareRay ray, uint vertices, uint indices, float limit,
                      out float t, out vec2 uv) {
    vec3 a = softwarePoint(vertices + 9u*softTree.words[indices]);
    vec3 ab = softwarePoint(vertices + 9u*softTree.words[indices+1u]) - a;
    vec3 ac = softwarePoint(vertices + 9u*softTree.words[indices+2u]) - a;
    vec3 normal = cross(ab,ac);
    float denominator = dot(ray.direction,normal);
    if (denominator == 0.0) return false;
    vec3 offset = a - ray.origin;
    vec3 side = cross(offset,ray.direction);
    vec3 solution = vec3(dot(side,ac), -dot(side,ab), dot(offset,normal)) / denominator;
    t = solution.z;
    uv = solution.xy;
    return t >= 0.001 && t < limit && uv.x >= 0.0 && uv.y >= 0.0 && uv.x + uv.y <= 1.0;
}

bool softwareTrace(vec3 origin, vec3 direction, float limit, bool visibilityOnly,
                   out float distanceToHit, out uint instanceID, out uint primitiveID,
                   out vec2 bary, out mat4x3 worldToObject) {
    distanceToHit = limit;
    uint node = softTree.words[0];
    if (node == 0u || limit <= 0.001) return false;
    SoftwareRay world = softwareRay(origin,direction);
    uint end = node + softTree.words[node+3u];
    while (node < end) {
        uint next = node + softTree.words[node+3u];
        if (!softwareBox(world,node,distanceToHit)) {
            node = next;
            continue;
        }
        uint tag = softTree.words[node+7u];
        if (tag == 0u) {
            node += 8u;
            continue;
        }
        uint mesh = softTree.words[node+8u];
        uint vertices = softTree.words[node+9u];
        uint indices = softTree.words[node+10u];
        uint mask = softTree.words[node+11u];
        mat4x3 transform = mat4x3(softwarePoint(node+12u), softwarePoint(node+15u),
                                  softwarePoint(node+18u), softwarePoint(node+21u));
        // Preserve the world ray parameter through scale and shear.
        SoftwareRay local = softwareRay(transform * vec4(origin,1.0), mat3(transform) * direction);
        uint meshEnd = mesh + softTree.words[mesh+3u];
        while (mesh < meshEnd) {
            uint skip = mesh + softTree.words[mesh+3u];
            if (!softwareBox(local,mesh,distanceToHit)) {
                mesh = skip;
                continue;
            }
            uint count = softTree.words[mesh+7u];
            if (count == 0u) {
                mesh += 8u;
                continue;
            }
            for (uint j = 0u; j < count; ++j) {
                uint primitive = softTree.words[mesh+8u+j];
                float t;
                vec2 uv;
                if (!softwareTriangle(local,vertices,indices+3u*primitive,distanceToHit,t,uv)) continue;
                if (!rayMaskedHit(mask,primitive,uv)) continue;
                if (visibilityOnly) return true;
                distanceToHit = t;
                instanceID = tag-1u;
                primitiveID = primitive;
                bary = uv;
                worldToObject = transform;
            }
            mesh = skip;
        }
        node = next;
    }
    return distanceToHit < limit;
}

bool softwareHit(vec3 origin, vec3 direction, float limit, out float distanceToHit,
                 out uint instanceID, out uint primitiveID, out vec2 bary, out mat4x3 worldToObject) {
    return softwareTrace(origin,direction,limit,false,distanceToHit,instanceID,primitiveID,bary,worldToObject);
}

bool softwareBlocked(vec3 origin, vec3 direction, float limit) {
    float t;
    uint instanceID, primitiveID;
    vec2 bary;
    mat4x3 worldToObject;
    return softwareTrace(origin,direction,limit,true,t,instanceID,primitiveID,bary,worldToObject);
}
