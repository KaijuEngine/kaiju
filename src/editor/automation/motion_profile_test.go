package automation

import "testing"

func TestMotionProfile(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			_, o := contentProject(t)
			h := Session(mode, motionLive{o}, Permissions{}).Handler()
			run(t, h, contentMotion+`
    m.seek{time=.25}
    local r=m.profile{times={0,.5,1},width=96,height=48}
    assert(r.valid and r.animated and not r.procedural and r.tracks==1)
    assert(#r.frames==3 and r.frames[2].time==.5 and r.width==96)
    assert(r.frames[1].triangles>0 and r.frames[1].batches>0 and r.frames[1].cpuMs>=0)
    assert(m.inspect().time==.25)
    m.draw{width=16,height=16,duration=1,script=[[if time==1 then error("bad frame") end return {}]]}
    local p=m.profile{}
    assert(p.procedural and not p.valid and p.frames[3].error)
   `)
		})
	}
}
