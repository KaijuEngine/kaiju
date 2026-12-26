package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const oldTag = "26.12.26.1-nightly"
const newTag = "26.12.26.2-nightly"

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func fixture(t *testing.T) (Install, Request) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "My Kaiju 雪"+ExeSuffix())
	must(t, os.WriteFile(path, []byte("working"), 0700))
	path, err := filepath.EvalSymlinks(path)
	must(t, err)
	i, err := Locate(path)
	must(t, err)
	r, err := i.Prepare(false)
	must(t, err)
	r.Old.Tag = oldTag
	r.New.Tag = newTag
	must(t, os.WriteFile(i.Candidate(r.ID), []byte("new"), 0700))
	r.New.Digest, err = Digest(i.Candidate(r.ID))
	must(t, err)
	return i, r
}

func TestSwitchAndRollback(t *testing.T) {
	i, r := fixture(t)
	must(t, i.switchTo(r))
	must(t, i.commit(r))
	must(t, check(i.Exe, r.New.Digest))
	b, err := i.Previous()
	must(t, err)
	if b != r.Old {
		t.Fatal(b)
	}
	restore, err := i.Prepare(true)
	must(t, err)
	restore.Old.Tag = newTag
	must(t, i.switchTo(restore))
	must(t, i.commit(restore))
	must(t, check(i.Exe, r.Old.Digest))
	must(t, check(i.backup(r.New), r.New.Digest))
	if _, err = os.Stat(i.backup(r.Old)); !os.IsNotExist(err) {
		t.Fatal("stale backup")
	}
}

func TestInterruptedCommit(t *testing.T) {
	i, r := fixture(t)
	must(t, i.switchTo(r))
	must(t, i.commit(r))
	restore, err := i.Prepare(true)
	must(t, err)
	restore.Old.Tag = newTag
	must(t, i.switchTo(restore))
	// Stop halfway through commit, with the new pointer on disk.
	must(t, i.store("previous.json", restore.Old))
	must(t, i.Recover())
	must(t, check(i.Exe, r.New.Digest))
	again, err := i.Prepare(true)
	must(t, err)
	if again.New != r.Old {
		t.Fatal("lost rollback option after interruption")
	}
}

func TestInterruptedInstall(t *testing.T) {
	for _, phase := range []string{"staged", "switched", "missing", "unknown", "damaged", "tampered", "busy"} {
		t.Run(phase, func(t *testing.T) {
			i, r := fixture(t)
			switch phase {
			case "busy":
				lease, err := i.Session()
				must(t, err)
				defer lease.Close()
				if f, e := i.lock("running", false); e == nil {
					f.Close()
					t.Fatal("concurrent update")
				}
				writer, err := i.Writer()
				must(t, err)
				defer writer.Close()
				if f, e := i.Writer(); e == nil {
					f.Close()
					t.Fatal("concurrent writer")
				}
				return
			case "tampered":
				must(t, os.WriteFile(i.Candidate(r.ID), []byte("wrong"), 0700))
				if i.switchTo(r) == nil {
					t.Fatal("installed altered binary")
				}
				must(t, check(i.Exe, r.Old.Digest))
				return
			case "staged":
				must(t, i.store("pending.json", recoveryRecord{Version: Protocol, Request: r}))
			default:
				must(t, i.switchTo(r))
			}
			switch phase {
			case "missing":
				must(t, os.Remove(i.Exe))
			case "unknown", "damaged":
				path := i.Exe
				if phase == "damaged" {
					path = i.backup(r.Old)
				}
				must(t, os.WriteFile(path, []byte("different"), 0700))
				if i.Recover() == nil {
					t.Fatal("overwrote unrecognized file")
				}
				if b, _ := os.ReadFile(path); string(b) != "different" {
					t.Fatal("damaged unrelated file")
				}
				return
			}
			must(t, i.Recover())
			must(t, check(i.Exe, r.Old.Digest))
		})
	}
}

func TestWatch(t *testing.T) {
	if timeout != time.Minute {
		t.Fatal(timeout)
	}
	for _, scenario := range []string{"crash", "exit", "ready", "restore", "late", "repeat"} {
		t.Run(scenario, func(t *testing.T) {
			ready := make(chan bool, 1)
			done := make(chan error, 1)
			switch scenario {
			case "crash":
				done <- errors.New("panic")
			case "exit":
				done <- nil
			case "ready":
				ready <- true
			}
			count := 0
			err := watch(ready, done, time.Millisecond, func(ctx context.Context) bool {
				count++
				switch scenario {
				case "late":
					ready <- true
					return true
				case "repeat":
					if count == 1 {
						return false
					}
					ready <- true
					return false
				default:
					return true
				}
			})
			if success := scenario == "late" || scenario == "repeat" || scenario == "ready"; success != (err == nil) {
				t.Fatal(err)
			}
		})
	}
}

