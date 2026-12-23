package org.kaiju.giprobe;

import android.graphics.Bitmap;
import android.opengl.*;
import static android.opengl.EGL14.*;
import static android.opengl.GLES30.*;
import java.io.*;
import java.nio.*;
import java.nio.file.Files;

// Synchronized 720p raster diagnostic. Same vertices, depth, direct lighting
// and trajectories across all arms. The app never reads the phone display.
final class Raster {
    private static final int W=1280,H=720;
    private int vertices,rows,regionalBuffer;
    private boolean path,regional;
    private DataInputStream input;
    private OutputStream commands;
    private byte[] table;
    private ByteBuffer pixels;
    private final int[] programs=new int[2], poses=new int[2], lamps=new int[2];
    private static final String INPUTS =
        "layout(location=0) in vec3 pos; layout(location=1) in vec3 normal; layout(location=2) in vec3 rho;\n"+
        "layout(location=3) in vec2 address; uniform highp sampler2D lightmap; uniform vec3 eye;\n";
    private static final String PROJECTION =
        "void main(){vec3 f=normalize(vec3(0.,.35,-1.5)-eye),r=normalize(cross(f,vec3(0,1,0))),u=cross(r,f);\n"+
        "vec3 v=pos-eye;float z=dot(f,v);gl_Position=vec4(dot(r,v)/(.52056705*16./9.)+z/1280.,dot(u,v)/.52056705-z/720.,1.001*z-.1,z);\n"+
        "p=pos;n=normal;a=rho;\n";
    private static final String VS = INPUTS+
        "out vec3 p,n,a,front,back; vec3 fetch(int i){return texelFetch(lightmap,ivec2(i%256,i/256),0).rgb;}\n"+
        PROJECTION+
        "#ifdef GI\nfront=fetch(int(address.x));back=fetch(int(address.y));\n#endif\n}";
    private static final String DIRECT =
        "void main(){vec3 d=lamp-p;float r=max(dot(d,d),.01);vec3 q=gl_FrontFacing?n:-n;\n"+
        "vec3 rgb=vec3(16,14,12)*max(dot(d,q),0.)/(3.14159265*r*sqrt(r));\n";
    private static final String FS =
        "precision highp float;in vec3 p,n,a,front,back; uniform vec3 lamp; uniform bool indirect;out vec4 pixel;\n"+
        DIRECT+
        "#ifdef GI\nif(indirect)rgb=vec3(0);rgb+=gl_FrontFacing?front:back;\n#endif\npixel=vec4(sqrt(a*rgb),1);}";
    // Four adjacent actual hits. Instance and normal filters are only
    // proxies for connectivity. CPU arbitrary-hit lookup tests segments.
    private static final String PATH_VS = INPUTS+
        "out vec3 p,n,a; flat out float id;\n"+
        PROJECTION+"id=address.x;}";
    private static final String PATH_FS =
        "precision highp float;in vec3 p,n,a;flat in float id;uniform vec3 lamp;uniform bool indirect;out vec4 pixel;\n"+
        "uniform highp sampler2D lightmap; vec4 readSlot(int i){return texelFetch(lightmap,ivec2(i%256,i/256),0);}\n"+
        "vec3 gatherLight(vec3 q){vec2 s=vec2(gl_FragCoord.x-.5,719.5-gl_FragCoord.y)*vec2(28./1280.,16./720.)-.5;\n"+
        "ivec2 base=ivec2(floor(s));vec2 t=fract(s);vec3 sum=vec3(0);float den=0.;\n"+
        "for(int j=0;j<4;j++){ivec2 d=ivec2(j%2,j/2),k=clamp(base+d,ivec2(0),ivec2(27,15));\n"+
        "int i=1+3*(k.x+28*k.y); vec4 b=readSlot(i);float c=dot(readSlot(i+1).xyz,q);\n"+
        "if(id==b.w && c>=.68){vec2 w=mix(1.-t,t,vec2(d));vec3 e=p-b.xyz;\n"+
        "float f=w.x*w.y/(.015+max(0.,dot(e,e)+4.*abs(dot(e,q))+.5*(1.-c)));sum+=f*readSlot(i+2).rgb;den+=f;}}\n"+
        "return den>0.?sum/den:vec3(0);}\n"+
        DIRECT+"#ifdef GI\nif(indirect)rgb=vec3(0);rgb+=gatherLight(q);\n#endif\npixel=vec4(sqrt(a*rgb),1);}";
    // Each vertex carries two oriented microtriangle addresses. The
    // imported RGB scale and 3-bit source indices occupy four RGBA32UI
    // texels per record. Select the visible side before interpolation.
    private static final String REGION_VS =
        "layout(location=0) in vec3 pos;layout(location=1) in vec3 normal;layout(location=2) in vec3 rho;\n"+
        "layout(location=3) in vec2 address;uniform vec3 eye,lamp;out vec3 p,n,a,front,back;\n"+
        "#ifdef GI\nuniform highp usampler2D atlas;\n"+
        "vec3 response(int id){ivec2 uv=ivec2((id%64)*4,id/64);uvec4 t[4];"+
        "for(int j=0;j<4;j++)t[j]=texelFetch(atlas,uv+ivec2(j,0),0);"+
        "uint e=t[0].x;vec3 color=vec3(e&511u,(e>>9)&511u,(e>>18)&511u)*exp2(float(e>>27)-24.);"+
        "vec3 x=(lamp-vec3(-3.6,.8,-3.4))*vec3(7./7.2,1.,1.);ivec3 b=ivec3(floor(x));vec3 f=fract(x);float sum=0.;"+
        "for(int i=0;i<8;i++){ivec3 c=ivec3(i&1,(i>>1)&1,i>>2);ivec3 s=b+c;"+
        "int bit=80+3*(s.x+8*s.y+24*s.z),j=bit/32,k=bit%32;uint q=t[j/4][j%4]>>k;"+
        "if(k>29){j++;q|=t[j/4][j%4]<<(32-k);}int index=int(q&7u);float v=float(index==7);"+
        "if(index>0&&index<7){int m=index-1;v=float((t[0][1+m/4]>>(8*(m%4)))&255u)/255.;}"+
        "vec3 w=mix(1.-f,f,vec3(c));sum+=w.x*w.y*w.z*v*v;}return color*sum*vec3(16,14,12);}\n#endif\n"+
        PROJECTION+"#ifdef GI\nfront=response(int(dot(normal,eye-pos)>0.?address.x:address.y));back=front;\n#endif\n}";

