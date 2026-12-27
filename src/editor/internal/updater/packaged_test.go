package updater

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Opt-in because this starts real graphical editors. Use a temporary profile,
// and keep the test process in control of every child, even on failure.
func TestPackagedNightlies(t *testing.T) {
	if os.Getenv("KAIJU_TEST_NIGHTLY") != "1" {
		t.Skip("requires packaged editor sources and a desktop")
	}
	dir := t.TempDir()
	work, err := filepath.EvalSymlinks(dir)
	must(t, err)
	t.Setenv("XDG_CONFIG_HOME", work)
	t.Setenv("APPDATA", filepath.Join(work, "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(work, "Local"))
	t.Setenv("KAIJU_SDK_ROOT", filepath.Join(work, "sdk"))
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	must(t, err)
	build := func(path, tag string) {
		const prefix = " -X kaijuengine.com/editor/internal/updater."
		flags := "-s -w" + prefix + "Tag=" + tag + prefix + "Revision=test" + prefix + "PublicKeys=" + base64.StdEncoding.EncodeToString(pub)
		cmd := exec.CommandContext(t.Context(), "go", "run", "./generators/embed_src", "-tags=debug,editor", "build", "-ldflags="+flags, "-o", path, ".")
		cmd.Dir = "../../.."
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("package %s: %s: %v", tag, out, e)
		}
	}
	path := filepath.Join(work, "Portable Kaiju"+ExeSuffix())
	build(path, oldTag)
	i, err := Locate(path)
	must(t, err)
	r, err := i.Prepare(false)
	must(t, err)
	r.Old.Tag = oldTag
	build(i.Candidate(r.ID), newTag)
	r.New.Tag = newTag
	r.New.Digest, err = Digest(i.Candidate(r.ID))
	must(t, err)
	original := r.Old
	t.Setenv("HOME", work)
	t.Setenv("USERPROFILE", work)
	for _, step := range []string{"upgrade", "restore"} {
		if step == "restore" {
			r, err = i.Prepare(true)
			must(t, err)
			r.Old.Tag = newTag
		}
		must(t, i.switchTo(r))
		// Exercise the editor side of the same pipe protocol as the helper.
		// Acknowledgment must come from the real picker after a frame swap.
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
		cmd := exec.CommandContext(ctx, path, TrialArg)
		cmd.Dir = work
		cmd.Stderr = os.Stderr
		in, e := cmd.StdinPipe()
		must(t, e)
		out, e := cmd.StdoutPipe()
		must(t, e)
		must(t, cmd.Start())
		if e = json.NewEncoder(in).Encode(r); e != nil {
			cancel()
			cmd.Wait()
			t.Fatal(e)
		}
		s := bufio.NewScanner(out)
		ready := false
		for s.Scan() {
			if s.Text() == r.ID {
				ready = true
				break
			}
			t.Log(s.Text())
		}
		// End the probe at the handoff. The helper process test covers commit
		// acknowledgment and re-launch. Do not leave a test desktop running.
		in.Close()
		for s.Scan() {
			t.Log(s.Text())
		}
		err = cmd.Wait()
		cancel()
		if !ready || err != nil {
			t.Fatalf("%s picker ready=%t, exit=%v", step, ready, err)
		}
		must(t, i.commit(r))
		must(t, check(path, r.New.Digest))
	}
	must(t, check(path, original.Digest))
}
