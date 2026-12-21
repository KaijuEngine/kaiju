package automation

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/automation/mcp"
)

func navigationScript(t *testing.T, h mcp.Handler, script string) {
	t.Helper()
	req, err := json.Marshal(Args{"script": "local n=kaiju.navigation\n" + script})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = h(t.Context(), "execute", req); err != nil {
		t.Fatal(err)
	}
}

func TestNavigationMCP(t *testing.T) {
	example, err := os.ReadFile("../../../docs/examples/automation/navigation.lua")
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"headless", "editor"} {
		t.Run(mode, func(t *testing.T) {
			s := Session(mode, nil, Permissions{})
			if !slices.Contains(s.Capabilities, "navigation") {
				t.Fatal("no navigation")
			}
			help := s.Help("navigation.set_silhouette")
			if len(help) != 1 || help[0].Schema == nil || len(help[0].Schema.Parameters) != 5 {
				t.Fatalf("missing schema: %+v", help)
			}
			server := httptest.NewServer(mcp.HTTPHandler("test", s.Handler()))
			defer server.Close()
			h := mcp.Client(server.URL+"/mcp", "test")
			navigationScript(t, h, string(example))
			navigationScript(t, Session(mode, nil, Permissions{}).Handler(), `assert(not n.summary().open)`)
			if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"navigation.reset"}`)); err == nil {
				t.Fatal("command through inspect")
			}
			for _, code := range []string{
				"n.reset() error('discard')",
				"n.cancel_move{id='walker'} n.bake{floor={0,0,1}}",
				"n.request{goal={0,0,0}}",
				"n.bake{floor={0,0,4,4,0},bad=true}",
				"n.step{ticks=-1}",
				"n.bake{floor={0,0,1000000,1000000,0}}",
				"n.stream{sectors={{x=0,z=0}}}",
				"n.set_silhouette{id='missing',enabled=true}",
				"n.set_silhouette{id='short',box={center={0,1},half={1,1,1}}}",
				"n.water_walkway{id='bad',faces={{{0,0,0},{1,0,1}}}}",
				"n.bake_path{stops={{id='bad'}}}",
			} {
				req, _ := json.Marshal(Args{"script": "local n=kaiju.navigation " + code})
				if _, err := h(t.Context(), "execute", req); err == nil {
					t.Errorf("accepted %s", code)
				}
			}
			result, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"navigation.nav_status","params":{"id":"walker"}}`))
			if err != nil {
				t.Fatal(err)
			}
			pos := result.Data.(Args)["result"].(Args)["position"].([]any)
			if x, err := pos[0].(json.Number).Float64(); err != nil || x <= 12 {
				t.Fatal(pos, err)
			}
			navigationScript(t, h, `
    assert(n.restore().checkpoint)
    assert(n.nav_status{id="walker"}.position[1]==12)
    n.step{ticks=2}
    assert(n.nav_status{id="walker"}.status=="blocked")
    n.set_owner{id="door",position={32,0,2}}
    n.apply()
    assert(n.owner{id="door"}.position[1]==32)
    local box=n.silhouette{id="gate"}
    assert(box.blocking and box.enabled and box.owner=="door" and box.box.center[1]==32)
    n.set_speed{id="walker",speed=1}
    n.observers{observers={{12,0,2}}}
    n.step{ticks=30}
    assert(n.nav_status{id="walker"}.position[1]>12)
    n.correct{id="walker",position={15,0,2}}
    n.cancel_move{id="walker"}
    assert(n.nav_status{id="walker"}.status=="idle")
    n.set_silhouette{id="gate",remove=true}
    local a,b=vec3(12,0,2),vec3(20,0,2)
    assert(n.check{start=a,goal=b}.traversable)
    assert(n.project{position=a}.found)
    assert(n.trace{start=a,goal=b}.areas[1]=="walk")
    assert(#n.bake_path{stops={{id="a",position=a},{id="b",position=b}}}.path.legs==1)
    assert(n.tiles{limit=1}.total>1)
    assert(#n.polygons{limit=1}.polygons==1)
    assert(n.open().open)
    assert(not n.reset().open)`)
		})
	}
}

