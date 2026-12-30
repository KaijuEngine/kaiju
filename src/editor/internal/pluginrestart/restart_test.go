package pluginrestart

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kaijuengine.com/editor/internal/updater"
)

func TestCleanupRetired(t *testing.T) {
	i := updater.Install{Dir: t.TempDir()}
	r := Request{ID: "plugin-ABCDEFGHIJKLMNOPQRSTUVWXYZ"}
	retired := filepath.Join(i.Dir, r.ID+".retired")
	keep := []string{r.backup(i), r.Candidate(i), filepath.Join(i.Dir, "unrelated.retired")}
	for _, name := range append(keep, retired) {
		if err := os.WriteFile(name, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	CleanupRetired(i)
	if _, err := os.Stat(retired); !os.IsNotExist(err) {
		t.Fatal("retired executable still present")
	}
	for _, name := range keep {
		if _, err := os.Stat(name); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReplace(t *testing.T) {
	for _, tc := range []string{"success", "crash", "recovery-failed", "changed-candidate", "changed-editor"} {
		t.Run(tc, func(t *testing.T) {
			dir := t.TempDir()
			i := updater.Install{Exe: filepath.Join(dir, "editor"), Dir: dir}
			r := Request{ID: "plugin-TEST", Project: dir, Workspace: "workspace"}
			write := func(path, data string) string {
				t.Helper()
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
				hash, err := updater.Digest(path)
				if err != nil {
					t.Fatal(err)
				}
				return hash
			}
			r.Old = write(i.Exe, "working")
			r.New = write(r.Candidate(i), "candidate")
			if tc == "changed-candidate" {
				write(r.Candidate(i), "modified")
			}
			if tc == "changed-editor" {
				write(i.Exe, "other")
			}
			var calls int
			err := replace(i, r, func(path string, got Request) error {
				calls++
				if path != i.Exe || got.ID != r.ID || got.Project != r.Project || got.Workspace != r.Workspace {
					t.Fatal(got)
				}
				if got.Failure != "" {
					if err := verify(path, r.Old); err != nil {
						t.Fatal(err)
					}
					if tc == "recovery-failed" {
						return errors.New("second failure")
					}
					return nil
				}
				if err := verify(path, r.New); err != nil {
					t.Fatal(err)
				}
				if tc != "success" {
					return errors.New("startup crash")
				}
				return nil
			})
			want, n := r.Old, 2
			switch tc {
			case "success":
				want, n = r.New, 1
			case "changed-candidate":
				n = 1
			case "changed-editor":
				if err == nil || calls != 0 {
					t.Fatal(err, calls)
				}
				if data, _ := os.ReadFile(i.Exe); string(data) != "other" {
					t.Fatal("overwrote newer installation")
				}
				return
			case "recovery-failed":
				if err == nil || !strings.Contains(err.Error(), "startup crash") || !strings.Contains(err.Error(), "second failure") {
					t.Fatal(err)
				}
			}
			if tc != "recovery-failed" && err != nil {
				t.Fatal(err)
			}
			if calls != n || verify(i.Exe, want) != nil {
				t.Fatalf("calls=%d, wrong final executable or count", calls)
			}
		})
	}
}
