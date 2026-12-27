package automation

import "testing"

func TestTerrainWaterTrace(t *testing.T) {
	_, h := testSession()
	run(t, h, `local t=kaiju.terrain
 local d=t.create{name="Creek",width=16,depth=16,columns=16,rows=16}
 d=t.patch{revision=d.revision,edits={{op="tool",tool="water",label="Spring",mode="river",subpriority=3,waterMaterial="Stream",waterWidth=6,waterDepth=2,waterSpeed=-3,waterBank=1,points={{-6,0,0},{6,0,0}}}}}
 local water=t.inspect().water
 assert(#water==1 and water[1].name=="Spring" and water[1].material=="Stream")
 local origins={{0.25,5,0.25},{100,5,0}}
 local r=t.trace{origins=origins,channels={"Water"},frontOnly=true}
 local q=r.hits[1]
 assert(r.count==1 and #r.hits==2 and not r.hits[2].hit)
 assert(q.hit and q.face>0 and q.indices[1]>0 and q.section==0 and q.distance==7 and q.position[2]==-2 and q.normal[2]==1 and q.vertexNormal[2]>.9)
 assert(q.weights.Water==1 and q.collisionSurface=="0")
 local sheet=t.trace{origins=origins,water=1}.hits[1]
 assert(sheet.position[2]==0 and sheet.weights.FlowX==-3 and sheet.weights.Depth==2 and sheet.weights.FlowZ==0)
 assert(t.trace{origins=origins,limit=1}.count==0)
 assert(t.trace{origins={{0,-9,0}},direction={0,2,0}}.count==1)
 assert(t.trace{origins={{0,-9,0}},direction={0,2,0},frontOnly=true}.count==0)
 assert(t.trace{origins=origins,layer=2,subpriority=3}.hits[1].position[2]==0)
 assert(t.trace{origins=origins,layer=2,operation=1}.hits[1].position[2]==-2)
 assert(not pcall(t.trace,{origins=origins,direction={0,0,0}}))
 assert(not pcall(t.trace,{origins={{0,2}}}))
 assert(not pcall(t.trace,{origins=origins,direction={0,-1}}))
 assert(not pcall(t.trace,{origins=origins,channels={"Unknown"}}))
 assert(not pcall(t.trace,{origins=origins,water=2}))
 assert(t.inspect().revision==d.revision)`)
}