func TestNavigationStreaming(t *testing.T) {
	h := Session("headless", nil, Permissions{}).Handler()
	navigationScript(t, h, `
  n.bake{floor={0,0,96,4,0},sectors={{x=0,z=0}}}
  assert(n.regions().total==2)
  local corridor=n.corridor{start={54,0,2},goal={90,0,2}}
  assert(corridor.connected and #corridor.crossings==1)
  local r=n.request{start={54,0,2},goal={90,0,2}}
  assert(r.request==1)
  n.capture()
  n.step()
  assert(n.result(r).status=="partial")
  assert(#n.summary().needed>0)`)
	navigationScript(t, h, `
  n.set_position{request=1,position={60,0,2}}
  n.stream{sectors={{x=0,z=0},{x=1,z=0}}}
  n.step()
  assert(n.result{request=1}.status=="ready")
  n.restore()
  n.step()
  assert(n.result{request=1}.status=="partial")
  n.cancel{request=1}`)
}

func TestNavigationPhysicalObstacle(t *testing.T) {
	h := Session("headless", nil, Permissions{}).Handler()
	navigationScript(t, h, `
  n.bake{floor={0,0,10,4,0}}
  n.move_to{id="a",start={1,0,2},goal={7,0,2}}
  local floor={center={5,-.5,2},half={5,.5,2}}
  local wall={center={4,.5,2},half={.05,.5,2}}
  n.step{ticks=150,colliders={floor,wall}}
  local a=n.nav_status{id="a"}
  assert(a.status=="blocked" and a.position[1]>3.5 and a.position[1]<4)
  assert(a.route.status=="ready")`)
	navigationScript(t, h, `
  n.step{ticks=150,colliders={{center={5,-.5,2},half={5,.5,2}}}}
  assert(n.nav_status{id="a"}.status=="arrived")`)
}

func TestNavigationWater(t *testing.T) {
	h := Session("headless", nil, Permissions{}).Handler()
	navigationScript(t, h, `
  n.bake{floor={0,0,32,6,0}, current={.1,0},
    profiles={{name="dry",radius=.2,height=1,step=.11,grade=1.1,speed=2},
              {name="wet",radius=.2,height=1,step=.11,grade=1.1,speed=2,swimSpeed=1.4}},
    faces={{area="swim",depth={2,2,2},points={{0,2,0},{32,2,6},{32,2,0}}},
           {area="swim",depth={2,2,2},points={{0,2,0},{0,2,6},{32,2,6}}}}}
  local p={start={12,2,3},goal={20,2,3},profile="dry"}
  assert(n.probe(p).status~="ready")
  n.water_walkway{id="bridge",faces={{{11,2,1},{21,2,5},{21,2,1}},{{11,2,1},{11,2,5},{21,2,5}}}}
  assert(n.probe(p).status=="ready")
  n.water_walkway{id="bridge"}
  assert(n.probe(p).status~="ready")
  n.move_to{id="swimmer",start={12,1.27,3},goal={20,1.27,3},profile="wet"}
  n.step{ticks=60}
  assert(n.nav_status{id="swimmer"}.position[1]>12)`)
}

// Adventure's attach script started a move on an object-only map, then
// cancelled when the next simulation tick found no walkable surface.
func TestLuaNavigationFromAttach(t *testing.T) {
	h := Session("editor", nil, Permissions{}).Handler()
	navigationScript(t, h, `
  local mesh=n.bake{
   profiles={{name="humanoid",radius=.2,height=1,step=.11,grade=1.1,speed=2}},
   faces={{area="solid",points={{0,0,0},{1,0,1},{1,0,0}}}}
  }
  assert(mesh.layers==0)
  n.set_silhouette{id="door",box={center={0,.5,0},half={.1,.5,1}}}
  n.set_silhouette{id="door",enabled=false}
  n.move_to{id="actor",start={0,0,0},goal={3,0,0},profile="humanoid"}
  assert(n.nav_status{id="actor"}.status=="pending")`)
	navigationScript(t, h, `
  n.step()
  assert(n.nav_status{id="actor"}.status=="unreachable")
  n.cancel_move{id="actor"}
  assert(n.nav_status{id="actor"}.status=="idle")`)
}
