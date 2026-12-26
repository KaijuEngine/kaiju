package updater

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const TrialArg = "kaiju-update-trial"
const timeout = 60 * time.Second

// Start performs a two-way handshake before the old editor closes. The
// helper waits for the editor's session lease to be released by the OS.
func (i Install) Start(r Request) error {
	cmd := exec.Command(i.Helper(), "apply")
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer out.Close()
	cmd.Stderr = os.Stderr
	if err = cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	if err = json.NewEncoder(in).Encode(r); err != nil {
		return err
	}
	ch := make(chan string, 1)
	go func() { line, _ := bufio.NewReader(out).ReadString('\n'); ch <- strings.TrimSpace(line) }()
	select {
	case line := <-ch:
		if line != "ready" {
			return fmt.Errorf("updater could not start: %s", line)
		}
		_, err = io.WriteString(in, "apply\n")
		return err
	case <-time.After(30 * time.Second):
		cmd.Process.Kill()
		return errors.New("updater did not respond")
	}
}

func (i Install) exclusive() (*os.File, error) {
	var err error
	for range 150 {
		var f *os.File
		f, err = i.lock("running", false)
		if err == nil {
			return f, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil, err
}

// RunHelper is only called from the standalone updater. Derive the target
// from the helper location, never from downloaded data or CLI path arguments.
func RunHelper(apply bool) error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if !strings.HasSuffix(dir, suffix) {
		return errors.New("run Recover from its original updater directory")
	}
	i := Install{strings.TrimSuffix(dir, suffix), dir}
	if filepath.Clean(i.Helper()) != path {
		return errors.New("unexpected helper location")
	}
	writer, err := i.Writer()
	if err != nil {
		return err
	}
	defer writer.Close()
	var r Request
	if apply {
		input := bufio.NewReader(os.Stdin)
		line, err := input.ReadBytes('\n')
		if err != nil {
			return err
		}
		if err = json.Unmarshal(line, &r); err != nil {
			return err
		}
		if err = i.validate(r); err != nil {
			return err
		}
		if _, err = os.Lstat(i.file("pending.json")); !os.IsNotExist(err) {
			return errors.New("interrupted update needs recovery")
		}
		fmt.Println("ready")
		// The editor closes the handshake pipe on exit. Later diagnostics
		// must not write to it and terminate recovery with SIGPIPE.
		os.Stdout = os.Stderr
		if line, _ := input.ReadString('\n'); line != "apply\n" {
			return nil
		}
	}
	lease, err := i.exclusive()
	if err != nil {
		return err
	}
	defer lease.Close()
	if !apply {
		if err = i.Recover(); err != nil {
			return err
		}
	} else {
		err = i.switchTo(r)
		if err == nil {
			err = i.trial(r, lease)
			if err == nil {
				return nil
			}
		}
		failure := err
		if _, e := os.Stat(i.file("pending.json")); e == nil {
			if e = i.Recover(); e != nil {
				return fmt.Errorf("%v. Recovery failed: %w. Keep the backup in %s", err, e, i.Dir)
			}
		}
		if e := check(i.Exe, r.Old.Digest); e != nil {
			return fmt.Errorf("%v. Check backup in %s: %w", err, i.Dir, e)
		}
		// The picker displays the failure without blocking rollback on a dialog.
		_ = i.store("failure.json", failure.Error())
	}
	lease.Close()
	writer.Close()
	return exec.Command(i.Exe).Start()
}

func (i Install) Failure() string {
	var reason string
	if readJSON(i.file("failure.json"), &reason) == nil {
		os.Remove(i.file("failure.json"))
	}
	return reason
}

// The child owns a private input pipe. It cannot resume a project until
// the helper has committed, released its lock and sent the final response.
func (i Install) trial(r Request, lease *os.File) error {
	cmd := exec.Command(i.Exe, TrialArg)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer in.Close()
	out, write, err := os.Pipe()
	if err != nil {
		return err
	}
	defer out.Close()
	defer write.Close()
	cmd.Stdout = write
	if err = cmd.Start(); err != nil {
		return err
	}
	write.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ready := make(chan bool, 1)
	go func() {
		s := bufio.NewScanner(out)
		for s.Scan() {
			if s.Text() == r.ID {
				ready <- true
				return
			}
		}
	}()
	if err = json.NewEncoder(in).Encode(r); err == nil {
		err = watch(ready, done, timeout, ask)
	}
	if err == nil {
		err = i.commit(r)
	}
	if err != nil {
		if cmd.Process.Kill() == nil {
			<-done
		}
		return err
	}
	lease.Close()
	_, err = io.WriteString(in, "commit\n")
	// Once committed, a project failure must not undo the editor update.
	if err != nil {
		_ = i.store("failure.json", "The editor exited after confirming startup.")
	}
	return nil
}

func watch(ready <-chan bool, done <-chan error, delay time.Duration, prompt func(context.Context) bool) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var restore chan bool
	for {
		select {
		case <-ready:
			return nil
		case err := <-done:
			if err != nil {
				return fmt.Errorf("editor startup failed: %w", err)
			}
			return errors.New("editor exited before startup completed")
		case <-timer.C:
			restore = make(chan bool, 1)
			go func(answer chan bool) { answer <- prompt(ctx) }(restore)
		case yes := <-restore:
			select {
			case <-ready:
				return nil
			default:
			}
			if yes {
				return errors.New("startup timed out; restore requested")
			}
			restore = nil
			timer.Reset(delay)
		}
	}
}

func ask(ctx context.Context) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	cmd := exec.CommandContext(ctx, exe, "prompt")
	// A closed or failed dialog must never approve a restore.
	if runtime.GOOS != "windows" {
		cmd.Stderr = os.Stderr
	}
	return cmd.Run() == nil
}

func Trial() bool { return len(os.Args) == 2 && os.Args[1] == TrialArg }

func ReadTrial() (Request, error) {
	var r Request
	if err := json.NewDecoder(os.Stdin).Decode(&r); err != nil {
		return r, err
	}
	if !r.valid() || r.New.Tag != Tag {
		return r, errors.New("unexpected trial build")
	}
	return r, nil
}

func (r Request) Ready(out io.Writer) bool {
	fmt.Fprintln(out, "\n"+r.ID)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	return line == "commit\n"
}
