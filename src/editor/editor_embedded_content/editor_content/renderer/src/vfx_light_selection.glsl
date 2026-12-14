// Select the strongest local lights at the particle, not per screen tile or
// in scene registration order. The rank and the fill are identical for all
// vertices. No CPU light lists or GPU simulation readback are needed.
vec4 selectParticleLights(vec3 center, vec2 size, float clipW) {
    int tier = lightingTier();
    const uint allLights = (1u << MAX_LIGHTS) - 1u;
    // Tiny sprites cost fewer fragments than a per-vertex light selection.
    vec2 extent = abs(vec2(projection[0][0],projection[1][1]) * size * screenSize) * .5;
    if (tier == 0 || extent.x*extent.y < 256.*clipW*clipW)
        return vec4(0.,0.,0.,float(allLights));

    int limit = 4 >> (tier-1);
    uint mask = 0u;
    vec4 scores = vec4(0.);
    uvec4 slots = uvec4(0u);
    vec3 fill = vec3(0.);
    vec3 kept[4];
    for (int k=0; k<4; k++) kept[k] = vec3(0.);
    float radius = .5*length(size);
    for (int i=0; i<MAX_LIGHTS; i++) {
        LightInfo light = lightInfos[i];
        if (light.intensity <= 0.) continue;
        if (light.type == 0) {
            mask |= 1u << i;
            continue;
        }
        if (light.type != 1 && light.type != 2) continue;
        vec3 delta = center-light.position;
        float d = length(delta);
        if (light.clusterRange > 0. && d >= light.clusterRange+radius) continue;
        float denominator = light.constant + d*(light.linear+d*light.quadratic);
        float attenuation = light.intensity / max(denominator,.0001);
        vec3 energy = max(light.diffuse, vec3(0.))*(attenuation/PI);
        float score = max(max(energy.r,energy.g),energy.b);
        if (light.clusterRange > 0.)
            energy *= 1.-smoothstep(.9*light.clusterRange,light.clusterRange,d);
        if (light.type == 2) {
            float theta = dot(light.direction,delta)*inversesqrt(max(1e-8,dot(light.direction,light.direction)*dot(delta,delta)));
            float cutoff = max(light.cutoff-light.outerCutoff,.0001);
            energy *= clamp((theta-light.outerCutoff)/cutoff,0.,1.);
            // Retain spots which graze the particle but miss its center.
            score *= clamp((theta+radius/max(d,.0001)-light.outerCutoff)/cutoff,0.,1.);
        }
        int weakest = 0;
        for (int j=1; j<limit; j++)
            if (scores[j] < scores[weakest]) weakest = j;
        if (score > scores[weakest]) {
            fill += kept[weakest];
            scores[weakest] = score;
            slots[weakest] = 1u << i;
            kept[weakest] = energy;
        } else {
            fill += energy;
        }
    }
    return vec4(fill,float(mask | slots.x | slots.y | slots.z | slots.w));
}
