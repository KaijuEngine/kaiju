package automation

import (
	"context"
	"fmt"
	"testing"
)

type bakeAdapter struct {
	motionLive
	calls int
}

func (a *bakeAdapter) BakeRVT(_ context.Context, _ *Document, id, revision string, levels int) (Args, error) {
	a.calls++
	return Args{"id": id, "revision": revision, "bakedLevels": levels}, nil
}

func TestRVTMCPBakeCommit(t *testing.T) {
	_, o := contentProject(t)
	adapter := &bakeAdapter{motionLive: motionLive{o}}
	const request = `kaiju.rvt.bake{id="soil",revision="one",levels=2}`
	h := Session("editor", adapter, Permissions{}).Handler()
	studioMustFail(t, h, request, "save")
	h = Session("editor", adapter, Permissions{Save: true}).Handler()
	studioMustFail(t, h, request+` error("aborted")`, "aborted")
	studioMustFail(t, h, `kaiju.rvt.bake{id="soil",revision="one"}`, "explicit")
	if adapter.calls != 0 {
		t.Fatal("unauthorized or failed request committed a bake")
	}
	result := run(t, h, request)
	if adapter.calls != 1 || result.Data.(Args)["action"].(Args)["bakedLevels"] != 2 {
		t.Fatal(result)
	}
}

func TestRVTSession(t *testing.T) {
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			_, o := contentProject(t)
			h := Session(mode, motionLive{o}, Permissions{Save: true}).Handler()
			saved := run(t, h, `local r=kaiju.rvt.open() r.path="Content/Valley.rvt" r.settings.layout="surface" kaiju.rvt.save(r)`)
			id := saved.Data.(Args)["action"].(Args)["id"].(string)
			run(t, h, fmt.Sprintf(`local r=kaiju.rvt.open{id=%q} assert(r.settings.layout=="surface")
			r.settings.uploadsPerFrame=13 kaiju.rvt.save(r)`, id))
			run(t, h, `local r=kaiju.rvt.open{path="Content/Valley.rvt"} assert(r.settings.uploadsPerFrame==13)
			local s=kaiju.stage.current()
			s:create("entity",{name="Volume",components={rvtVolume={Asset=r.id}}})
			s:create("cube",{name="Ground",position={6,0,0},components={terrainVT={Asset=r.id,Writer=true,Receiver=false}}})
			local fit=kaiju.rvt.fit{id="Volume",selection={"Ground"}}
			assert(fit.min[1]>0 and fit.max[1]>6)`)
		})
	}
}
