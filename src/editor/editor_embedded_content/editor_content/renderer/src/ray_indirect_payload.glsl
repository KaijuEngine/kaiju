// Evaluate the material in the closest hit shader. The ray generation
// shader does the lighting so visibility queries never recurse.
struct IndirectHit {
    RayMaterial surface;
    float distanceToHit;
};
