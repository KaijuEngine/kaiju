// Editor-only overlay. Work in a basis whose last component is the distance
// to the selected plane. The first two coordinates stay fixed in world space.
vec3 gridBasis(vec3 v) {
	if (viewportGrid.x == 1.0) return v.xzy;
	if (viewportGrid.x == 2.0) return v.xyz;
	return v.yzx;
}

// A pixel-wide box filter preserves the energy of subpixel lines.
vec2 gridCoverage(vec2 distancePx, float thickness) {
	return clamp(0.5 + 0.5*thickness - distancePx, 0.0, min(1.0,thickness));
}

float gridLines(vec2 p, vec2 footprint, float spacing, float thickness) {
	// The origin line remains crisp even for very large snap intervals.
	spacing = clamp(spacing,1e-12,1e24);
	vec2 gap = spacing / footprint;
	vec2 cell = p / spacing;
	vec2 distancePx = abs(cell - round(cell)) * gap;
	vec2 coverage = gridCoverage(distancePx, thickness);
	// Let both directions fade together near the vanishing point. Keep
	// the major lines until their own spacing becomes subpixel.
	float fade = smoothstep(1.5+thickness, 6.5+thickness, min(gap.x,gap.y));
	return max(coverage.x, coverage.y)*fade;
}

float gridLevel(vec2 p, vec2 footprint, float spacing) {
	float minor = gridLines(p, footprint, spacing, viewportGrid.z);
	float major = gridLines(p, footprint, spacing * viewportScale.y, viewportGrid.z + 0.2);
	return max(0.5*minor, 0.78*major);
}

vec3 viewportGridOverlay(vec3 display, vec4 position, vec2 size, float oitCoverage) {
	if (viewportGrid.x == 0.0 || oitCoverage >= 0.999) return display;

	// Reconstruct from the display pixel, independent of scene refraction.
	// View-space Z is -1, so the intersection parameter is linear eye depth.
	vec2 ndc = gl_FragCoord.xy * (2.0 / size) - 1.0;
	vec2 lens = vec2(projection[0][0],projection[1][1]);
	bool ortho = cameraPosition.w != 0.0;
	mat3 basis = transpose(mat3(view));
	vec3 eye = gridBasis(cameraPosition.xyz);
	vec3 ray;
	if (ortho) {
		eye += gridBasis(basis * vec3((ndc-projection[3].xy)/lens,0.0));
		ray = gridBasis(-basis[2]);
	} else {
		// Kaiju's centered perspective camera stores the temporal sample
		// offset in projection[2].xy. Grid pixels follow the resolved camera.
		ray = gridBasis(basis * vec3(ndc/lens,-1.0));
	}
	if (abs(ray.z) < 1e-6) return display;
	float depth = -eye.z / ray.z;
	vec2 clip = projection[3].zw - depth*projection[2].zw;
	// Ignore the scene's far plane. The horizon fade limits the grid.
	if ((cameraReversedZ() ? clip.x > clip.y : clip.x < 0.0) || clip.y <= 0.0) return display;

	// Test the visible sample's signed distance, rather than subtracting
	// large camera depths. This also keeps coplanar floors free of z-fighting.
	if (isOccupied(gBufferFlags(position)) &&
			gridBasis(position.xyz).z * sign(ray.z) < -0.00001) return display;

	// Exact differential of the ray-plane intersection. Hardware derivatives
	// after a divergent depth rejection would be undefined at silhouettes.
	// The shared attachment can be larger than an offscreen pane. Measure
	// coverage and adaptive spacing in final pane pixels before the blit.
	vec2 scale = (ortho ? 2.0 : 2.0*depth) / (max(screenSize,vec2(1.0))*lens);
	vec3 dx = gridBasis(basis[0]) * scale.x;
	vec3 dy = gridBasis(basis[1]) * scale.y;
	vec2 slope = ray.xy / ray.z;
	vec2 a = dx.xy - slope*dx.z;
	vec2 b = dy.xy - slope*dy.z;
	vec2 footprint = sqrt(max(a*a + b*b, vec2(1e-20)));
	vec2 p = eye.xy + ray.xy*depth;

	// A single reference distance for the pane keeps spacing constant
	// along a line. Limit the distance when looking along the plane.
	float inclination = abs(gridBasis(basis[2]).z);
	float reference = ortho ? 1.0 : max(abs(eye.z),1e-6)/max(inclination,0.25);
	float mask;
	if (viewportScale.x > 0.0) {
		mask = gridLevel(p,footprint,viewportScale.x);
	} else {
		// Pick a decimal 1/2/5 lattice at the center of the view.
		float unitsPerPixel = 2.0*reference / (max(screenSize.y,1.0)*abs(lens.y));
		const float decade = 3.321928095; // log2(10)
		float level = log2(28.0*unitsPerPixel) / decade;
		float spacing = exp2(floor(level)*decade);
		float t = fract(level);
		const float two = 1.0 / decade;
		const float five = 1.0 - two;
		vec2 steps = t < two ? vec2(1,2) : t < five ? vec2(2,5) : vec2(5,10);
		// Hold a single spacing between brief, pane-wide zoom transitions.
		float phase = t < two ? t/two : t < five ? (t-two)/(five-two) : (t-five)/two;
		float blend = smoothstep(0.32,0.68,phase);
		mask = gridLevel(p,footprint,(blend == 1.0 ? steps.y : steps.x)*spacing);
		if (blend > 0.0 && blend < 1.0)
			mask = mix(mask,gridLevel(p,footprint,steps.y*spacing),blend);
	}
	// Roll off the whole grid together so the coarser lines don't form
	// a second, darker grid at the horizon.
	float fade = (ortho ? 1.0 : 1.0-smoothstep(0.85,2.6,depth/reference)) * (1.0 - oitCoverage);
	vec3 ink = viewportColor.rgb;
	if (viewportScale.z != 3.0) {
		bool light = viewportScale.z == 1.0 ||
			(viewportScale.z == 0.0 && dot(display,indirectLuma)<0.5);
		ink = vec3(light ? 0.94 : 0.055);
	}
	vec3 color = mix(display,ink,mask*viewportGrid.y*fade);
	if (viewportGrid.w > 0.0) {
		// The line where the first coordinate is zero runs along the second.
		vec2 axes = gridCoverage(abs(p)/footprint,viewportGrid.z+0.75);
		vec3 x = vec3(0.95,0.26,0.24);
		vec3 y = vec3(0.22,0.80,0.39);
		vec3 z = vec3(0.23,0.54,1.00);
		vec3 alongU = viewportGrid.x == 3.0 ? y : x;
		vec3 alongV = viewportGrid.x == 2.0 ? y : z;
		color = mix(color,alongV,axes.x*viewportGrid.w*fade);
		color = mix(color,alongU,axes.y*viewportGrid.w*fade);
	}
	return color;
}
