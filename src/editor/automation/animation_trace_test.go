package automation

import "testing"

func TestAnimationTraceLua(t *testing.T) {
	_, o := contentProject(t)
	h := Session("headless", o, Permissions{}).Handler()
	run(t, h, `
		local a = kaiju.animation
		local d = a.new{name="Signals",duration=2,cues={
			{time=0.5,component="motor",event="arrive",reverse=true},
			{time=1,component="audio",event="play",target="Lid"},
			{time=0,component="motor",event="start"}
		}}
		local t = a.trace{start=true,mode="pingpong",to=4}
		assert(t.revision==d.revision and #t.events==4)
		assert(t.events[1].index==2 and t.events[1].elapsed==0)
		assert(t.events[3].target=="Lid" and t.events[3].event=="play")
		local last = t.events[4]
		assert(last.index==0 and last.time==0.5 and last.elapsed==3.5)
		assert(last.component=="motor" and last.event=="arrive" and last.target=="")
		local back = a.trace{from=2,to=0}.events
		assert(#back==1 and back[1].index==0)
		assert(#a.trace{from=1,to=2.5,mode="loop"}.events==2)
		assert(#a.trace{from=1,to=1}.events==0)
		a.preview{time=1.5}
	`)
	rejectAnimation(t, h, `kaiju.animation.trace{from=1,start=true}`, "start requires from=0")
	rejectAnimation(t, h, `kaiju.animation.trace{to=-1}`, "finite nonnegative")
	rejectAnimation(t, h, `kaiju.animation.trace{mode="loop",to=100000}`, "budget exceeded")
	run(t, h, `assert(kaiju.animation.current().time==1.5)`)
}