func TestSignedFeed(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	must(t, err)
	trusted := base64.StdEncoding.EncodeToString(pub)
	const binary = "test editor"
	name := map[string]string{"windows": "kaiju.exe", "darwin": "kaiju-macos", "linux": "kaiju-linux"}[runtime.GOOS]
	a := Asset{name, runtime.GOOS, runtime.GOARCH, fmt.Sprintf("%x", sha256.Sum256([]byte(binary))), int64(len(binary))}
	const tag = "26.12.26.10-nightly"
	for _, scenario := range []string{"ok", "wrongCPU", "signature", "truncated", "corrupt", "limited", "cancel", "unknownKey", "same"} {
		t.Run(scenario, func(t *testing.T) {
			item := a
			if scenario == "wrongCPU" {
				item.Arch = "different"
			}
			data, _ := json.Marshal(Manifest{Protocol, tag, "revision", []Asset{item}})
			sig := ed25519.Sign(key, data)
			if scenario == "signature" {
				sig[0] ^= 1
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/":
					if scenario == "limited" {
						w.WriteHeader(429)
						return
					}
					if r.URL.Query().Get("page") == "1" {
						json.NewEncoder(w).Encode(make([]listing, 30))
						return
					}
					fmt.Fprintf(w, `[{"tag_name":"27.01.01.1-nightly","draft":true},{"tag_name":"26.12.26.9-nightly","prerelease":true},{"tag_name":%q,"prerelease":true,"assets":[{"name":"nightly.json"},{"name":"nightly.sig"},{"name":%q}]}]`, tag, name)
				case "/download/" + tag + "/nightly.json":
					w.Write(data)
				case "/download/" + tag + "/nightly.sig":
					w.Write(sig)
				case "/download/" + tag + "/" + name:
					if scenario == "truncated" {
						fmt.Fprint(w, "test")
					} else if scenario == "corrupt" {
						fmt.Fprint(w, "test editoX")
					} else {
						fmt.Fprint(w, binary)
					}
				default:
					w.WriteHeader(404)
				}
			}))
			defer srv.Close()
			f := Feed{srv.Client(), srv.URL + "/", srv.URL, trusted}
			if scenario == "unknownKey" {
				f.trusted = ""
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if scenario == "cancel" {
				cancel()
			}
			current := oldTag
			if scenario == "same" {
				current = tag
			}
			r, err := f.Check(ctx, current)
			switch scenario {
			case "same":
				if r != nil || err != nil {
					t.Fatal(r, err)
				}
			case "wrongCPU":
				if !errors.Is(err, ErrNoTarget) {
					t.Fatal(r, err)
				}
			case "ok", "truncated", "corrupt":
				must(t, err)
				if r == nil || r.Tag != tag {
					t.Fatal(r)
				}
				path := filepath.Join(t.TempDir(), "download")
				err = f.Download(ctx, *r, path)
				if scenario == "ok" {
					must(t, err)
					must(t, check(path, a.SHA256))
				} else if _, e := os.Stat(path); err == nil || !os.IsNotExist(e) {
					t.Fatal("kept failed download")
				}
			default:
				if err == nil || r != nil {
					t.Fatal(r, err)
				}
			}
		})
	}
}

// Run the actual standalone helper against tiny, disposable editor processes.
// These fixtures have no renderer, configuration directory or network access.
func TestHelperProcess(t *testing.T) {
	i, r := fixture(t)
	goBuild := func(out, pkg string) {
		if err := os.Remove(out); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), "go", "build", "-o", out, pkg)
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%s: %v", b, e)
		}
	}
	goBuild(i.Helper(), "./cmd/kaiju-update")
	src := i.file("fixture.go")
	write := func(body string) {
		must(t, os.WriteFile(src, []byte("package main\nimport (\"os\"; \"encoding/json\"; \"fmt\"; \"bufio\")\nfunc main(){exe,_:=os.Executable();"+body+"}"), 0600))
	}
	const healthy = `if len(os.Args)==1{os.WriteFile(exe+".restored",[]byte("ok"),0600);return}
 var r struct{ID string}
 json.NewDecoder(os.Stdin).Decode(&r)
 fmt.Println(r.ID)
 if line,_:=bufio.NewReader(os.Stdin).ReadString('\n');line=="commit\n"{os.WriteFile(exe+".started",[]byte("ok"),0600)}`
	write(healthy)
	goBuild(i.Exe, src)
	var err error
	r.Old.Digest, err = Digest(i.Exe)
	must(t, err)
	for _, crash := range []bool{true, false} {
		marker := ".started"
		if crash {
			write("if len(os.Args)>1{panic(\"bad plugin\")};" + healthy)
			marker = ".restored"
		} else {
			write("fmt.Println(\"starting\");" + healthy)
		}
		goBuild(i.Candidate(r.ID), src)
		r.New.Digest, err = Digest(i.Candidate(r.ID))
		must(t, err)
		lease, err := i.Session()
		must(t, err)
		err = i.Start(r)
		lease.Close()
		must(t, err)
		deadline := time.Now().Add(25 * time.Second)
		for {
			if _, e := os.Stat(i.Exe + marker); e == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("helper timeout %s %s", marker, i.Failure())
			}
			time.Sleep(50 * time.Millisecond)
		}
		if crash {
			must(t, check(i.Exe, r.Old.Digest))
			if !strings.Contains(i.Failure(), "startup") {
				t.Fatal("no crash report")
			}
		} else {
			must(t, check(i.Exe, r.New.Digest))
		}
	}
}
