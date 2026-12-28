package automation

import "testing"

func TestTerrainPointWrites(t *testing.T) {
	_, h := testSession()
	run(t, h, `local t=kaiju.terrain
    local d=t.create{name="Shelf",width=8,depth=8,columns=4,rows=4}
    local bounds={layer=2,subpriority=10,min={-1,-1,-1},max={1,1,1},channels={"Rock"}}
    local function write()
        local q=t.query(bounds)
        assert(#q.points==1)
        local p=q.points[1]
        assert(p.vertex==13 and p.position[2]==0 and p.normal[2]==1 and p.weights.Rock==0)
        p.position[2]=2
        p.weights.Rock=.75
        q.label="Outcrop"
        return q
    end
    local a=write()
    d=t.write(a)
    local sample=t.sample{vertex=13}
    assert(sample.position[2]==2 and sample.weights.Rock==.75)
    assert(not pcall(t.write,a))
    local b=write()
    assert(t.write(b).revision==d.revision)
    b.points[1].source[2]=5
    assert(not pcall(t.write,b))
    b=write()
    b.points[1].position={1,2}
    assert(not pcall(t.write,b))
    b=write()
    b.points[1].weights.Rock=2
    assert(not pcall(t.write,b))
    assert(t.inspect().revision==d.revision)
    d=t.undo{revision=d.revision}
    assert(t.sample{vertex=13}.position[2]==0)
    d=t.redo{revision=d.revision}
    assert(t.sample{vertex=13}.position[2]==2)
    assert(not pcall(t.query,{min={-1,1,1},max={1,0,0}}))
    assert(not pcall(t.query,{min={0,1},max={1,1,1}}))`)
}

func TestTerrainPointSpawners(t *testing.T) {
	_, h := testSession()
	run(t, h, `local t=kaiju.terrain
    local d=t.create{name="Terraces",width=8,depth=8,columns=4,rows=4}
    local patch={revision=d.revision,tool="patch",layer=2,subpriority=1,label="Steps",settings={radius=1},points={{position={0,2,0}},{position={2,3,0}}}}
    d=t.spawn(patch)
    assert(t.sample{vertex=13}.position[2]==2 and t.sample{vertex=14}.position[2]==3)
    patch.revision=d.revision
    assert(t.spawn(patch).revision==d.revision)
    patch.points={{position={0,1,0}}}
    d=t.spawn(patch)
    assert(t.sample{vertex=13}.position[2]==1 and t.sample{vertex=14}.position[2]==0)
    local source={positions={{-1,0,-1},{0,0,1},{1,0,-1}},indices={0,1,2}}
    local mesh={revision=d.revision,tool="mesh",layer=2,subpriority=2,label="Project",settings={source=source,falloff=0},points={{position={2,4,0}},{position={-2,3,0}}}}
    d=t.spawn(mesh)
    assert(t.sample{vertex=14}.position[2]==4 and t.sample{vertex=12}.position[2]==3)
    mesh.revision=d.revision
    mesh.points={}
    d=t.spawn(mesh)
    assert(t.sample{vertex=14}.position[2]==0 and t.sample{vertex=12}.position[2]==0)
    assert(t.sample{vertex=13}.position[2]==1)`)
}
