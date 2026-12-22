package automation

import (
	"fmt"
	"testing"
)

func TestMotionStageSession(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			_, o := contentProject(t)
			h := Session(mode, motionLive{o}, Permissions{Save: true}).Handler()
			saved := run(t, h, contentMotion+`m.save{path="Content/Display.kmotion"}`)
			id := saved.Data.(Args)["action"].(Args)["id"].(string)
			run(t, h, fmt.Sprintf(`
				local s=kaiju.stage.current()
				local e=s:create("cube",{name="Display",components={motion={
					Id=%q,Output="texture",Slot=0,Width=256,Height=128,Parameters={goal=50}
				}}})
				local cfg=e:describe().components.motion
				assert(cfg.Parameters.goal==50 and cfg.Parameters.color==nil)
				assert(cfg.Width==256 and cfg.Height==128 and cfg.Output=="texture" and cfg.Slot==0)
				cfg.Parameters.color="#0f0"
				e.components={motion={Parameters=cfg.Parameters}}
				e.components={motion={Speed=2}}
				local saved=e:describe().components.motion
				assert(saved.Parameters.goal==50 and saved.Parameters.color=="#0f0" and saved.Speed==2)
			`, id))
		})
	}
}
