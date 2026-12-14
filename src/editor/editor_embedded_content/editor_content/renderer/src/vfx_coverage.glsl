// Conservative radius of a weighted, untextured glow, flame, smoke or
// spark. For squared distance r and d = 1-r, the outer smoothstep at
// edge E is bounded above by 3*(d/(1-E))^2. The Gaussian adds exp(-k*r).
// Since exp(k*d/2) <= 1/(1-k*d/2), everything outside the returned radius
// has alpha <= .00095, below processFinalColor's .001 discard threshold.
// Use the same coefficients as vfx.frag. Round up to keep the bound safe.
float vfxMaskRadius(uint shape, float opacity) {
    if (opacity < .00095) return 0.;
    // sqrt(3/.00095)*exp(-k/2)/(1-E), then k/2.
    const vec4 scale = vec4(9.269, 216.136, 57.342, 16.811);
    const vec4 halfK = vec4(2.4, 0., 0., 1.9);
    float delta = 1. / (scale[shape] * sqrt(opacity) + halfK[shape]);
    return sqrt(1. - delta);
}
