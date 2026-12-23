#version 450
layout(binding=1) uniform sampler2D dataMaps[1];
layout(location=0) in vec3 world;
layout(location=1) in vec2 bary;
layout(location=2) flat in ivec2 address;
layout(location=3) flat in vec3 n;
layout(location=4) flat in vec3 eye;
layout(location=0) out vec4 outColor;
layout(location=1) out vec4 outPosition;
layout(location=2) out vec4 outNormal;
vec3 site(int i,int j) {
    int k = address.x+i*(2*address.y+3-i)/2+j;
    vec4 s = texelFetch(dataMaps[0],ivec2(k%256,k/256),0);
    return s.rgb*exp2(round(s.a*255.0)-128.0);
}
void main() {
    if (dot(eye-world,n)<=0.0) discard;
    int N = address.y;
    vec2 p = clamp(bary,0.0,1.0)*float(N);
    int i = min(int(p.x),N-1);
    int j = min(int(p.y),N-1-i);
    vec2 f = clamp(p-vec2(i,j),0.0,1.0);
    float sum = f.x+f.y;
    vec3 b = site(i+1,j), c = site(i,j+1), rgb;
    if (sum>1.0 && i+j+2<=N) {
        rgb = (sum-1.0)*site(i+1,j+1)+(1.0-f.y)*b+(1.0-f.x)*c;
    } else {
        f /= max(1.0,sum);
        rgb = max(0.0,1.0-sum)*site(i,j)+f.x*b+f.y*c;
    }
    outColor = vec4(pow(rgb/(1.0+rgb),vec3(1.0/2.2)),1.0);
    outPosition = vec4(world,uintBitsToFloat(0x40000000u));
    outNormal = vec4(n,0.0);
}
