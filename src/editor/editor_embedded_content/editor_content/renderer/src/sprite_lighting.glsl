// Read-only per-view snapshot. See rendering/sprite_lighting.go for the
// variable-length records. A vec4-only descriptor means no active lights.
layout(std430, set=0, binding=12) readonly buffer SpriteLighting {
	uint spriteLights[];
};

float light2DFloat(uint i) { return uintBitsToFloat(spriteLights[i]); }
vec2 light2DPoint(uint i) { return vec2(light2DFloat(i), light2DFloat(i+1)); }
bool light2DMatches(uint row, float layer) {
	uint count=spriteLights[row+2];
	for (uint i=0;i<count;i++) {
		if (float(int(spriteLights[row+16+i])) == layer) return true;
	}
	return count==0;
}

bool light2DContains(uint row, vec2 p) {
	bool inside=false;
	uint base=row+16+spriteLights[row+2], count=spriteLights[row+3];
	for (uint i=0;i<count;i++) {
		vec2 a=light2DPoint(base+2*i), b=light2DPoint(base+2*((i+1)%count));
		if ((a.y>p.y)!=(b.y>p.y) && p.x<(b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x) inside=!inside;
	}
	return inside;
}

float cross2DLight(vec2 a, vec2 b) { return a.x*b.y-a.y*b.x; }
bool light2DBlocked(uint row, vec2 p, vec2 to) {
	vec2 ray=to-p;
	uint base=row+16+spriteLights[row+2];
	int n=int(spriteLights[row+3]);
	uint count=uint(abs(n)), edges=n<0?count-1:count;
	for (uint i=0;i<edges;i++) {
		vec2 a=light2DPoint(base+2*i), edge=light2DPoint(base+2*((i+1)%count))-a;
		float den=cross2DLight(ray,edge);
		if (abs(den)<1e-7) continue;
		float t=cross2DLight(a-p,edge)/den, u=cross2DLight(a-p,ray)/den;
		if (t>1e-5 && t<.99999 && u>=0.0 && u<=1.0) return true;
	}
	return false;
}

float light2DTransmission(uint row, vec2 p, float layer) {
	float width=light2DFloat(row+11);
	vec2 emitter=light2DPoint(row+4), delta=emitter-p;
	if(width<0.0 || spriteLights[1]==0 || dot(delta,delta)==0.0) return 1.0;
	vec2 side=normalize(vec2(-delta.y,delta.x))*width;
	int taps=width>0.0?9:1;
	float sum=0.0;
	for(int j=0;j<taps;j++) {
		vec2 to=emitter+side*(float(j-4)*.25);
		float visible=1.0;
		uint caster=spriteLights[2];
		for(uint i=0;i<spriteLights[1];i++) {
			if(light2DMatches(caster,layer) && light2DBlocked(caster,p,to)) {
				visible*=1.0-light2DFloat(caster+15);
				if(visible<=0.0) break;
			}
			caster=spriteLights[caster];
		}
		sum+=visible;
	}
	return sum/float(taps);
}

vec3 kaijuLighting2D(vec2 worldXY, vec3 worldNormal, float sortingLayer) {
	if(spriteLights.length()<=4) return vec3(1);
	vec3 normal=dot(worldNormal,worldNormal)>0.0?normalize(worldNormal):vec3(0,0,1);
	vec3 total=vec3(0);
	bool matched=false;
	uint row=4;
	for(uint i=0;i<spriteLights[0];i++) {
		uint light=row;
		row=spriteLights[light];
		if(!light2DMatches(light,sortingLayer)) continue;
		matched=true;
		uint kind=spriteLights[light+1];
		vec3 radiance=vec3(light2DPoint(light+8),light2DFloat(light+10));
		if(kind==1) {total+=radiance; continue;}
		vec2 delta=light2DPoint(light+4)-worldXY;
		float dist=length(delta);
		float weight=1.0;
		if(kind==4) {
			if(!light2DContains(light,worldXY)) continue;
		} else {
			float radius=light2DFloat(light+7);
			if(dist>=radius) continue;
			weight=1.0-dist/radius;
			weight*=weight;
			if(kind==3 && dist>0.0 && -dot(delta,light2DPoint(light+12))/dist<light2DFloat(light+14)) continue;
		}
		weight*=max(0.0,dot(normal,normalize(vec3(delta,light2DFloat(light+6)))));
		if(weight>0.0) total+=radiance*weight*light2DTransmission(light,worldXY,sortingLayer);
	}
	return matched?total:vec3(1);
}
