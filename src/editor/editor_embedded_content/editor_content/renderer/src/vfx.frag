#version 460
#define FRAGMENT_SHADER
#ifdef VFX_CINEMATIC
#define SAMPLER_COUNT 4
#else
#define SAMPLER_COUNT 1
#endif
#define LAYOUT_FRAG_COLOR 0
#define LAYOUT_FRAG_TEX_COORDS 1
#include "kaiju.glsl"

layout(early_fragment_tests) in;
#ifdef VFX_ORDERED
flat layout(location = 4) in vec4 spriteRect;
layout(location = 5) in vec3 spritePosition;
layout(location = 1) out vec4 spriteWorld;
layout(location = 2) out vec4 spriteNormal;
// Ordered alpha uses the world depth test. It has no depth input attachment.
#define vfxReadDepth() 1.
#elif !defined(VFX_REDUCED)
layout(input_attachment_index = 0, binding = 2) uniform subpassInput opaqueDepth;
#define vfxReadDepth() subpassLoad(opaqueDepth).r
#endif
flat layout(location = 2) in vec4 effect;
flat layout(location = 3) in vec4 sheet;
#ifdef VFX_CINEMATIC
#include "vfx_cinematic.glsl"
#endif
#ifdef VFX_REDUCED
#include "vfx_reduced.glsl"
#endif

// Invert the actual Vulkan clip transform. Works for both orthographic
// and perspective views without carrying camera near/far per particle.
float eyeDepth(float z) {
    return (projection[3][2] - z * projection[3][3]) /
           (projection[2][2] - z * projection[2][3]);
}
#if defined(VFX_CINEMATIC) && !defined(VFX_MOTION)
#include "vfx_lighting.glsl"
#include "vfx_volume.glsl"
#endif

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

#ifdef VFX_CINEMATIC
// Curated, seeded expressions share the same normalized-age clock, so
// coverage in the color and motion passes agrees even on a paused frame.
float patternMask(vec2 coords) {
    int pattern = int(pc.optics.y);
    float frequency = pc.optics.z;
    float t = effect.y, seed = effect.z;
    vec2 p = 2. * (coords + pc.controls.xy*t) - 1.;
    float r = length(p);
    float phase;
    if (pattern == 2) { // rings
        phase = r*frequency - t + seed;
    } else if (pattern == 3) { // veins
        vec2 q = .5 * frequency*p + seed*17.;
        float warp = noise(q*1.7 + t) + .5*noise(q*3.1 - t);
        phase = q.x + 1.4*warp + .34*sin(q.y*5. + t*6.28);
    } else if (pattern == 4) { // moving Voronoi borders
        vec2 q = .5 * frequency*p + seed*12.;
        vec2 base = floor(q);
        float first = 9., second = 9.;
        for (int j=-1; j<=1; j++) {
            for (int i=-1; i<=1; i++) {
                vec2 cell = base + vec2(i,j);
                vec2 offset = vec2(hash(cell), hash(cell+.719));
                vec2 delta = cell + .5 + .35*sin((offset+t)*2.*PI) - q;
                float d = dot(delta,delta);
                second = min(second,max(first,d));
                first = min(first,d);
            }
        }
        phase = .5*min(1.,sqrt(second)-sqrt(first));
    } else { // rays, integer count keeps the polar seam closed
        float angle = atan(p.y,p.x+1e-7)/(2.*PI);
        float count = max(1.,round(frequency));
        float turn = angle + (seed+t)/count;
        float variation = .5 + .27*sin(2.*PI*turn*7. + r) + .23*sin(2.*PI*turn*11. - t*2.*PI);
        phase = turn*count + .52*variation + .12*sin(5.*r-t*2.*PI);
        float d = abs(fract(phase+.5)-.5);
        float aa = .5*fwidth(d);
        float width = mix(.07,.3,variation);
        float shaft = 1.-smoothstep(0.,width+aa,d);
        float brightness = mix(.11,1.,variation*variation);
        return .035 + brightness*mix(shaft,width,smoothstep(.04,.28,aa));
    }
    float d = abs(fract(phase+.5)-.5);
    // At high minification converge to the average stripe coverage.
    float aa = max(.015,.5*fwidth(d));
    float coverage = 1.-smoothstep(.08-aa,.08+aa,d);
    return .08 + .92*mix(coverage,.16,smoothstep(.08,.35,aa));
}
#endif

