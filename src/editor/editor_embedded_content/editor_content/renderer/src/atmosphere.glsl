#include "reflection_sampling.glsl"

vec3 backdropPixel(int x, int y) {
	int i = clamp(y, 0, 15) * 16 + (x & 15);
	int slot = (i >> 2) & 31;
	vec4 words = i < 128 ? atmoRayleigh[slot] : atmoMie[slot];
	return unpackReflection(floatBitsToUint(words[i & 3]));
}

vec3 worldBackdrop(vec3 ray) {
	if ((int(atmoControls.w) & 4) == 0)
		return reflectionLevel(0, 10, reflectionUV(ray, reflectionMap));
	vec2 v = mat2(reflectionMap.z, -reflectionMap.y, reflectionMap.y, reflectionMap.z) * ray.xz;
	float longitude = dot(v,v) > 1e-12 ? atan(v.x,-v.y) : 0.0;
	vec2 p = vec2(longitude * (0.5/PI) + 0.5, acos(clamp(ray.y,-1.0,1.0)) / PI) * 16.0 - 0.5;
	ivec2 a = ivec2(floor(p));
	vec2 f = fract(p);
	return mix(mix(backdropPixel(a.x,a.y), backdropPixel(a.x+1,a.y), f.x),
		mix(backdropPixel(a.x,a.y+1), backdropPixel(a.x+1,a.y+1), f.x), f.y);
}

// View-elevation LUT plus normalized Rayleigh and Henyey-Greenstein phase
// functions. Sun radiance is also used by the shadowed directional light.
float atmospherePhase(float mu) {
	const float g = 0.76;
	float r = inversesqrt(1.0 + g*g - 2.0*g*mu);
	return (1.0 - g*g)*r*r*r;
}

vec3 atmosphereSky(vec3 ray, float mu) {
	float t = sqrt(clamp(ray.y, 0.0, 1.0))*31.0;
	int i = min(int(t), 30);
	vec3 r = mix(atmoRayleigh[i].rgb, atmoRayleigh[i+1].rgb, t-float(i));
	vec3 m = mix(atmoMie[i].rgb, atmoMie[i+1].rgb, t-float(i));
	vec3 sky = r*(0.75*(1.0+mu*mu)) + m*atmospherePhase(mu);
	return mix(sceneGround.rgb, sky, smoothstep(-0.095, 0.0, ray.y));
}

// Exponential height fog with a constant-density layer below its base.
// Split rays crossing the base and integrate the upper segment analytically.
float atmosphereHeight(float eyeY, float slope, float distanceToEnd) {
	float d = distanceToEnd - atmoColor.a;
	if (d <= 0.0 || atmoFog.x <= 0.0) return 0.0;
	float y = eyeY - atmoFog.y + slope*atmoColor.a;
	float low = y + min(slope*d, 0.0);
	float span = abs(slope)*d;
	float below = clamp(-low / max(span, 1e-5), 0.0, 1.0);
	float delta = atmoFog.z * span * (1.0-below);
	float mean = delta < 0.001 ? 1.0 - 0.5*delta : (1.0-exp(-delta))/delta;
	return d * atmoFog.x * mix(exp(-atmoFog.z*max(0.0,low))*mean, 1.0, below);
}

// Integrate density*(1-r²/R²) over the clipped chord, including cameras
// inside a volume and rays ending partway through it.
float atmosphereChord(vec3 eye, vec3 ray, float reach, vec4 sphere) {
	vec3 v = sphere.xyz-eye;
	float closest = dot(v,ray);
	vec3 off = v-ray*closest;
	float rr = sphere.w*sphere.w;
	float h2 = rr-dot(off,off);
	if (h2 <= 0.0) return 0.0;
	float h = sqrt(h2);
	float a = max(-h,-closest);
	float b = min(h,reach-closest);
	if (b <= a) return 0.0;
	return (b-a)*max(0.0,h2-(a*a+a*b+b*b)/3.0)/rr;
}

