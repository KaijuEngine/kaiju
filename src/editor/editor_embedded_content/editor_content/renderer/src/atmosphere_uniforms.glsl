// std140 counterpart of rendering.atmosphereUniforms
vec4 atmoFog;       // density, base Y, inverse scale height, enabled
vec4 atmoColor;     // linear radiance, clear distance
vec4 atmoControls;  // shaft strength, steps, active sphere count, flags (1 squared fog, 2 world HDR, 4 lat-long)
vec4 atmoSpheres[4];
vec4 atmoMedia[4];
vec4 atmoRayleigh[32];
vec4 atmoMie[32];
