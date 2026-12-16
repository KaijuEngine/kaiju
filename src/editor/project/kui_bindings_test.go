package project

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const controlsFile = "src/gamecontent/kui_gen.go"
const boundHUD = `<kui version="1"><body key="r"><label key="objective" bind="objective">Keys</label><progress key="meter" bind="cloakCharge"/></body></kui>`

func TestGenerateUIBindings(t *testing.T) {
	p := guidProject(t)
	root, db := p.FileSystem(), p.CacheDatabase()
	screen := guidAsset(t, p, "Kui", "screen", boundHUD, "")
	guidAsset(t, p, "Kui", "draft", "unfinished", "")
	if err := db.Expose(root, "screen", "HUD"); err != nil {
		t.Fatal(err)
	}
	if err := db.GenerateUIBindings(root); err != nil {
		t.Fatal(err)
	}
	first := guidRead(t, p, controlsFile)
	if !strings.Contains(first, "type HUDControls struct") || !strings.Contains(first, "*ui.ProgressBar") {
		t.Fatal(first)
	}
	guidWrite(t, p, screen, strings.Replace(boundHUD, "cloakCharge", "Objective", 1))
	if err := db.GenerateUIBindings(root); err == nil || !strings.Contains(err.Error(), "duplicate binding") {
		t.Fatal(err)
	}
	if guidRead(t, p, controlsFile) != first {
		t.Fatal("bad edit changed output")
	}
	guidWrite(t, p, screen, boundHUD)
	if err := db.Expose(root, "screen", ""); err != nil {
		t.Fatal(err)
	}
	if err := db.GenerateUIBindings(root); err != nil || strings.Contains(guidRead(t, p, controlsFile), "HUDControls") {
		t.Fatal("stale control type", err)
	}
	guidWrite(t, p, controlsFile, "package gamecontent")
	if err := db.GenerateUIBindings(root); err == nil || guidRead(t, p, controlsFile) != "package gamecontent" {
		t.Fatal("lost user code")
	}
}

func TestCompileUIBindings(t *testing.T) {
	if testing.Short() {
		t.Skip("builds generated bindings in a game workspace")
	}
	p := guidProject(t)
	root, db := p.FileSystem(), p.CacheDatabase()
	engineDir, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	guidWrite(t, p, "go.work", fmt.Sprintf("go 1.27.0\nuse ./src\nuse %q\n", filepath.ToSlash(engineDir)))
	guidWrite(t, p, "src/go.mod", "module game\ngo 1.27.0\n")
	guidWrite(t, p, "src/hud.go", `package game
import(
 "game/gamecontent"
 "kaijuengine.com/engine/ui/kui"
 "kaijuengine.com/engine/ui/markup/document"
)
func update(doc *document.Document)error{
 hud,err:=kui.Bind[gamecontent.HUDControls](doc)
 if err!=nil{return err}
 hud.Objective.SetText("Take the jewel")
 hud.CloakCharge.SetValue(.7)
 return nil
}`)
	guidAsset(t, p, "Kui", "hud", boundHUD, "")
	if err := db.Expose(root, "hud", "HUD"); err != nil {
		t.Fatal(err)
	}
	if err := db.GenerateUIBindings(root); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "build", "./src/...")
	cmd.Dir = root.Name()
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=", "GOWORK="+filepath.Join(root.Name(), "go.work"))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
