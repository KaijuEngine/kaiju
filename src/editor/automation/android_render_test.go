package automation

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"kaijuengine.com/editor/authoring"
)

func TestAndroidRenderSettings(t *testing.T) {
	root, o := contentProject(t)
	file := filepath.Join(root, "database", "project.json")
	if err := os.WriteFile(file, []byte(`{"Name":"Example","display":{"futureKey":23}}`), 0600); err != nil {
		t.Fatal(err)
	}
	h := Session("headless", o, Permissions{Save: true}).Handler()
	run(t, h, `assert(kaiju.project.android_render().percent==0)
		assert(kaiju.project.set_android_render{percent=50})`)
	run(t, h, `assert(kaiju.project.android_render().percent==50)`)
	reopened, err := authoring.Open(root, "")
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.ProjectDisplay.AndroidRenderPercent != 50 {
		t.Fatal(reopened.ProjectDisplay)
	}
	raw, err := os.ReadFile(file)
	if err != nil || !bytes.Contains(raw, []byte(`"futureKey":23`)) || !bytes.Contains(raw, []byte(`"Name":"Example"`)) {
		t.Fatalf("settings lost: %s (%v)", raw, err)
	}
	for _, bad := range []any{nil, -1, 24, 25.1, 101} {
		if _, err := reopened.SetAndroidRender(Args{"percent": bad}); err == nil {
			t.Fatal("accepted percent", bad)
		}
	}
	run(t, h, `assert(kaiju.project.set_android_render{percent=0})`)
	if _, err := reopened.SetAndroidRender(Args{"percent": 75}); err == nil {
		t.Fatal("overwrote another session's change")
	}
}
