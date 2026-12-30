// One inline DXR query per ray, with the same [0, limit) interval as the
// CPU and Vulkan kernels. Hits are packed into a readback buffer.
RaytracingAccelerationStructure scene : register(t0);
ByteAddressBuffer rays : register(t1);
RWByteAddressBuffer hits : register(u0);

[numthreads(64,1,1)]
void main(uint3 id : SV_DispatchThreadID) {
    uint i = id.x;
    if (i >= rays.Load(0)) return;
    uint offset = 4 + i * 32;
    RayDesc ray;
    ray.Origin = asfloat(rays.Load3(offset));
    ray.TMin = 0;
    ray.Direction = asfloat(rays.Load3(offset + 16));
    ray.TMax = asfloat(rays.Load(offset + 12));
    uint4 result = uint4(0xffffffffu, 0, 0, 0);
    if (ray.TMax > 0 && any(ray.Direction != 0)) {
        RayQuery<RAY_FLAG_FORCE_OPAQUE | RAY_FLAG_SKIP_PROCEDURAL_PRIMITIVES> q;
        q.TraceRayInline(scene, RAY_FLAG_NONE, 0xff, ray);
        while (q.Proceed()) {}
        if (q.CommittedStatus() == COMMITTED_TRIANGLE_HIT && q.CommittedRayT() < ray.TMax) {
            result = uint4(q.CommittedPrimitiveIndex(), asuint(q.CommittedRayT()), asuint(q.CommittedTriangleBarycentrics()));
        }
    }
    hits.Store4(i*16,result);
}
