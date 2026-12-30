// Package pluginrestart supervises one replacement of a running editor.
// The current editor runs a short-lived copy of itself in CLI mode. A private
// pipe carries the job across both process boundaries, never the MCP key.
package pluginrestart

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"kaijuengine.com/editor/internal/updater"
)

const InstallArg = "kaiju-plugin-install"
const TrialArg = "kaiju-plugin-restart"

var validID = regexp.MustCompile(`^plugin-[A-Z2-7]{26}$`)

type Request struct {
	ID, Project, Workspace string
	Modules                []string
	Old, New               string
	Failure                string // set only when relaunching the old editor
}

func read(in io.Reader) (Request, error) {
	var r Request
	err := json.NewDecoder(io.LimitReader(in, 1<<20)).Decode(&r)
	if err == nil && (!validID.MatchString(r.ID) || !filepath.IsAbs(r.Project) || r.Workspace == "" || r.Old == "" || r.New == "") {
		err = errors.New("invalid plugin restart request")
	}
	return r, err
}

func (r Request) Candidate(i updater.Install) string {
	return filepath.Join(i.Dir, r.ID+"-next"+updater.ExeSuffix())
}
func (r Request) backup(i updater.Install) string {
	return filepath.Join(i.Dir, r.ID+"-previous"+updater.ExeSuffix())
}

func verify(path, digest string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("not a regular editor executable: %s", path)
	}
	got, err := updater.Digest(path)
	if err != nil {
		return err
	}
	if got != digest {
		return fmt.Errorf("editor executable changed: %s", path)
	}
	return nil
}

// Prepare starts the helper while the editor can still report an error.
// Closing the pipe without sending apply cancels the handoff.
func Prepare(i updater.Install, r Request) (io.WriteCloser, error) {
	cmd := exec.Command(i.Exe, InstallArg)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		out.Close()
		in.Close()
		return nil, err
	}
	go cmd.Wait()
	ready := make(chan error, 1)
	go func() {
		if err := json.NewEncoder(in).Encode(r); err != nil {
			ready <- err
			return
		}
		s := bufio.NewScanner(out)
		for s.Scan() {
			if s.Text() == r.ID {
				ready <- nil
				return
			}
		}
		ready <- errors.New("plugin installer did not confirm the candidate")
	}()
	select {
	case err = <-ready:
	case <-time.After(30 * time.Second):
		err = errors.New("plugin installer did not respond")
		cmd.Process.Kill()
	}
	if err != nil {
		in.Close()
		return nil, err
	}
	return in, nil
}

// Retain the write handle until OS process teardown, after the project
// lock, HTTP server and renderer have all shut down.
var exitPipe io.WriteCloser

func Arm(pipe io.WriteCloser) error {
	if _, err := io.WriteString(pipe, "apply\n"); err != nil {
		return err
	}
	exitPipe = pipe
	return nil
}

func Install() error {
	i, err := updater.Current()
	if err != nil {
		return err
	}
	in := bufio.NewReader(os.Stdin)
	line, err := in.ReadBytes('\n')
	if err != nil {
		return err
	}
	r, err := read(bytes.NewReader(line))
	if err != nil {
		return err
	}
	if err = verify(i.Exe, r.Old); err != nil {
		return err
	}
	if err = verify(r.Candidate(i), r.New); err != nil {
		return err
	}
	if _, err = os.Lstat(r.backup(i)); !os.IsNotExist(err) {
		return errors.New("plugin backup path already exists")
	}
	fmt.Println(r.ID)
	if line, err := in.ReadString('\n'); err != nil || line != "apply\n" {
		return nil
	}
	if _, err = in.ReadByte(); err != io.EOF {
		return errors.New("expected editor shutdown")
	}
	// The OS may release the writer lease just after the pipe handle.
	var lease *os.File
	for range 40 {
		lease, err = i.Writer()
		if err == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err == nil {
		defer lease.Close()
		err = replace(i, r, launch)
	}
	if err != nil {
		_ = os.WriteFile(filepath.Join(i.Dir, r.ID+"-failure.txt"), []byte(err.Error()), 0600)
	}
	return err
}

// Rename the mapped image instead of truncating it. An attached stdio
// proxy may still be executing that image after the editor exits.
func replace(i updater.Install, r Request, start func(string, Request) error) error {
	old, next := r.backup(i), r.Candidate(i)
	if err := verify(i.Exe, r.Old); err != nil {
		return err
	}
	if err := verify(next, r.New); err != nil {
		return recoverEditor(i, r, start, err)
	}
	if err := os.Rename(i.Exe, old); err != nil {
		return recoverEditor(i, r, start, err)
	}
	err := os.Rename(next, i.Exe)
	if err == nil {
		err = start(i.Exe, r)
		if err == nil {
			// Windows can keep an image mapped until the helper and
			// proxy exit. Mark only confirmed backups for later cleanup.
			if os.Remove(old) != nil {
				_ = os.Rename(old, filepath.Join(i.Dir, r.ID+".retired"))
			}
			return nil
		}
		if e := os.Rename(i.Exe, next); e != nil {
			return fmt.Errorf("%w; cannot move failed build: %v, backup at %s", err, e, old)
		}
	}
	if e := os.Rename(old, i.Exe); e != nil {
		return fmt.Errorf("%w; cannot restore %s: %v", err, old, e)
	}
	return recoverEditor(i, r, start, err)
}

func CleanupRetired(i updater.Install) {
	entries, _ := os.ReadDir(i.Dir)
	for _, entry := range entries {
		if id, ok := strings.CutSuffix(entry.Name(), ".retired"); ok && validID.MatchString(id) && entry.Type().IsRegular() {
			_ = os.Remove(filepath.Join(i.Dir, entry.Name()))
		}
	}
}

func recoverEditor(i updater.Install, r Request, start func(string, Request) error, err error) error {
	r.Failure = err.Error()
	if e := verify(i.Exe, r.Old); e != nil {
		return errors.Join(err, e)
	}
	if e := start(i.Exe, r); e != nil {
		return fmt.Errorf("%w; recovery failed: %v", err, e)
	}
	_ = os.Remove(r.Candidate(i))
	return nil
}

// An exit before acknowledgement is a startup failure. A slow project
// is not: the client can stop waiting without killing the live editor.
func launch(exe string, r Request) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, TrialArg)
	cmd.Stdin = bytes.NewReader(data)
	cmd.Stderr = os.Stderr
	out, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer out.Close()
	cmd.Stdout = w
	err = cmd.Start()
	w.Close()
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ready := make(chan struct{})
	go func() {
		s := bufio.NewScanner(out)
		for s.Scan() {
			if s.Text() == r.ID {
				close(ready)
				return
			}
		}
	}()
	select {
	case <-ready:
		return nil
	case err := <-done:
		if err != nil {
			return fmt.Errorf("editor startup failed: %w", err)
		}
		return errors.New("editor exited before startup completed")
	}
}

// ReadTrial runs before renderer initialization. Keep application logs
// off the acknowledgement pipe.
func ReadTrial() (Request, error) {
	r, err := read(os.Stdin)
	if err != nil {
		return r, err
	}
	exe, err := os.Executable()
	if err != nil {
		return r, err
	}
	digest := r.New
	if r.Failure != "" {
		digest = r.Old
	}
	return r, verify(exe, digest)
}
