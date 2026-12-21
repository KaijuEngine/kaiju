// Generate the parity fixtures using the pinned native libraries.
#include "Recast.h"
#include "RecastDump.h"
#include <cstdio>
#include "DetourAlloc.h"
#include "DetourNavMeshBuilder.h"
#include "DetourNavMeshQuery.h"

static bool writeDetourReference(const char* path) {
 const unsigned short vertices[]={0,0,0, 0,0,4, 4,0,4, 4,0,0, 8,0,4, 8,0,0};
 const unsigned short wall=0xffff;
 const unsigned short polys[]={0,1,2,3,wall,wall,1,wall, 3,2,4,5,0,wall,wall,wall};
 const unsigned short flags[]={2,2}; const unsigned char areas[]={1,1};
 dtNavMeshCreateParams p={};
 p.verts=vertices; p.vertCount=6; p.polys=polys; p.polyCount=2; p.polyFlags=flags; p.polyAreas=areas; p.nvp=4;
 p.bmax[0]=8;p.bmax[1]=2;p.bmax[2]=4;p.cs=1;p.ch=.25f;p.walkableHeight=1;p.walkableRadius=.25f;p.walkableClimb=.125f;p.buildBvTree=true;
 unsigned char* data=nullptr; int size=0;
 if(!dtCreateNavMeshData(&p,&data,&size))return false;
 FILE* out=std::fopen(path,"wb");if(!out){dtFree(data);return false;}
 bool written=std::fwrite(data,1,size,out)==static_cast<size_t>(size);std::fclose(out);
 dtNavMesh mesh; if(dtStatusFailed(mesh.init(data,size,DT_TILE_FREE_DATA))){dtFree(data);return false;}
 dtNavMeshQuery query;if(dtStatusFailed(query.init(&mesh,32)))return false;
 const float a[]={1,0,2},b[]={7,0,2},ext[]={.3f,1,.3f};
 dtQueryFilter filter;dtPolyRef start,end,route[8];int n=0;
 return written && dtStatusSucceed(query.findNearestPoly(a,ext,&filter,&start,nullptr)) &&
  dtStatusSucceed(query.findNearestPoly(b,ext,&filter,&end,nullptr)) &&
  dtStatusSucceed(query.findPath(start,end,a,b,&filter,route,&n,8)) && n==2;
}

struct Output : duFileIO {
 FILE *f;
 explicit Output(const char* path) : f(std::fopen(path,"wb")) {}
 ~Output() override {if(f) std::fclose(f);}
 bool isWriting() const override {return f!=nullptr;}
 bool isReading() const override {return false;}
 bool read(void*,size_t) override {return false;}
 bool write(const void* p,size_t n) override {return f&&std::fwrite(p,1,n,f)==n;}
};
int main(int argc,char** argv) {
 if(argc!=4)return 1;
 if(!writeDetourReference(argv[3]))return 5;
 rcContext ctx(false); rcHeightfield hf; rcCompactHeightfield chf; rcContourSet contours;
 const float lo[]={-2.5f,-1.25f,-2.5f},hi[]={1.5f,2.75f,1.5f};
 const float verts[]={-2.5f,-.25f,-2.5f,1.5f,-.25f,-2.5f,1.5f,.25f,1.5f,-2.5f,.25f,1.5f};
 const int tris[]={0,2,1,0,3,2}; const unsigned char areas[]={1,1};
 if(!rcCreateHeightfield(&ctx,hf,16,16,lo,hi,.25f,.0625f) ||
    !rcRasterizeTriangles(&ctx,verts,4,tris,areas,2,hf,2))return 2;
 rcFilterLedgeSpans(&ctx,8,2,hf);rcFilterWalkableLowHeightSpans(&ctx,8,hf);
 if(!rcBuildCompactHeightfield(&ctx,8,2,hf,chf)||!rcErodeWalkableArea(&ctx,1,chf)||
    !rcBuildDistanceField(&ctx,chf)||!rcBuildRegions(&ctx,chf,0,1,4)||
    !rcBuildContours(&ctx,chf,1,12,contours))return 3;
 Output a(argv[1]),b(argv[2]);
 return duDumpCompactHeightfield(chf,&a)&&duDumpContourSet(contours,&b)?0:4;
}