float stroke(float d, float w, float aa) {
    return 1.0 - smoothstep(w-aa, w+aa, abs(d));
}

vec2 sector(float angle, float radius, float count) {
    float period = 2.0 * PI / count;
    float a = mod(angle + 0.5 * period, period) - 0.5 * period;
    return vec2(cos(a), sin(a)) * radius;
}

float segment(vec2 p, vec2 a, vec2 b) {
    vec2 e = b-a;
    return length(p-a-e*clamp(dot(p-a,e)/dot(e,e),0.,1.));
}

// A jagged, continuous line with small-scale detail on top of the bends.
float crack(float y, float seed) {
    vec2 u = vec2(y,seed);
    return noise(u)-.5 + .47*(noise(u*2.9)-.5) + .18*(noise(u*8.3)-.5)
           + .075*(noise(u*23.1)-.5);
}

float bolt(vec2 p) {
    float y = p.y*.5+.5;
    float seed = 71.*effect.z + effect.y*1.3;
    float x = p.x - 1.12*crack(y*7.,seed)*sin(PI*y);
    float aa = max(.004,fwidth(p.x)*.62);
    float branch = x - (.39+crack(y*12.,seed+5.))*smoothstep(.29,.78,y);
    float fork = stroke(branch,.009,aa)*(1.-smoothstep(.45,.8,y));
    float spur = x + (.61+crack(y*7.,seed+8.))*smoothstep(.09,.46,y);
    fork += stroke(spur,.011,aa)*(1.-smoothstep(.36,.56,y));
    return (stroke(x,.016,aa) + .42*exp(-25.*abs(x)) + .12*exp(-6.*abs(x)) + .75*fork)
          *smoothstep(0.,.08,min(y,1.-y)) * (1.-smoothstep(.72,1.,abs(p.x)));
}

float sigil(vec2 p) {
    float r = length(p);
    float a = atan(p.y,p.x+1e-7);
    float aa = max(.001,.48*length(fwidth(p)));
    // Concentric broken blades sweep against the rotation of the seal.
    vec2 blade = sector(a-3.*PI*effect.y,r,12.);
    blade.y = abs(blade.y);
    float d = min(segment(blade,vec2(.675,.109),vec2(.99,0.)),
                  segment(blade,vec2(.74,.095),vec2(.79,.182)));
    d = min(d,segment(blade,vec2(.79,.182),vec2(.90,.037)));
    d = min(d,segment(blade,vec2(.718,0.),vec2(.853,.016)));
    float blades = stroke(d,.004,aa);
    blades += .77*(1.-smoothstep(.0,.046,blade.y+abs(blade.x-.802)*.22));
    blades += .53*stroke(blade.y+.9*blade.x-.875,.009,aa)*smoothstep(.786,.831,blade.x);
    vec2 tick = sector(a+.13,r,108.);
    float bevel = stroke(tick.y,.004,aa)*stroke(r-.685,.016,aa);
    float edge = min(abs(r-.709),min(abs(r-.666),abs(r-.532)));
    float rings = stroke(edge,.004,aa) + .32*exp(-82.*edge) + stroke(r-.508,.002,aa);
    // A different angular inscription in each cell. The glyph changes
    // only at a sector boundary, so it cannot flicker when the seal turns.
    vec2 g = sector(a,r,36.) - vec2(.593,0.);
    float mark = hash(vec2(mod(floor(a*18./PI+.5),36.),7.));
    g.y *= mark>.5 ? -1.:1.;
    float rune = segment(g,vec2(-.042,.018),vec2(.045,-.014));
    rune = min(rune,segment(g,vec2(.013,-.039),vec2(.036,.027)));
    if (fract(mark*3.)>.35) rune = min(rune,segment(g,vec2(-.036,-.021),vec2(-.007,.032)));
    if (fract(mark*7.)>.45) rune = min(rune,segment(g,vec2(-.036,-.021),vec2(.038,-.014)));
    if (fract(mark*5.)>.6) rune = min(rune,segment(g,vec2(-.033,.014),vec2(.015,.035)));
    float glyph = stroke(rune,.0038,aa);
    vec2 b = sector(a,r,6.);
    b.y=abs(b.y);
    float star = min(segment(b,vec2(.65,0.),vec2(.157,.228)),
                     segment(b,vec2(.48,0.),vec2(.152,.189)));
    star = min(star,segment(b,vec2(.66,0.),vec2(.428,.126)));
    star = min(star,segment(b,vec2(.43,.126),vec2(.492,.008)));
    star = min(star,segment(b,vec2(.192,0.),vec2(.36,.02)));
    float crest = stroke(star,.005,aa)+.29*exp(-55.*star);
    float rift = abs(r-.27-.095*crack(3.5*a,effect.y*5.));
    float core = .92*stroke(rift,.005,aa)+.4*exp(-32.*rift)+.45*exp(-13.*r*r);
    return max(max(blades,bevel),max(crest,max(rings,glyph)))+core;
}

