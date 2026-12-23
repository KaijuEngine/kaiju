// Interpolate the display-referred grading lattice, red index fastest.
vec3 gradePoint(int i) {
 uint x=postCube[i>>2][i&3];
 return vec3(uvec3(x,x>>10,x>>20)&1023u)/1023.0;
}
vec3 gradePlane(int i,vec2 t) {
 return mix(mix(gradePoint(i),gradePoint(i+1),t.x),
            mix(gradePoint(i+6),gradePoint(i+7),t.x),t.y);
}
vec3 gradeLUT(vec3 c) {
 vec3 p=clamp(c,0.,1.)*5.;
 ivec3 b=min(ivec3(p),ivec3(4));
 vec3 t=p-vec3(b);
 int i=b.x+6*b.y+36*b.z;
 return mix(gradePlane(i,t.xy),gradePlane(i+36,t.xy),t.z);
}

vec3 bloomPoint(ivec2 p,ivec2 size) {
 p=clamp(p,ivec2(0),size-1);
 int i=int(postRuntime.z)+1+2*(p.x+p.y*size.x);
 return vec3(unpackHalf2x16(postData[i]),unpackHalf2x16(postData[i+1]).x);
}
vec3 screenBloom(vec2 uv) {
 ivec2 size=(ivec2(screenSize)+3)/4;
 vec2 p=uv*screenSize*.25-.5;
 ivec2 b=ivec2(floor(p));
 vec2 t=fract(p);
 return mix(mix(bloomPoint(b,size),bloomPoint(b+ivec2(1,0),size),t.x),
            mix(bloomPoint(b+ivec2(0,1),size),bloomPoint(b+1,size),t.x),t.y);
}

vec3 cameraDisplay(vec3 radiance, vec2 uv) {
 vec3 c=max(radiance,vec3(0))*sceneHorizon.w;
 if(postGrade.w==0.) return pbrLinearToSrgb(pbrAcesTonemap(c));
 if(postRuntime.y>0.) c+=postLens.x*screenBloom(uv)*sceneHorizon.w;
 float exposure=postGrade.x;
 if(postRuntime.x>0.) exposure*=uintBitsToFloat(postData[int(postRuntime.z)]);
 c*=postTint.rgb*exposure;
 vec2 r=2.*uv-1.;
 c*=1.-postTint.w*smoothstep(.18,2.,dot(r,r));
 if(postGrade.w==1.) c=pbrAcesTonemap(c);
 else if(postGrade.w==2.) {
    // Preserve diffuse colors, then compress highlights with a smooth shoulder.
    float peak=max(c.r,max(c.g,c.b));
    if(peak>.75) {
       float roll=1.-.0625/(peak-.5);
       c=mix(c*(roll/peak),vec3(roll),1.-1./(1.+.12*(peak-roll)));
    }
 } else if(postGrade.w==4.) {
    // None keeps the display conversion and grading, clipping only out-of-range light.
    c=clamp(c,0.,1.);
 } else c=c/(1.+c);
 c=pbrLinearToSrgb(c);
 c=mix(vec3(dot(c,indirectLuma)),c,postGrade.y);
 c=clamp((c-.5)*postGrade.z+.5,0.,1.);
 return postLens.z>0.?mix(c,gradeLUT(c),postLens.z):c;
}
