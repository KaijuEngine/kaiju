// std140 tail matching reflectionUniforms. x enables the split-sum BRDF,
// y controls variance filtering, z foliage scattering and w local map count.
vec4 reflectionSettings;
vec4 reflectionMap;
vec4 reflectionProbes[2];
vec4 reflectionProbeSettings[2];
uvec4 reflectionTexels[144];
uvec4 reflectionBRDF[32];
