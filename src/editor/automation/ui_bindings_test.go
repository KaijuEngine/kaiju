package automation

import (
	"encoding/json"
	"testing"
)

func TestUIBindingsSession(t *testing.T) {
	_, o := contentProject(t)
	for _, mode := range []string{"headless", "editor"} {
		h := Session(mode, o, Permissions{}).Handler()
		run(t, h, `local u=kaiju.ui
  local d=u.create{path="Content/UI/Hud.kui",source=[[<kui version="1"><body key="r"><progress key="bar" bind="charge"/></body></kui>]]}
  local info=u.bindings()
  assert(info.revision==d.revision)
  local field=info.controls[1]
  assert(field.field=="Charge" and field.type=="ProgressBar" and field.key=="bar")`)
		if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"ui.bindings","params":{"path":"Content/UI/Unknown.kui"}}`)); err == nil {
			t.Fatal("accepted nonexistent screen")
		}
	}
}
