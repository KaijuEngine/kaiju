// Body of the normal map resolver. Both native and compiled material shaders
// supply the raw tangent normal sample, world normal and surface derivatives.
vec3 tangentNormal = normalSample * 2.0 - 1.0;
if (all(greaterThanEqual(normalSample, vec3(0.999))) || dot(tangentNormal, tangentNormal) <= 0.0001) {
	return n;
}
// A filtered average of unit normals shortens proportionally to
// subpixel disagreement. Account for this variance before normalization.
variance += max(0.0, 1.0 - dot(tangentNormal, tangentNormal));
// Solve dp = T du + B dv. Only the determinant sign survives normalization.
// Recover handedness from B to support mirrored islands and back faces.
float orientation = sign(duvdx.x * duvdy.y - duvdx.y * duvdy.x);
vec3 t = (dpdx * duvdy.y - dpdy * duvdx.y) * orientation;
vec3 b = (dpdy * duvdx.x - dpdx * duvdy.x) * orientation;
t -= n * dot(n, t);
float t2 = dot(t, t);
if (t2 < 1e-30) return n;
t *= inversesqrt(t2);
vec3 perpendicular = cross(n, t);
b = perpendicular * sign(dot(perpendicular, b));
return pbrSafeNormalize(mat3(t, b, n) * tangentNormal, n);
