// std140 counterpart of rendering.atmosphereUniforms
vec4 atmoFog;       // density, base Y, inverse scale height, enabled
vec4 atmoColor;     // linear radiance, clear distance
vec4 atmoControls;  // shaft strength, steps, active sphere count, reserved
vec4 atmoSpheres[4];
vec4 atmoMedia[4];
vec4 atmoRayleigh[32];
vec4 atmoMie[32];
