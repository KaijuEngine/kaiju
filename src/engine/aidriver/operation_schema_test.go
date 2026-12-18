package aidriver

import (
	"encoding/json"
	"testing"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/engine"
	"kaijuengine.com/platform/windowing"
)

func TestGameOperationDiscovery(t *testing.T) {
	h := NewSession(&engine.Host{Window: &windowing.Window{}}).Handler()
	raw, err := json.Marshal(session.Args{"script": `
		local s=kaiju.describe('game.step').schema
		assert(s.defaults.frames==1 and s.parameters[1].optional and not s.undoable)
		assert(kaiju.describe('game.checkpoint').schema.defaults.fields[1]=='active')
		assert(kaiju.describe('game.checkpoint').schema.parameters[7].name=='region')
		assert(kaiju.describe('game.checkpoint').schema.parameters[8].name=='hud')
		assert(kaiju.describe('game.check_resolutions').schema.classes.KaijuWindowSize[1].name=='width')
		assert(kaiju.describe('game.inspect_entity').schema.parameters[2].name=='name')
		assert(kaiju.describe('game.assert_entity').schema.parameters[3].name=='active')
		assert(kaiju.describe('game.assert_visible').schema.defaults.tolerance==2)
		assert(kaiju.describe('game.body2d').schema.parameters[1].name=='id')
		assert(kaiju.describe('game.ray2d').schema.parameters[3].optional)
		assert(type(kaiju.game.physics2d)=='function')
		assert(kaiju.describe('game.tile').schema.parameters[3].name=='y')
		assert(kaiju.describe('game.tiles').schema.parameters[1].name=='id')
		local collider
		for _,f in ipairs(kaiju.describe('game.tiles').schema.resultFields) do
			if f.name=='tileCollider' then collider=f end
		end
		assert(collider and collider.optional)
		assert(kaiju.describe('render.regression').schema.parameters[1].name=='baseline')
		assert(kaiju.describe('game.input').schema.classes.KaijuInputEvent[1].name=='type')
		assert(kaiju.describe('render.profile').schema.defaults.settle==4)
		assert(kaiju.describe('capture.targets').schema.parameters[1].name=='target')
		assert(kaiju.capture.targets{target="game"}.fields[2]=="settle")
		assert(kaiju.capture.targets().game.types.settle=="integer")
		assert(kaiju.capture.targets().window.ready and kaiju.capture.targets().studio==nil)
		assert(kaiju.describe('session').mode=='game')
	`})
	if err != nil {
		t.Fatal(err)
	}
	_, err = h(t.Context(), "execute", raw)
	if err != nil {
		t.Fatal(err)
	}
	r, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"operations.describe","params":{"name":"game.actions"}}`))
	if err != nil {
		t.Fatal(err)
	}
	d := r.Data.(session.Args)["result"].(session.Operation)
	if d.Effect != session.Read || d.Mode != "game" || d.Schema.ResultFields[2].Name != "actions" {
		t.Fatalf("%+v", d)
	}
	if _, err = h(t.Context(), "inspect", json.RawMessage(`{"query":"operations.describe","params":{"name":"stage.save"}}`)); err == nil {
		t.Fatal("advertised unavailable operation")
	}
}
