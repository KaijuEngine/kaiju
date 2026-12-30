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
    a *= ray.reciprocal;
    b *= ray.reciprocal;
    // A parallel axis has reciprocal 1. Keep the interval nonempty
    // exactly when its slab contains the origin, including either face.
    vec3 enter = mix(min(a,b), vec3(0.0), ray.parallel);
    vec3 leave = mix(max(a,b), mix(vec3(0.0), vec3(limit),
                     lessThanEqual(max(a,-b),vec3(0.0))), ray.parallel);
    return max(max(enter.x, enter.y), max(enter.z, 0.001)) <=
           min(min(leave.x, leave.y), min(leave.z, limit));
}

// Solve a + u(b-a) + v(c-a) = origin + t*direction by scalar triple
// products. Keep both face orientations and reject degenerate triangles.
bool softwareTriangle(SoftwareRay ray, uint vertices, uint indices, uint positions, float limit,
                      out float t, out vec2 uv) {
    uvec3 address = positions + uvec3(0,3,6);
    if (positions == 0u) {
        address = vertices + 9u*uvec3(softTree.words[indices],
            softTree.words[indices+1u], softTree.words[indices+2u]);
    }
    vec3 a = softwarePoint(address.x);
    vec3 ab = softwarePoint(address.y) - a;
    vec3 ac = softwarePoint(address.z) - a;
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
    uint scene = node;
    uint end = scene + softTree.words[scene+3u];
    SoftwareRay ray = softwareRay(origin,direction);
    uint resume = 0u, meshEnd = 0u, placement = 0u, hit = 0u;
    uint vertices = 0u, indices = 0u, mask = 0u;
    // Use one traversal loop for both trees. A lane that misses a mesh
    // can continue through placements while its neighbors are in a mesh.
    // Meshes precede the placement tree, with just one return address.
    while (node < end) {
        if (node == meshEnd) {
            node = resume;
            meshEnd = 0u;
            ray = softwareRay(origin,direction);
            continue;
        }
        uint next = node + softTree.words[node+3u];
        // Both misses and interior hits advance without touching leaf data.
        // Make that the common path so mixed lanes can rejoin immediately.
        uint tag = softTree.words[node+7u];
        bool inside = softwareBox(ray,node,distanceToHit);
        if (!inside || tag == 0u) {
            node = inside ? node+8u : next;
            continue;
        }
        if (node >= scene) {
            placement = node;
            resume = next;
            vertices = softTree.words[node+9u];
            indices = softTree.words[node+10u];
            mask = softTree.words[node+11u];
            mat4x3 transform = mat4x3(softwarePoint(node+12u), softwarePoint(node+15u),
                                      softwarePoint(node+18u), softwarePoint(node+21u));
            // Preserve the world ray parameter through scale and shear.
            ray = softwareRay(transform * vec4(origin,1.0), mat3(transform) * direction);
            node = softTree.words[node+8u];
            meshEnd = node + softTree.words[node+3u];
            continue;
        }
        // Indexed leaves end after the IDs. Larger leaves also contain
        // three contiguous xyz positions per triangle in the same order.
        uint positions = node + 8u + tag;
        for (uint j = 0u; j < tag; ++j) {
            uint primitive = softTree.words[node+8u+j];
            float t;
            vec2 uv;
            uint at = positions < next ? positions + 9u*j : 0u;
            if (!softwareTriangle(ray,vertices,indices+3u*primitive,at,distanceToHit,t,uv)) continue;
            if (!rayMaskedHit(mask,primitive,uv)) continue;
            if (visibilityOnly) return true;
            distanceToHit = t;
            hit = placement;
            primitiveID = primitive;
            bary = uv;
        }
        node = next;
    }
    if (hit == 0u) return false;
    // Only the closest hit needs a normal transform. Avoid carrying
    // two complete matrices through traversal for every ray.
    instanceID = softTree.words[hit+7u]-1u;
    worldToObject = mat4x3(softwarePoint(hit+12u), softwarePoint(hit+15u),
                            softwarePoint(hit+18u), softwarePoint(hit+21u));
    return true;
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
