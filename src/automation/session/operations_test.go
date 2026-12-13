package session

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

type extension struct{ calls []string }

func (e *extension) Call(name string, a Args) (any, error) {
	e.calls = append(e.calls, name)
	return a, nil
}
func (e *extension) Commit() error { return nil }

func TestExtensionPolicy(t *testing.T) {
	var e extension
	// Adding a table binding must not require editing Lua, MCP or the CLI.
	s := Session{Mode: "editor", Begin: func(context.Context) Batch { return &e }, Operations: []Operation{
		{Name: "example.read", Bind: true, Effect: Read, Usage: "read a value"},
		{Name: "example.edit", Bind: true, Effect: Edit},
		{Name: "example.write", Bind: true, Effect: Save},
		{Name: "example.command", Bind: true, Effect: Command},
	}}
	h := s.Handler()
	execute := func(source string) error {
		raw, _ := json.Marshal(Args{"script": source, "params": Args{"text": "a 'quoted' string"}})
		_, err := h(t.Context(), "execute", raw)
		return err
	}
	if err := execute(`assert(__call==nil)
   local p=kaiju.params()
   assert(kaiju.example.read(p).text=="a 'quoted' string")
   assert(kaiju.example.edit{n=42}.n==42)
   assert(kaiju.help.describe("kaiju.example.edit")[1].effect=="edit")`); err != nil {
		t.Fatal(err)
	}
	if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"example.read","params":{"query":"test"}}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := h(t.Context(), "inspect", json.RawMessage(`{"query":"example.edit"}`)); err == nil {
		t.Fatal("inspect dispatched edit")
	}
	if err := execute("kaiju.example.write()"); err == nil || !strings.Contains(err.Error(), "permission") {
		t.Fatal(err)
	}
	if err := execute(`kaiju.editor.tool{name="Reusable",execute=function(p) kaiju.example.edit{n=1} end}`); err != nil {
		t.Fatal(err)
	}
	if err := execute(`kaiju.editor.run_tool("Reusable")`); err != nil {
		t.Fatal(err)
	}
	if err := execute(`kaiju.editor.tool{name="Denied",execute=function(p) kaiju.example.command{} end}`); err != nil {
		t.Fatal(err)
	}
	if err := execute(`kaiju.editor.run_tool("Denied")`); err == nil || !strings.Contains(err.Error(), "unavailable") {
		t.Fatal(err)
	}
	if got := strings.Join(e.calls, ","); got != "example.read,example.edit,example.read,example.edit" {
		t.Fatal(got)
	}
}
