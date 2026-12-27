package automation

import "testing"

func TestTerrainModifierInstances(t *testing.T) {
	_, h := testSession()
	run(t, h, `local t=kaiju.terrain
	for _,tool in ipairs({"texture","mesh"}) do
		local d=t.create{name="Instances",width=8,depth=8,columns=4,rows=4}
		local s={mode="instances",strength=1,falloff=0,radius=1}
		local offset=0
		if tool=="mesh" then
			s.instanceMode="axis"
			s.source={positions={{-1,0,-1},{0,0,1},{1,0,-1}},indices={0,1,2}}
			s.drawGlobalBounds=true
			s.drawAffectedBox=true
		else
			s.instanceMode="replace"
			s.raster={width=2,height=2,values={1,1,1,1}}
			s.value=0
			offset=1
		end
		local function check(left,right)
			assert(t.sample{vertex=12}.position[2]==left+offset)
			assert(t.sample{vertex=13}.position[2]==0)
			assert(t.sample{vertex=14}.position[2]==right+offset)
			local op=t.inspect{detail="operation",index=1}.detail.operation
			assert(#op.points==2 and op.mode=="instances" and op.instanceMode==s.instanceMode)
		end
		local edit={op="tool",tool=tool,points={{-2,1,0},{2,2,0}}}
		for k,v in pairs(s) do edit[k]=v end
		d=t.patch{revision=d.revision,edits={edit}}
		check(1,2)
		d=t.patch{revision=d.revision,edits={{op="update",index=1,points={{-2,3,0},{2,2,0}}}}}
		check(3,2)
		d=t.undo{revision=d.revision}
		d=t.undo{revision=d.revision}
		d=t.spawn{revision=d.revision,layer=2,subpriority=1,label="Steps",tool=tool,settings=s,
			points={{position={-2,2,0}},{position={2,3,0}}}}
		check(2,3)
		d=t.undo{revision=d.revision}
	end`)
}
