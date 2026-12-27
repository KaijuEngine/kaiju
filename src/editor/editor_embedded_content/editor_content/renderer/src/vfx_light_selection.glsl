#include "local_lights.glsl"

// Rank once per vertex at a common center. Keep record addresses instead of
// a slot mask so even the last light in a crowded view can win a detail slot.
vec4 selectParticleLights(vec3 center, vec2 size, float clipW) {
    vfxLightRecords = uvec4(0u);
    int tier = lightingTier();
    // Tiny sprites cost fewer fragments than a per-vertex light selection.
    vec2 extent = abs(vec2(projection[0][0],projection[1][1]) * size * screenSize) * .5;
    if (tier == 0 || extent.x*extent.y < 256.*clipW*clipW)
        return vec4(0.);

    int limit = 4 >> (tier-1);
    vec4 scores = vec4(0.);
    vec3 fill = vec3(0.);
    vec3 kept[4];
    for (int k=0; k<4; k++) kept[k] = vec3(0.);
    float radius = .5*length(size);
    // A rotated billboard stays in one depth slice. Its center cell is
    // sufficient only if the entire projected disk fits between tile edges.
    // Other shapes can also cross depth slices, so use all visible records.
    uvec2 cell = uvec2(0u,localLights.words[0]);
    if (localLights.words[1] != 0u && !isVolume() && effect.x <= 3. && abs(clipW) > .00001) {
        vec4 clip = projection * (view * vec4(center,1.));
        vec2 tiles = vec2(localLights.words[2],localLights.words[3]);
        vec2 uv = fract((clip.xy/clip.w*.5+.5)*tiles);
        vec2 reach = abs(vec2(projection[0][0],projection[1][1])) * (.5*radius) * tiles;
        if (all(lessThan(reach,min(uv,1.-uv)*clip.w)))
            cell = localCell(center);
    }
    for (uint i=0u; i<cell.y; i++) {
        uint record = localRecord(cell.x,i);
        LightInfo light = readLocalLight(record);
        if (light.intensity <= 0.) continue;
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
            vfxLightRecords[weakest] = record;
            kept[weakest] = energy;
        } else {
            fill += energy;
        }
    }
    return vec4(fill,float(limit));
}
