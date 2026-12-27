package automation

import "testing"

func TestTerrainInputEdits(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			_, o := contentProject(t)
			h := Session(mode, o, Permissions{Save: true}).Handler()
			run(t, h, `local t=kaiju.terrain
				local d=t.create{name="Details",empty=true}
				d=t.patch{revision=d.revision,edits={
					{op="tool",tool="heightmap",size={4,8,4},label="Relief",raster={width=2,height=2,values={0,1,.5,.75}}},
					{op="tool",tool="convert",label="Shelf",source={positions={{5,0,0},{5,0,1},{6,0,0}},indices={0,1,2}}},
					{op="operation",targetLabel="Shelf",action="duplicate"}
				}}
				local function source(i) return t.inspect{detail="source",index=i}.detail end
				local function samples() return t.inspect{detail="raster",index=1}.detail.values end
				local function reject(edit)
					local ok=pcall(t.patch,{revision=d.revision,edits={
						{op="update",index=1,inputEdits={{kind="sample",index=2,value=.25}}},
						{op="update",index=2,inputEdits={{kind="vertex",index=1,position={5,4,0}},edit}}
					}})
					assert(not ok and d.revision==t.inspect().revision)
					assert(samples()[2]==1 and source(2).vertices[1].position[2]==0)
				end
				reject{kind="vertex",index=0,normal={0,1,0}}
				reject{kind="vertex",index=1,position={8,0}}
				reject{kind="vertex",index=1,uv={1,2,3}}
				reject{kind="face",index=1,corners={1,2,3,4}}
				reject{kind="face",index=1,corners={1,2,0}}
				reject{kind="removeVertex",index=2}
				reject{kind="sample",index=1,value=0}
				reject{kind="missing"}
				local changed=t.patch{revision=d.revision,edits={
					{op="update",targetLabel="Relief",inputEdits={{kind="sample",index=2,value=.25},{kind="sample",index=4,value=0}}},
					{op="update",index=2,label="Upper shelf",delta={0,1,0},inputEdits={
						{kind="pivot",pivot={5,0,0}},
						{kind="addChannel",channel="sand"},
						{kind="vertex",index=2,position={5,4,1},normal={1,0,0},normalGroup=7,
							uv={.25,.5},color={.5,1,0,1},channel="sand",value=.75},
						{kind="face",index=1,corners={2,3,1},section=8}
					}}
				}}
				assert(samples()[2]==.25 and samples()[3]==.5 and samples()[4]==0)
				assert(t.sample{vertex=2}.position[2]==2 and t.sample{vertex=6}.position[2]==5)
				assert(source(2).vertices[2].weights.sand==.75 and source(3).vertices[2].weights.sand==nil)
				local u=t.undo{revision=changed.revision}
				assert(u.revision==d.revision and samples()[2]==1 and source(2).vertices[2].uv==nil)
				assert(t.redo{revision=u.revision}.revision==changed.revision)
				t.save{revision=changed.revision}`)
			run(t, h, `local t=kaiju.terrain
				local d=t.open{path="database/terrain/Details.terrain.json"}
				local s=t.inspect{detail="source",index=2}.detail
				local v=s.vertices[2]
				assert(s.mesh.pivot[1]==5 and v.position[2]==4 and v.normal[1]==1 and v.normalGroup==7)
				assert(v.uv[2]==.5 and v.color[1]==.5 and v.weights.sand==.75)
				assert(s.vertices[3].uv[1]==6 and s.vertices[3].color[4]==1)
				assert(s.triangles[1].section==8 and s.triangles[1].corners[1]==2)
				assert(t.inspect{detail="surface"}.detail.triangles[3].section==8)
				assert(t.inspect{detail="source",index=3}.detail.vertices[2].position[2]==0)
				assert(t.inspect{detail="raster",index=1}.detail.values[4]==0)
				d=t.patch{revision=d.revision,edits={{op="update",targetLabel="Upper shelf",inputEdits={
					{kind="duplicateVertex",index=2},
					{kind="addFace",corners={4,3,1},section=4},
					{kind="removeFace",index=1},
					{kind="removeVertex",index=2},
					{kind="removeChannel",channel="sand"},
					{kind="recalculateNormals"}
				}}}}
				s=t.inspect{detail="source",index=2}.detail
				assert(#s.vertices==3 and #s.triangles==1 and s.triangles[1].section==4)
				assert(t.inspect{detail="surface"}.detail.triangles[3].section==4)
				assert(s.triangles[1].corners[1]==3 and s.triangles[1].corners[2]==2)
				assert(s.vertices[3].uv[2]==.5 and s.vertices[3].normalGroup==7 and s.vertices[3].color[1]==.5)
				assert(s.vertices[3].weights.sand==nil and s.vertices[3].normal[2]>0)`)
		})
	}
}
