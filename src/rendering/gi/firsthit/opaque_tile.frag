#version 460
// Copyright (c) 2015-present Brent Farris. MIT License.
// The depth winner temporarily owns color 0 until PBR consumes the pixel.
layout(early_fragment_tests) in;
layout(location=3) in vec3 position;
layout(location=5) flat in uvec2 giChartBounds;
layout(location=6) flat in vec4 giCacheU;
layout(location=7) flat in vec4 giCacheV;
layout(location=0) out vec4 incident;
#define KAIJU_SURFACE_CHART
#include "surface_gi.glsl"

void main() {
    incident = vec4(0);
    if (surfaceGI.words.length() > 4 && surfaceGI.words[2] == 0x54494c31u && surfaceGI.words[0] == 1u)
        incident.rgb = giPieceLight(position);
}