// An eclipsed, fractured core. The corona is sampled in polar space
// on a circle so the energy field closes without a texture seam.
vec4 eclipse(vec2 p, vec3 tint) {
    float r = length(p);
    vec2 v = p/max(r,.001);
    float t = effect.y*7.+effect.z*14.;
    float aa = max(fwidth(r),.004);
    vec2 u = v * 4. + vec2(t,-t*.77);
    float n = noise(u) + .48*noise(u*3.) + .2*noise(u*8.);
    float edge = r - .61 - .15*(n-.82);
    float corona = exp(-17.*abs(edge)) + .55*exp(-7.*abs(edge));
    float flare = stroke(edge,.015,aa);
    float inside = 1.-smoothstep(-aa,aa,edge);
    float split = smoothstep(.69,1.,effect.y);
    float fault = abs(p.x+.155*crack(p.y*4.,t*.4)-.06*p.y);
    float fissure = stroke(fault,.01+.09*split,aa)+.82*exp(-19.*fault);
    float shards = abs(fract((n+1.1*r)*1.72)-.5);
    float veins = stroke(shards,.028,.035)*(.025+.39*split);
    float energy = (veins + fissure)*inside + corona + .45*flare;
    vec3 c = tint*(.015 + .11*r + energy) + vec3(1.,.68,1.)*(flare+fissure*inside)*.8;
    return vec4(c,max(inside, min(1.,corona))*(1.-smoothstep(.86,1.,r)));
}

// Unproject the opaque receiver in the current (possibly jittered) view.
// Rotate the camera-relative delta to world axes rather than subtracting
// large world coordinates. Empty depth and surfaces outside the cylinder
// never receive the decal, even if the proxy quad overlaps them.
vec2 decalUV(inout float alpha) {
    float z = vfxReadDepth();
    if (z >= 1.) discard;
    float eyeZ = -eyeDepth(z);
    vec4 axis = projection * vec4(0.,0.,eyeZ,1.);
    vec2 xy = (fragTexCoords * axis.w - axis.xy) / vec2(projection[0][0],projection[1][1]);
    vec3 local = transpose(mat3(view)) * (vec3(xy,eyeZ)-sheet.xyz);
    float margin = .5 * effect.z - abs(local.y);
    vec2 p = local.xz * (2. / effect.y);
    if (margin < 0. || dot(p,p) > 1.) discard;
    if (effect.w > 0.) alpha *= smoothstep(0.,1.,margin*effect.w);
    return p*.5+.5;
}

vec4 unpackAtlas(float value) {
    if (value == 0.) return vec4(0.);
    uint packed = uint(value) - 1u;
    uint frame = packed >> 10u;
    uvec2 grid = uvec2(packed & 31u,(packed >> 5u) & 31u) + 1u;
    return vec4(1.,1.,frame % grid.x,frame / grid.x) / vec4(grid.xyxy);
}

