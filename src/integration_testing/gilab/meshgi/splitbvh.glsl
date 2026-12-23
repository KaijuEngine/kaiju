// splitBVH in splitbvh_test.go emits a depth-first stream in d[].
// Node = low.xyz, escape words, high.xyz, triangle count (zero for branches).
// Leaf payload = vertex, edge1, edge2 in world space for each triangle.
vec3 splitBVHRead(uint i) {
    return uintBitsToFloat(uvec3(d[i], d[i+1u], d[i+2u]));
}

// direction is the full segment from the offset receiver to the source.
bool splitBlocked(vec3 origin, vec3 direction) {
    const float limit = 0.99999;
    vec3 inv = 1.0 / mix(direction, vec3(1e-30), equal(direction, vec3(0.0)));
    uint node = d[10];
    uint end = node + d[node+3u];
    while (node < end) {
        vec3 a = (splitBVHRead(node) - origin) * inv;
        vec3 b = (splitBVHRead(node+4u) - origin) * inv;
        vec3 lo = min(a,b);
        vec3 hi = max(a,b);
        float nearT = max(max(lo.x, lo.y), max(lo.z, 0.0));
        float farT = min(min(hi.x, hi.y), min(hi.z, limit));
        uint next = node + d[node+3u];
        if (nearT <= farT) {
            uint count = d[node+7u];
            node += 8u;
            if (count == 0u) continue;
            for (uint i = node; i < next; i += 9u) {
                // Double-sided Moller-Trumbore. Keep comparisons scaled
                // by |det| to avoid a reciprocal at every triangle.
                vec3 s = origin - splitBVHRead(i);
                vec3 e1 = splitBVHRead(i+3u);
                vec3 e2 = splitBVHRead(i+6u);
                vec3 p = cross(direction, e2);
                vec3 q = cross(s, e1);
                float det = dot(e1, p);
                vec3 uvt = sign(det) * vec3(dot(s,p), dot(direction,q), dot(e2,q));
                if (all(greaterThanEqual(uvt,vec3(0.0))) &&
                    uvt.x + uvt.y <= abs(det) && uvt.z < limit * abs(det))
                    return true;
            }
        }
        node = next;
    }
    return false;
}