// Bilateral gather of the low resolution integral. Never let bright sky
// behind a silhouette dominate a short foreground ray.
float atmosphereShafts(vec2 uv, float depth) {
	ivec2 size = (ivec2(screenSize)+3)/4;
	vec2 p = uv*screenSize*0.25 - 0.5;
	ivec2 base = ivec2(floor(p));
	vec2 f = fract(p);
	float sum = 0.0, norm = 0.0;
	for (int y = 0; y < 2; ++y) for (int x = 0; x < 2; ++x) {
		ivec2 q = clamp(base+ivec2(x,y), ivec2(0), size-1);
		int index = 2*(q.y*size.x+q.x);
		float tap = uintBitsToFloat(postData[index+1]);
		float z = (tap-depth)/(1.0+0.04*depth);
		float weight = (x==0 ? 1.0-f.x : f.x)*(y==0 ? 1.0-f.y : f.y)/(1.0+z*z);
		sum += weight*uintBitsToFloat(postData[index]);
		norm += weight;
	}
	return sum/max(norm,0.00001);
}

vec3 atmosphereScene(vec4 scene, vec4 position, vec3 ray, vec2 uv) {
	bool hit = isOccupied(gBufferFlags(position));
	vec3 eye = cameraPosition.xyz;
	float d = hit ? length(position.xyz-eye) : 4096.0;
	if (cameraPosition.w != 0.0) {
		// Parallel orthographic rays have distinct camera-plane origins.
		eye += transpose(mat3(view))*vec3((uv*2.0-1.0)/vec2(projection[0][0],projection[1][1]),0.0);
		if (hit) d = max(0.0,dot(position.xyz-eye,ray));
	}
	float mu = clamp(dot(ray,sceneSun.xyz), -1.0,1.0);
	bool mapped = (int(atmoControls.w) & 2) != 0 && reflectionMap.w > 0.0;
	vec3 sky = vec3(0.0), disc = vec3(0.0);
	if (mapped) {
		if (!hit || scene.a < 1.0)
			sky = reflectionMap.x * worldBackdrop(ray);
	} else {
		sky = atmosphereSky(ray,mu);
		disc = sceneSunRadiance.rgb * (16.0*smoothstep(0.999983,0.999994,mu));
	}
	// A skybox is already a distant environment. Only local media cover it.
	float tau = mapped && !hit ? 0.0 : atmosphereHeight(eye.y,ray.y,d);
	if ((int(atmoControls.w) & 1) != 0) tau *= tau;
	vec3 radiance = atmoColor.rgb*tau;
	for (int i=0; i<int(atmoControls.z); ++i) {
		float weight = atmoMedia[i].a*atmosphereChord(eye,ray,d,atmoSpheres[i]);
		tau += weight;
		radiance += atmoMedia[i].rgb*weight;
	}
	// Blend the media by optical depth, independent of authoring order.
	float transmittance = exp(-tau);
	vec3 scatter = radiance*((1.0-transmittance)/max(1e-6,tau));
	vec3 shafts = vec3(0.0);
	if (postRuntime.w > 0.0) {
		float depth = hit ? max(0.0,-(view*vec4(position.xyz,1)).z) : 0.0;
		float scattering = atmosphereShafts(uv,depth);
		shafts = sceneSunRadiance.rgb * (atmoControls.x * scattering * atmospherePhase(mu) / (4.0*PI));
	}
	if (hit) {
		vec3 linear = mix(sky, scene.rgb + (sky+disc)*(1.0-scene.a), exp(-sceneSun.w*d));
		return linear*transmittance + scatter + shafts;
	}
	// Transparent OIT layers cover the sky without writing opaque depth.
	// Fog and shafts belong to the sky backdrop, not the foreground layer.
	vec3 backdrop = (sky+disc)*transmittance + scatter + shafts;
#ifdef KAIJU_VIEWPORT_DISPLAY
	backdrop *= viewportBackground.w;
#endif
	return scene.rgb + backdrop*(1.0-scene.a);
}
