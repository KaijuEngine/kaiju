package session

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type fakeToolBatch struct {
	created int
	commits int
}

func (b *fakeToolBatch) Call(op string, args Args) (any, error) {
	if op != "stage.create" {
		return nil, errors.New("unexpected operation " + op)
	}
	b.created++
	return Args{"name": args["name"]}, nil
}
func (b *fakeToolBatch) Commit() error { b.commits++; return nil }

func TestSessionTools(t *testing.T) {
	var b fakeToolBatch
	var example string
	s := Session{Mode: "editor", Operations: []Operation{{Name: "stage.create", Effect: Edit}}, Begin: func(context.Context) Batch { return &b }, Tools: &Toolbox{OnRegister: func(name, usage string) { example = usage }}}
	call := s.Handler()
	run := func(script string) (any, error) {
		raw, _ := json.Marshal(Args{"script": script})
		result, err := call(t.Context(), "execute", raw)
		if err != nil {
			return nil, err
		}
		return result.Data.(Args)["value"], nil
	}
	const def = `return kaiju.editor.tool{
		name="Columns",
		parameters={count={type="int",min=1,max=5,default=3},label={type="string",default="Stone"}},
		execute=function(p)
			local stage=kaiju.stage.current()
			for i=1,p.count do stage:create("cube",{name=p.label}) end
			return p.count
		end
	}`
	if _, err := run(def); err != nil {
		t.Fatal(err)
	}
	if b.created != 0 || len(s.Help("Columns")) != 1 || !strings.Contains(example, "Columns") {
		t.Fatal("tool not exposed or executed during definition")
	}
	if v, err := run(example); err != nil || v != int64(3) || b.created != 3 {
		t.Fatalf("default call %v %v %d", v, err, b.created)
	}
	if v, err := run(`return kaiju.editor.run_tool("Columns",{count=1})`); err != nil || v != int64(1) || b.created != 4 {
		t.Fatalf("custom call %v %v", v, err)
	}
	if _, err := run(`return kaiju.editor.run_tool("Columns",{count=6})`); err == nil {
		t.Fatal("accepted invalid parameter")
	}
	if _, err := run(`return kaiju.editor.tool{name="Large",parameters={text={type="string",default=string.rep("x",2048)}},execute=function() end}`); err == nil || len(s.Help("tools.Large")) != 0 {
		t.Fatal("registered an oversized generated example")
	}
	if _, err := run(`return kaiju.editor.tool{name="Save",execute=function()kaiju.stage.current():save()end}`); err != nil {
		t.Fatal(err)
	}
	n := b.commits
	if _, err := run(`pcall(kaiju.editor.run_tool, "Save")`); err == nil || !strings.Contains(err.Error(), "unavailable in registered tools") || b.commits != n {
		t.Fatalf("registered tool isolation failed: %v", err)
	}
}
