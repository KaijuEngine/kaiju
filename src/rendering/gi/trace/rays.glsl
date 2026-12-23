layout(local_size_x=8,local_size_y=8) in;
layout(std430,set=0,binding=0) buffer Frame { uint a[]; };
vec3 read3(uint i){return uintBitsToFloat(uvec3(a[i],a[i+1],a[i+2]));}
void write3(uint i,vec3 x){uvec3 v=floatBitsToUint(x);a[i]=v.x;a[i+1]=v.y;a[i+2]=v.z;}
const float farT=1e20;
// Return the triangle word address. Primary rays cull back faces, while
// subsequent rays stop at either side, including opaque unlit backs.
uint hit(vec3 p,vec3 d,inout float limit,bool shadow,bool primary){
    vec3 inv=1.0/mix(d,vec3(1e-20),lessThan(abs(d),vec3(1e-20)));
    uint result=0;
    for(uint k=0;k<a[5];){
        uint n=240+8*k;
        vec3 pad=vec3(0.00003);
        vec3 l=(read3(n)-p-pad)*inv, h=(read3(n+3)-p+pad)*inv;
        vec3 lo=min(l,h),hi=max(l,h);
        if(max(max(lo.x,lo.y),max(lo.z,0.0))>min(min(hi.x,hi.y),min(hi.z,limit))){
            k=a[n+7];continue;
        }
        k++;
        uint range=a[n+6];
        uint i=a[2]+15*(range>>3);
        for(uint left=range&7;left>0;left--,i+=15){
            vec3 u=read3(i+3),v=read3(i+6);
            vec3 q=cross(d,v);
            float det=dot(u,q);
            if(abs(det)<1e-12 || (primary && a[10]==0 && det<0.0))continue;
            vec3 delta=p-read3(i);
            float x=dot(delta,q)/det;
            if(x<0.0||x>1.0)continue;
            vec3 s=cross(delta,u);
            float y=dot(d,s)/det;
            if(y<0.0||x+y>1.0)continue;
            float t=dot(v,s)/det;
            if(t<=1e-6||t>=limit)continue;
            if(shadow)return i;
            result=i;
            limit=t;
        }
    }
    return result;
}
uint seed;
float random01(){
    seed=seed*747796405u+2891336453u;
    uint x=((seed>>((seed>>28u)+4u))^seed)*277803737u;
    return float((x>>22u)^x)*(1.0/4294967296.0);
}
vec3 cosineRay(vec3 normal){
    float z=random01()*2.0-1.0,angle=random01()*6.2831853;
    vec3 w=normal+vec3(sqrt(max(0.,1.-z*z))*vec2(cos(angle),sin(angle)),z);
    return dot(w,w)>1e-10 ? normalize(w):normal;
}
vec3 direct(vec3 p,vec3 normal){
    float r=uintBitsToFloat(a[9]);
    vec3 sum=vec3(0),sun=read3(30);
    float t=farT;
    if(dot(normal,sun)>0.0 && hit(p,sun,t,true,false)==0)
        sum+=read3(27)*min(1.,dot(normal,sun));
    for(uint j=0;j<a[8];j++){
        vec3 delta=read3(36+6*j)-p;
        float v=dot(normal,delta),d2=dot(delta,delta);
        if(v<=0.0||(r>0.0&&d2>=r*r))continue;
        t=sqrt(d2);
        float gain=min(1.,v/t)/max(.04,d2);
        if(r>0.)gain*=1.-smoothstep(r*0.666667,r,t);
        if(hit(p,delta/t,t,true,false)==0)sum+=read3(39+6*j)*gain;
    }
    return sum;
}
// Test each forward edge once on the receiver plane. Even if the
// opposite pixel has the same triangle id, a partition may cross it.
bool blockedEdge(vec3 start,vec3 ray,vec3 n,vec3 lift){
    float denom=dot(n,ray);
    if(denom>=-1e-6)return true;
    vec3 eye=read3(12);
    vec3 delta=eye-start+ray*(dot(start-eye,n)/denom);
    float limit=1.;
    return hit(start+lift,delta,limit,true,false)!=0;
}
