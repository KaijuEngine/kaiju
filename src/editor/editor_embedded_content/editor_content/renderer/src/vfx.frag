#version 460
#define FRAGMENT_SHADER
#define SAMPLER_COUNT 1
#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_TEX_COORDS 1
#include "kaiju.glsl"

layout(location=2) in vec3 effect;

float hash(vec2 p) {
    vec3 v = fract(p.xyx * vec3(.1031,.1030,.0973));
    v += dot(v,v.yzx + 33.33);
    return fract((v.x + v.y) * v.z);
}
float noise(vec2 p) {
    vec2 i = floor(p), t = fract(p);
    t = t*t*(3.-2.*t);
    return mix(mix(hash(i), hash(i+vec2(1,0)),t.x),
               mix(hash(i+vec2(0,1)),hash(i+1.),t.x),t.y);
}
void main() {
    vec2 p = fragTexCoords*2.-1.;
    vec2 uv = p*2.1 + vec2(effect.z*125.,effect.y*3.);
    float mask = texture(textures[0],fragTexCoords).r;
    float r = dot(p,p);
    if (effect.x < .5) {
        mask *= exp(-4.8*r)*(1.-smoothstep(.45,1.,r));
    } else if (effect.x < 1.5) {
        float h = .5-p.y*.5;
        float n = noise(uv) + .38*noise(uv*2.7);
        p.x += (n-.69)*(.4+h);
        p.x *= .85 + 1.55*h*h;
        mask *= 1.-smoothstep(.05,1.,dot(p,p)+.35*(n-.69));
    } else if (effect.x < 2.5) {
        float n = noise(uv)+.5*noise(uv*2.)+.25*noise(uv*4.);
        mask *= (1.-smoothstep(.02,1.,r))*smoothstep(.19,1.3,n);
    } else {
        mask *= exp(-3.8*r)*(1.-smoothstep(.5,1.,r));
    }
    processFinalColor(vec4(fragColor.rgb,fragColor.a*mask));
    // Dense emissive layers can saturate the FP16 accumulation target.
    // The HDR path already scales all weights in processFinalColor.
    if (sceneSky.w <= 0.0) outColor *= 1.0/32.0;
}