#ifdef VFX_CINEMATIC
void shadeParticle(inout vec3 rgb, inout float alpha) {
    int shape = int(effect.x);
#else
void main() {
    int shape = int(effect.x);
    vec3 rgb = fragColor.rgb;
    float alpha = fragColor.a;
#endif
    vec4 atlas = sheet;
    vec2 coords = fragTexCoords;
    // The outer envelope of these masks is zero outside the disk. Skip
    // depth, procedural noise and blending there. Keep texture derivatives
    // and derivative-based shapes out of divergent discard paths.
    if (shape <= 3 && sheet.x == 0.
#ifdef VFX_CINEMATIC
        && pc.controls.z == 0. && !sixWay() && pc.optics.y == 0.
#endif
    ) {
        vec2 q = coords * 2. - 1.;
        if (dot(q,q) >= 1.) discard;
    }
#ifndef VFX_CINEMATIC
    if (shape == 13) {
        coords = decalUV(alpha);
        atlas = unpackAtlas(sheet.w);
    } else
#endif
    if (effect.w > 0.0) {
        float z = vfxReadDepth();
        if (z < 1.0) {
            float separation = eyeDepth(z) - eyeDepth(gl_FragCoord.z);
            alpha *= smoothstep(0.0,1.0,separation * effect.w);
        }
    }
#ifndef VFX_CINEMATIC
    if (shape == 10 || shape == 11) {
        // Feather overlapping ends to keep the core from doubling in
        // brightness at each joint. Sample both sides at the same strip UV.
        alpha *= clamp(.5 + (.5-abs(coords.y))/sheet.z,0.,1.);
        coords.y = clamp(mix(sheet.x,sheet.y,coords.y+.5),0.,1.);
        atlas = unpackAtlas(sheet.w);
    }
#endif
    vec2 p = coords * 2.0 - 1.0;
    float r = dot(p,p);
    if (atlas.x > 0.0) {
#ifdef VFX_CINEMATIC
        vec4 texel = materialSample(textures[0], coords);
#ifndef VFX_MOTION
        if (pc.optics.x > 0. && (shape == 6 || shape == 12))
            texel.rgb = pbrSrgbToLinear(texel.rgb);
#endif
#else
        // Keep linear filtering inside this frame's texel centers.
        vec2 inset = 0.5 / vec2(textureSize(textures[0],0));
#ifdef VFX_ORDERED
        if (shape == 6 && spriteRect.x < 1.) {
            atlas.zw = spriteRect.xy + spriteRect.zw * atlas.zw;
            atlas.xy *= spriteRect.zw;
        }
        vec2 uv = atlas.zw + mix(inset, atlas.xy-inset, coords);
        vec4 texel = textureLod(textures[0], uv, 0.);
#else
        vec2 uv = atlas.zw + mix(inset, atlas.xy-inset, coords);
        vec4 texel = texture(textures[0],uv);
#endif
#endif
        if (shape == 6 || shape == 12 || shape == 13) {
            rgb *= texel.rgb;
            alpha *= texel.a;
        } else {
            alpha *= texel.r;
        }
    }
#ifdef VFX_CINEMATIC
    if (pc.optics.y >= 2.) alpha *= patternMask(coords);
#endif
#ifdef VFX_MOTION
    if (pc.surface.y > 0.) {
        float unused;
        alpha *= erodeSurface(coords,unused);
    }
#elif defined(VFX_CINEMATIC)
    shadeSurface(rgb,alpha,coords);
#endif
    if (shape == 0) {
        alpha *= exp(-4.8*r)*(1.-smoothstep(.45,1.,r));
    } else if (shape == 1) {
        vec2 uv = p*2.1 + vec2(effect.z*125.,effect.y*3.);
#ifdef VFX_CINEMATIC
        uv += 4.2*pc.controls.xy*vfxAxes.w;
#endif
        float h = .5-p.y*.5;
        float n = noise(uv) + .38*noise(uv*2.7);
        p.x += (n-.69)*(.4+h);
        p.x *= .85 + 1.55*h*h;
        alpha *= (1.-smoothstep(.05,1.,dot(p,p)+.35*(n-.69))) * (1.-smoothstep(.74,1.,r));
    } else if (shape == 2) {
        // Texture and soft depth can only reduce the remaining noise
        // contribution. Reject before the three octaves of hash noise.
        float envelope = 1.-smoothstep(.02,1.,r);
#ifdef OIT
        if (alpha * envelope < .00095) discard;
#endif
        vec2 uv = p*2.1 + vec2(effect.z*125.,effect.y*3.);
#ifdef VFX_CINEMATIC
        uv += 4.2*pc.controls.xy*vfxAxes.w;
#endif
        float n = noise(uv)+.5*noise(uv*2.)+.25*noise(uv*4.);
        alpha *= envelope*smoothstep(.19,1.3,n);
    } else if (shape == 3) {
        alpha *= exp(-3.8*r)*(1.-smoothstep(.5,1.,r));
#ifndef VFX_CINEMATIC
    } else if (shape == 4) {
        float radius = sqrt(r);
        rgb = mix(rgb, rgb*vec3(.31,1.,.92)+vec3(0.,.21*rgb.b,0.),
                  smoothstep(.77,.975,radius));
        alpha *= sigil(p);
    } else if (shape == 5) {
        vec4 core = eclipse(p,rgb);
        rgb = core.rgb;
        alpha *= core.a;
    } else if (shape == 7) {
        float current = bolt(p);
        rgb += vec3(.8,.73,1.)*smoothstep(.73,1.4,current);
        alpha *= current;
    } else if (shape == 8) {
        vec2 uv = fragTexCoords;
        float d = min(min(uv.x,uv.y),1.-uv.x-uv.y);
        float hot = pow(max(0.,1.-8.*d),3.);
        rgb += vec3(.44,.16,1.25)*hot + .32*vec3(.31,.64,1.)*exp(-10.*uv.y);
    } else if (shape == 9) {
        float d = sqrt(r);
        float wave = d-.81-.1*crack(atan(p.y,p.x+1e-7)*9.,effect.y*2.);
        float aa = max(.004,fwidth(d));
        alpha *= stroke(wave,.009,aa)+.48*exp(-26.*abs(wave))+.14*exp(-9.*abs(wave));
        // Fade the halo before it reaches the tangent edges of the sprite.
        alpha *= 1.-smoothstep(.90,1.,d);
    } else if (shape == 10 || shape == 11) {
        float core = exp(-42.*p.x*p.x);
        float halo = exp(-4.5*p.x*p.x);
        rgb += vec3(.72*core*max(max(rgb.r,rgb.g),rgb.b));
        alpha *= (.62*core+.38*halo)*(1.-smoothstep(.8,1.,abs(p.x)));
        if (shape == 11) alpha *= 1.-coords.y;
    } else if (shape == 13 && atlas.x == 0.) {
        // A scorched, broken ring while no custom artwork is bound.
        float n = noise(p*5.) + .45*noise(p*15.);
        float d = sqrt(r)+.09*(n-.7);
        float ring = stroke(d-.72,.025,max(.004,fwidth(d)));
        alpha *= (.29+.71*ring)*smoothstep(.1,.85,n)*(1.-smoothstep(.78,.96,d));
#endif
    }
#ifdef VFX_CINEMATIC
}

void main() {
#ifdef VFX_REDUCED
    if (gl_FragCoord.z > vfxReadDepth()) discard;
#endif
    vec3 rgb = fragColor.rgb;
    float alpha = fragColor.a;
#ifndef VFX_MOTION
#ifndef VFX_REDUCED
    if (pc.controls.w == 1.) {
        // Visualize rasterized proxies, including normally discarded texels.
        // Overlap increases coverage in weighted mode and energy in additive.
        rgb = vec3(1.,.21,.025);
        alpha = .14;
    } else
#endif
    if (isVolume()) shadeVolume(rgb,alpha);
    else
#endif
    shadeParticle(rgb,alpha);
#endif
    alpha = clamp(alpha,0.,1.);
#ifdef VFX_CINEMATIC
    rgb = clamp(rgb,vec3(0.),vec3(65504./32.));
#endif
#ifdef VFX_MOTION
    // Accumulate coverage and weighted UV offsets together. Reprojection
    // divides the resolved sum by total coverage at this pixel.
    outColor = vec4(vfxMotion*alpha, 0., alpha);
#elif defined(VFX_ORDERED)
    if (alpha < .001) discard;
    outColor = vec4(rgb,alpha);
    spriteWorld = vec4(spritePosition, uintBitsToFloat(0x40000000u));
    spriteNormal = vec4(transpose(mat3(view))[2],0.);
#elif defined(OIT)
    processFinalColor(vec4(rgb,alpha));
    if (sceneSky.w <= 0.0) outColor *= 1.0/32.0;
#else
    // The destination alpha records sky coverage for the HDR compositor.
    outColor = vec4(rgb * alpha, 0.0);
#endif
}
