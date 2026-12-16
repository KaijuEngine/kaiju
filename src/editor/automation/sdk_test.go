package automation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	pfs "kaijuengine.com/editor/project/project_file_system"
)

func TestSDKPinSwitch(t *testing.T) {
	root, a := contentProject(t)
	t.Setenv("KAIJU_SDK_ROOT", t.TempDir())
	before := pfs.EngineFS
	t.Cleanup(func() { pfs.EngineFS = before })
	source := fstest.MapFS{
		"go.mod":            {Data: []byte("module kaijuengine.com\n")},
		"build/raw_game.go": {Data: []byte("package build")},
		"engine/host.go":    {Data: []byte("package engine\ntype Original struct{}")},
	}
	pfs.EngineFS.EngineFileSystemInterface = source
	pin := func() string {
		t.Helper()
		_, version, err := pfs.ManagedSDK("")
		if err != nil {
			t.Fatal(err)
		}
		return version
	}
	original := pin()
	source["engine/host.go"].Data = []byte("package engine\ntype Revised struct{}")
	revised := pin()
	h := Session("headless", a, Permissions{}).Handler()
	for _, version := range []string{original, revised, original} {
		data, _ := json.Marshal(pfs.EngineConfig{Mode: "managed", Version: version})
		if err := os.WriteFile(filepath.Join(root, "engine.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
		expected := "engine.Original"
		if version == revised {
			expected = "engine.Revised"
		}
		run(t, h, `local r=kaiju.sdk.search{query="engine"} assert(r.total==1 and r.matches[1].symbol=="`+expected+`")`)
	}
}

func TestSDKDiscovery(t *testing.T) {
	root, a := contentProject(t)
	write := func(file, content string) {
		t.Helper()
		path := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("kaiju/go.mod", "module kaijuengine.com\n")
	write("kaiju/build/raw_game.go", "package build")
	write("kaiju/engine/host.go", `package engine
type Base struct{}
type Host struct{
    *Base
    private int
    // Ready indicates readiness.
    Ready bool
}
type Vector = VectorT[int]
type VectorT[T any] [3]T
func (v VectorT[T]) X()T{return v[0]}
type Clock interface{ Tick(n int) bool }
const Pi = 3.14
// Run schedules a dynamic mesh update.
//
//     host.Run(2)
func(h *Host)Run(frames int){panic("private implementation")}`)
	write("kaiju/engine/editor.go", "//go:build editor\n\npackage engine\nfunc RunEditor(){}")
	write("kaiju/engine/host_test.go", "package engine\nfunc TestRun(){}")
	write("kaiju/internal/hidden.go", "package hidden\nfunc Run(){}")
	for _, mode := range []string{"headless", "editor"} {
		h := Session(mode, a, Permissions{}).Handler()
		run(t, h, `
    local sdk=kaiju.sdk
    local hits=sdk.search{query="dynamic mesh",limit=1}
    assert(hits.total==1 and hits.matches[1].symbol=="engine.Host.Run")
    local f=sdk.describe{symbol=hits.matches[1].symbol}
    assert(f.signature=="func (h *Host) Run(frames int)",f.signature)
    assert(f.file=="engine/host.go" and f.line>1 and f.doc:find("host.Run",1,true))
    local typ=sdk.describe{symbol="kaijuengine.com/engine.Host"}
    assert(#typ.members==3 and not typ.signature:find("private"),typ.signature)
    assert(sdk.describe{symbol="engine.Host.Base"}.signature=="*Base")
    assert(sdk.describe{symbol="engine.Host.Ready"}.doc=="Ready indicates readiness.")
    assert(sdk.describe{symbol="engine.Clock.Tick"}.signature=="Tick(n int) bool")
    assert(sdk.describe{symbol="engine.Vector.X"}.symbol=="engine.VectorT.X")
    assert(sdk.describe{symbol="engine.Pi"}.signature=="const Pi = 3.14")
    assert(sdk.search{query="RunEditor"}.total==0 and sdk.search{query="TestRun"}.total==0)
  `)
		inspect := func(in string) string {
			r, err := h(t.Context(), "inspect", json.RawMessage(in))
			if err != nil {
				t.Fatal(err)
			}
			raw, _ := json.Marshal(r.Data)
			return string(raw)
		}
		if !strings.Contains(inspect(`{"query":"sdk.search","filter":"Run","limit":1}`), `"total":1`) {
			t.Fatal("unexpected matches")
		}
		for _, in := range []string{`{"query":"sdk.search","filter":"host","limit":51}`, `{"query":"sdk.describe","params":{"symbol":"engine.Host.private"}}`, `{"query":"sdk.describe","params":{"symbol":"Pi","path":"."}}`} {
			if _, err := h(t.Context(), "inspect", json.RawMessage(in)); err == nil {
				t.Errorf("accepted %s", in)
			}
		}
		file := "kaiju/engine/" + mode + ".go"
		write(file, "package engine\nvar Fresh"+mode+" int")
		if !strings.Contains(inspect(`{"query":"sdk.search","filter":"Fresh`+mode+`"}`), `"total":1`) {
			t.Fatal("stale cache")
		}
	}
}

func TestSDKCheckout(t *testing.T) {
	if testing.Short() {
		t.Skip("indexes the runtime source tree")
	}
	root, a := contentProject(t)
	dir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(Args{"mode": "custom", "path": dir})
	if err := os.WriteFile(filepath.Join(root, "engine.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	h := Session("headless", a, Permissions{}).Handler()
	run(t, h, `
 local sdk=kaiju.sdk
 local hit=sdk.search{query="dynamic mesh",limit=1}.matches[1]
 assert(hit.symbol=="rendering.MeshCache.DynamicMesh",hit.symbol)
 assert(sdk.describe{symbol=hit.symbol}.signature:find("verts"))
 assert(sdk.describe{symbol="matrix.Vec3.Add"}.kind=="method")
 assert(sdk.describe{symbol="rendering.Vertex.Position"}.kind=="field")
 `)
}