    private static int shader(int kind,String source,boolean gi) {
        int handle=glCreateShader(kind);
        glShaderSource(handle,"#version 300 es\n"+(gi?"#define GI\n":"")+source);
        glCompileShader(handle);
        int[] ok=new int[1];
        glGetShaderiv(handle,GL_COMPILE_STATUS,ok,0);
        if (ok[0]==0) throw new IllegalStateException(glGetShaderInfoLog(handle));
        return handle;
    }
    private static void check() {
        int e=glGetError();
        if (e!=0) throw new IllegalStateException("GL "+e);
    }
    private void setup(File root) throws IOException {
        for(int i=0;i<2;i++){
            int p=programs[i]=glCreateProgram();
            glAttachShader(p,shader(GL_VERTEX_SHADER,regional?REGION_VS:path?PATH_VS:VS,i==1));
            glAttachShader(p,shader(GL_FRAGMENT_SHADER,path?PATH_FS:FS,i==1));
            glLinkProgram(p);
            int[] ok=new int[1];
            glGetProgramiv(p,GL_LINK_STATUS,ok,0);
            if(ok[0]==0)throw new IllegalStateException(glGetProgramInfoLog(p));
            poses[i]=glGetUniformLocation(p,"eye");
            lamps[i]=glGetUniformLocation(p,"lamp");
        }
        byte[] mesh=Files.readAllBytes(new File(root,"scene.bin").toPath());
        vertices=mesh.length/44;
        int[] id=new int[1];
        glGenBuffers(1,id,0);
        regionalBuffer=id[0];
        glBindBuffer(GL_ARRAY_BUFFER,id[0]);
        glBufferData(GL_ARRAY_BUFFER,mesh.length,ByteBuffer.allocateDirect(mesh.length).put(mesh).rewind(),GL_STATIC_DRAW);
        for(int i=0;i<4;i++){
            glEnableVertexAttribArray(i);
            glVertexAttribPointer(i,i==3?2:3,GL_FLOAT,false,44,12*i);
        }
        glGenTextures(1,id,0);
        glBindTexture(GL_TEXTURE_2D,id[0]);
        glTexStorage2D(GL_TEXTURE_2D,1,regional?GL_RGBA32UI:GL_RGBA32F,256,rows);
        glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MIN_FILTER,GL_NEAREST);
        glTexParameteri(GL_TEXTURE_2D,GL_TEXTURE_MAG_FILTER,GL_NEAREST);
        glEnable(GL_DEPTH_TEST);
        glViewport(0,0,W,H);
        if(!regional)table=new byte[rows*4096];
        pixels=ByteBuffer.allocateDirect(rows*4096).order(ByteOrder.LITTLE_ENDIAN);
        if(regional){
            long start=System.nanoTime();
            byte[] data=Files.readAllBytes(new File(root,"regional.bin").toPath());
            pixels.put(data).rewind();
            glTexSubImage2D(GL_TEXTURE_2D,0,0,0,256,rows,GL_RGBA_INTEGER,GL_UNSIGNED_INT,pixels);
            glFinish();
            uploadNs=System.nanoTime()-start;
        }
        check();
    }
    private long uploadNs;
    private void update(int i) throws IOException {
        if(regional)return;
        commands.write(i);
        commands.flush();
        input.readFully(table);
        pixels.clear();
        pixels.put(table).rewind();
        glTexSubImage2D(GL_TEXTURE_2D,0,0,0,256,rows,GL_RGBA,GL_FLOAT,pixels);
    }
    private void draw(int gi,int i,boolean orbit) {
        double angle=2*Math.PI*(i+1)/120;
        glUseProgram(programs[gi]);
        glUniform3f(poses[gi],orbit?(float)(4.5*Math.sin(angle)):0,1.65f,orbit?(float)(4.5*Math.cos(angle)):4.9f);
        glUniform3f(lamps[gi],-.8f+(orbit?2:(float)(2*Math.sin(angle))),2.3f,1.1f);
        glClear(GL_COLOR_BUFFER_BIT|GL_DEPTH_BUFFER_BIT);
        glDrawArrays(GL_TRIANGLES,0,vertices);
        glFinish();
    }
    private void capture(File root,int gi,int i,boolean only,String name) throws IOException {
        glUseProgram(programs[gi]);
        glUniform1i(glGetUniformLocation(programs[gi],"indirect"),only?1:0);
        draw(gi,i,i==59);
        ByteBuffer raw=ByteBuffer.allocateDirect(W*H*4);
        glReadPixels(0,0,W,H,GL_RGBA,GL_UNSIGNED_BYTE,raw);
        check();
        if(only)try(FileOutputStream f=new FileOutputStream(new File(root,"pixels"+i+".bin"))){
            f.getChannel().write(raw);
        }
        Bitmap bmp=Bitmap.createBitmap(W,H,Bitmap.Config.ARGB_8888);
        bmp.copyPixelsFromBuffer(raw.rewind());
        android.graphics.Matrix flip=new android.graphics.Matrix();
        flip.setScale(1,-1);
        try(FileOutputStream f=new FileOutputStream(new File(root,name+".png"))){
            Bitmap.createBitmap(bmp,0,0,W,H,flip,false).compress(Bitmap.CompressFormat.PNG,100,f);
        }
    }
    // Extra order control. Charge subdivision against the original direct
    // mesh and alternate which arm runs first at each camera/light pose.
    private void paired(File root,PrintStream out) throws IOException {
        byte[] mesh=Files.readAllBytes(new File(root,"original.bin").toPath());
        int[] original=new int[1];
        glGenBuffers(1,original,0);
        glBindBuffer(GL_ARRAY_BUFFER,original[0]);
        glBufferData(GL_ARRAY_BUFFER,mesh.length,ByteBuffer.allocateDirect(mesh.length).put(mesh).rewind(),GL_STATIC_DRAW);
        int splitVertices=vertices;
        for(int run=0;run<3;run++)for(int orbit=0;orbit<2;orbit++){
            long[][] times=new long[3][120];
            for(int j=-32;j<120;j++){
                int i=(j+120)%120;
                for(int k=0;k<3;k++){
                    int arm=(i+run+(i%2==0?k:2-k))%3;
                    vertices=arm==0?mesh.length/44:splitVertices;
                    glBindBuffer(GL_ARRAY_BUFFER,arm==0?original[0]:regionalBuffer);
                    for(int attr=0;attr<4;attr++)glVertexAttribPointer(attr,attr==3?2:3,GL_FLOAT,false,44,12*attr);
                    long start=System.nanoTime();
                    draw(arm==2?1:0,i,orbit==1);
                    if(j>=0)times[arm][i]=System.nanoTime()-start;
                }
            }
            check();
            for(int i=0;i<120;i++)out.println("RPAIR,"+run+","+orbit+","+i+","+times[0][i]+","+times[1][i]+","+times[2][i]);
        }
        vertices=splitVertices;
        glBindBuffer(GL_ARRAY_BUFFER,regionalBuffer);
        for(int i=0;i<4;i++)glVertexAttribPointer(i,i==3?2:3,GL_FLOAT,false,44,12*i);
    }
    @SuppressWarnings("deprecation")
    void measure(File root,Process job,PrintStream out,boolean paths,boolean region) throws IOException {
        regional=region;
        path=paths;
        input=new DataInputStream(job.getInputStream());
        commands=job.getOutputStream();
        String line;
        while((line=input.readLine())!=null&&!line.startsWith("READY "))out.println(line);
        if(line==null)throw new IOException("no mesh");
        rows=Integer.parseInt(line.substring(6));
        long start=System.nanoTime();
        EGLDisplay display=eglGetDisplay(EGL_DEFAULT_DISPLAY);
        if(!eglInitialize(display,null,0,null,0))throw new IOException("eglInitialize");
        EGLConfig[] configs=new EGLConfig[1];
        int[] config={EGL_SURFACE_TYPE,EGL_PBUFFER_BIT,EGL_RENDERABLE_TYPE,64,EGL_DEPTH_SIZE,24,
                      EGL_RED_SIZE,8,EGL_GREEN_SIZE,8,EGL_BLUE_SIZE,8,EGL_ALPHA_SIZE,8,EGL_NONE};
        if(!eglChooseConfig(display,config,0,configs,0,1,new int[1],0))throw new IOException("config");
        EGLContext context=eglCreateContext(display,configs[0],EGL_NO_CONTEXT,new int[]{EGL_CONTEXT_CLIENT_VERSION,3,EGL_NONE},0);
        EGLSurface surface=eglCreatePbufferSurface(display,configs[0],new int[]{EGL_WIDTH,W,EGL_HEIGHT,H,EGL_NONE},0);
        if(!eglMakeCurrent(display,surface,surface,context))throw new IOException("eglMakeCurrent");
        try {
            setup(root);
            if(regional)out.println("RUPLOAD,"+uploadNs+","+pixels.capacity());
            glFinish();
            out.println("RASTERGL,"+glGetString(GL_RENDERER)+","+vertices+","+(System.nanoTime()-start));
            if(regional&&new File(root,"original.bin").isFile())paired(root,out);
            else for(int run=0;run<3;run++){
                // Paired direct/relight and direct/orbit blocks, reversed on run 2.
                for(int block=0;block<4;block++){
                    int arm=run==1?3-block:block;
                    boolean orbit=arm>=2;
                    int gi=arm%2;
                    if(!path&&orbit&&gi==1)update(29);
                    long[] elapsed=new long[120],send=new long[120],solve=new long[120];
                    for(int j=-32;j<120;j++){
                        int i=(j+120)%120;
                        long a=System.nanoTime();
                        if(gi==1&&(!orbit||path))update(orbit?120+i:i);
                        long b=System.nanoTime();
                        draw(gi,i,orbit);
                        long end=System.nanoTime();
                        if(j>=0){elapsed[j]=end-a;send[j]=b-a;if(gi==1&&!regional)solve[j]=Integer.toUnsignedLong(pixels.getInt(12));}
                    }
                    check();
                    if(arm==1&&!regional)for(int j=0;j<120;j++)out.println("SOLVEPACK,"+run+","+j+","+solve[j]+","+send[j]);
                    if(path&&arm==3)for(int j=0;j<120;j++)out.println("ORBITPACK,"+run+","+j+","+solve[j]+","+send[j]);
                    for(int j=0;j<120;j++)out.println("RASTER,"+run+","+arm+","+j+","+elapsed[j]+","+send[j]);
                }
            }
            capture(root,0,29,false,"direct");
            update(29);
            capture(root,1,29,false,"lit");
            capture(root,1,29,true,"indirect");
            if(path)update(179);
            capture(root,1,59,true,"reverse");
            update(89);
            capture(root,1,89,true,"moved");
            commands.write(255);
            commands.flush();
        } finally {
            eglMakeCurrent(display,EGL_NO_SURFACE,EGL_NO_SURFACE,EGL_NO_CONTEXT);
            eglDestroySurface(display,surface);
            eglDestroyContext(display,context);
            eglTerminate(display);
        }
    }
}
