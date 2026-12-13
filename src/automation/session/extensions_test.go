package session

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
)

const extensionSource = `return kaiju.editor.tool{
	name="Build Steps",
	parameters={count={type="int",min=1,max=5,default=3},label={type="string",default="Stone"}},
	execute=function(p)
		for i=1,p.count do kaiju.stage.current():create("cube",{name=p.label}) end
		return p.label
	end
}`

func TestPrepareExtensionIsolated(t *testing.T) {
	for _, id := range []string{"", "test", ".test", "com..test", "com/dir", "Com.Test", "com." + strings.Repeat("a", 93)} {
		if _, err := PrepareExtension(t.Context(), id, extensionSource); err == nil {
			t.Fatalf("accepted invalid id %q", id)
		}
	}
	for name, source := range map[string]string{
		"missing":      "return true",
		"syntax":       "return (",
		"after define": strings.TrimPrefix(extensionSource, "return ") + "\nerror('oops')",
		"two tools":    strings.TrimPrefix(extensionSource, "return ") + "\n" + extensionSource,
		"before":       "kaiju.stage.current():create('cube')\n" + extensionSource,
		"caught":       "pcall(kaiju.editor.run_tool,'Other')\n" + extensionSource,
		"invalid":      strings.Replace(extensionSource, "max=5", "max=2", 1),
		"oversize":     strings.Repeat(" ", 65536) + extensionSource,
	} {
		if p, err := PrepareExtension(t.Context(), "com.example.steps", source); err == nil || p != nil {
			t.Errorf("accepted invalid extension %q", name)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := PrepareExtension(ctx, "com.example.steps", extensionSource); !errors.Is(err, context.Canceled) {
		t.Fatalf("ignored cancellation: %v", err)
	}
}

func TestInstalledToolLifecycle(t *testing.T) {
	const id = "com.example.steps"
	const key = id + ".Build Steps"
	var b fakeToolBatch
	var callbacks int
	tools := &Toolbox{OnRegister: func(string, string) { callbacks++ }}
	s := Session{Mode: "editor", Tools: tools, Capabilities: []string{"save"},
		Operations: []Operation{{Name: "stage.create", Effect: Edit}, {Name: "stage.save", Effect: Save}, {Name: "actions.run", Effect: Command}},
		Begin:      func(context.Context) Batch { return &b }}
	h := s.Handler()
	run := func(script string) (any, error) {
		raw, _ := json.Marshal(Args{"script": script})
		result, err := h(t.Context(), "execute", raw)
		if err != nil {
			return nil, err
		}
		return result.Data.(Args)["value"], nil
	}
	install := func(id, source string) ToolInfo {
		t.Helper()
		p, err := PrepareExtension(t.Context(), id, source)
		if err != nil {
			t.Fatal(err)
		}
		tools.InstallExtension(p)
		return p.Info()
	}
	info := install(id, extensionSource)
	install("org.other", extensionSource)
	if _, err := run(extensionSource); err != nil {
		t.Fatal(err)
	}
	if callbacks != 1 || b.created != 0 || len(s.Help("Build Steps")) != 3 || info.Name != key || info.Label != "Build Steps" {
		t.Fatalf("unexpected registrations: %+v", s.Help("Build Steps"))
	}
	if _, err := run(strings.Replace(extensionSource, info.Label, key, 1)); err == nil {
		t.Fatal("session script replaced extension")
	}
	info.Parameters["count"]["default"] = int64(99)
	current, ok := tools.Lookup(key)
	if !ok || current.Parameters["count"]["default"] != int64(3) {
		t.Fatal("mutable tool metadata escaped")
	}
	if val, err := run(current.Example); err != nil || val != "Stone" || b.created != 3 {
		t.Fatalf("example invocation: %v %v", val, err)
	}
	const text = "a\"});error('bad')--\\\n\u00a0雪\u200b\u0000"
	invoke, err := current.Invocation(Args{"label": text, "count": int64(1)})
	if err != nil {
		t.Fatal(err)
	}
	if val, err := run(invoke); err != nil || val != text || b.created != 4 {
		t.Fatalf("quoted invocation: %q %v", val, err)
	}
	for _, bad := range []Args{{"count": int64(7)}, {"count": 1.5}, {"unknown": true}, {"label": "\xff"}, {"count": math.NaN()}} {
		if _, err := current.Invocation(bad); err == nil {
			t.Errorf("accepted invalid invocation %v", bad)
		}
	}
	updated := install(id, strings.Replace(extensionSource, "Build Steps", "Renamed", 1))
	if _, ok := tools.Lookup(key); ok || len(s.Help("tools."+key)) != 0 {
		t.Fatal("old name retained on replacement")
	}
	if _, err := run(current.Example); err == nil {
		t.Fatal("stale invocation called renamed extension")
	}
	if _, err := PrepareExtension(t.Context(), id, "invalid!"); err == nil {
		t.Fatal("invalid replacement accepted")
	}
	if _, err := run(updated.Example); err != nil || b.created != 7 {
		t.Fatalf("failed update lost previous definition: %v", err)
	}
	for _, op := range []string{"kaiju.stage.current():save()", "actions.run('foo')"} {
		blocked := install(id, strings.Replace(extensionSource, "return p.label", op, 1))
		before := b.commits
		if _, err := run(blocked.Example); err == nil || !strings.Contains(err.Error(), "unavailable in registered tools") || b.commits != before {
			t.Fatalf("isolation failed for %s: %v", op, err)
		}
	}
	tools.RemoveExtension(id)
	if _, ok := tools.Lookup(key); ok || len(s.Help("Build Steps")) != 2 {
		t.Fatal("extension cleanup failed")
	}
	for _, name := range []string{"org.other.Build Steps", "Build Steps"} {
		if _, ok := tools.Lookup(name); !ok {
			t.Fatalf("removal disturbed %s", name)
		}
	}
}
