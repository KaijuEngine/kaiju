package updater

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const suffix = ".kaiju-update"

type Install struct{ Exe, Dir string }

func Locate(exe string) (Install, error) {
	exe, err := filepath.Abs(exe)
	if err != nil {
		return Install{}, err
	}
	if real, e := filepath.EvalSymlinks(exe); e != nil || real != exe && !(runtime.GOOS == "windows" && strings.EqualFold(real, exe)) {
		return Install{}, errors.New("use a regular, writable portable editor executable")
	}
	i := Install{exe, exe + suffix}
	if err = os.Mkdir(i.Dir, 0700); err != nil && !os.IsExist(err) {
		return i, err
	}
	st, err := os.Lstat(i.Dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 || runtime.GOOS != "windows" && st.Mode().Perm()&0022 != 0 {
		return i, errors.New("unsafe updater directory")
	}
	return i, nil
}

func Current() (Install, error) {
	path, err := os.Executable()
	if err != nil {
		return Install{}, err
	}
	return Locate(path)
}

func (i Install) file(name string) string { return filepath.Join(i.Dir, name) }
func (i Install) Helper() string          { return i.file("Recover" + ExeSuffix()) }
func ExeSuffix() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

func (i Install) lock(name string, shared bool) (*os.File, error) {
	path := i.file(name)
	if st, err := os.Lstat(path); err == nil && !st.Mode().IsRegular() {
		return nil, errors.New("invalid lock file")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = lockFile(f, shared); err != nil {
		f.Close()
		return nil, fmt.Errorf("close other Kaiju instances and retry: %w", err)
	}
	return f, nil
}

// Hold the shared lease until process exit, including editor teardown.
func (i Install) Session() (*os.File, error) { return i.lock("running", true) }
func (i Install) Writer() (*os.File, error)  { return i.lock("writer", false) }

// Check for other running copies before prompting the user to close.
// The helper repeats the exclusive check after process teardown.
func (i Install) CheckSessions(lease **os.File) error {
	if *lease == nil {
		return errors.New("missing editor session lock")
	}
	if err := (*lease).Close(); err != nil {
		return err
	}
	test, err := i.lock("running", false)
	if err == nil {
		test.Close()
	}
	var reacquire error
	*lease, reacquire = i.Session()
	return errors.Join(err, reacquire)
}

func (i Install) checkSpace(r Request) error {
	st, err := os.Stat(i.Exe)
	if err != nil {
		return err
	}
	// Reserve another full copy for recovery, even on an almost full disk.
	required := 2*st.Size() + 1<<20
	if r.Rollback {
		previous, err := os.Stat(i.backup(r.New))
		if err != nil {
			return err
		}
		required += previous.Size()
	}
	n, err := available(i.Dir)
	if err != nil {
		return err
	}
	if n < uint64(required) {
		return errors.New("insufficient space for the editor backup and recovery")
	}
	return nil
}

type Build struct{ Tag, Digest string }
type Request struct {
	ID       string
	Old, New Build
	Rollback bool
	Plugins  []string
	Project  string `json:",omitempty"`
}

// Until pending.json is removed, recovery owns both the installed file
// and the previous-version pointer, even if commit already wrote the latter.
type recoveryRecord struct {
	Version int
	Request
	Prior *Build
}

func (i Install) backup(b Build) string      { return i.file(b.Digest + ".backup") }
func (i Install) Candidate(id string) string { return i.file("stage-" + id + ExeSuffix()) }

func readJSON(path string, dst any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}
func (i Install) Previous() (Build, error) {
	var b Build
	if err := readJSON(i.file("previous.json"), &b); err != nil {
		return b, err
	}
	if !validDigest(b.Digest) || number(b.Tag) == 0 {
		return Build{}, errors.New("invalid previous editor record")
	}
	return b, nil
}

func atomicFile(dir, path string, mode os.FileMode, write func(*os.File) error) error {
	f, err := os.CreateTemp(dir, "write-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = write(f)
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	syncDir(dir)
	return nil
}

func (i Install) store(name string, v any) error {
	return atomicFile(i.Dir, i.file(name), 0600, func(f *os.File) error { return json.NewEncoder(f).Encode(v) })
}
func (i Install) WriteHelper(data []byte) error {
	return atomicFile(i.Dir, i.Helper(), 0700, func(f *os.File) error { _, err := f.Write(data); return err })
}
func check(path, digest string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() || !validDigest(digest) {
		return errors.New("invalid executable or digest")
	}
	sum, err := Digest(path)
	if err != nil {
		return err
	}
	if sum != digest {
		return fmt.Errorf("contents changed: %s", path)
	}
	return nil
}
func (i Install) clone(src, dst string, mode os.FileMode) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	return atomicFile(i.Dir, dst, mode, func(out *os.File) error { _, err := io.Copy(out, f); return err })
}
func (i Install) Prepare(rollback bool) (Request, error) {
	r := Request{ID: rand.Text(), Rollback: rollback, Old: Build{Tag: Tag}}
	if _, err := os.Lstat(i.file("pending.json")); !os.IsNotExist(err) {
		return r, fmt.Errorf("finish interrupted recovery using %s", i.Helper())
	}
	var err error
	r.Old.Digest, err = Digest(i.Exe)
	if err == nil && rollback {
		r.New, err = i.Previous()
		if err == nil {
			err = check(i.backup(r.New), r.New.Digest)
		}
	}
	return r, err
}

func (r Request) valid() bool {
	return len(r.ID) >= 16 && len(r.ID) <= 64 &&
		strings.Trim(r.ID, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") == "" &&
		validDigest(r.Old.Digest) && validDigest(r.New.Digest) && r.Old.Digest != r.New.Digest &&
		number(r.Old.Tag) > 0 && number(r.New.Tag) > 0 && (r.Rollback || number(r.New.Tag) > number(r.Old.Tag))
}

func (i Install) validate(r Request) error {
	if !r.valid() {
		return errors.New("invalid update request")
	}
	if err := check(i.Exe, r.Old.Digest); err != nil {
		return err
	}
	if err := i.checkSpace(r); err != nil {
		return err
	}
	if r.Rollback {
		b, err := i.Previous()
		if err != nil || b != r.New {
			return errors.New("previous version changed")
		}
		return check(i.backup(b), b.Digest)
	}
	return check(i.Candidate(r.ID), r.New.Digest)
}

func (i Install) switchTo(r Request) error {
	if err := i.validate(r); err != nil {
		return err
	}
	st, err := os.Stat(i.Exe)
	if err != nil {
		return err
	}
	stage := i.Candidate(r.ID)
	mode := st.Mode().Perm()
	if r.Rollback {
		if err = i.clone(i.backup(r.New), stage, mode); err != nil {
			return err
		}
	}
	if err = os.Chmod(stage, mode); err != nil {
		return err
	}
	if err = i.clone(i.Exe, i.backup(r.Old), mode); err != nil {
		return err
	}
	if err = check(i.backup(r.Old), r.Old.Digest); err != nil {
		return err
	}
	// No project paths are persisted in the recovery record.
	r.Project = ""
	record := recoveryRecord{Version: Protocol, Request: r}
	if prior, e := i.Previous(); e == nil {
		record.Prior = &prior
	} else if !os.IsNotExist(e) {
		return e
	}
	if err = i.store("pending.json", record); err != nil {
		return err
	}
	if err = i.replace(stage, r.ID); err != nil {
		return err
	}
	return check(i.Exe, r.New.Digest)
}

func (i Install) replace(stage, id string) error {
	var err error
	for attempt := 0; attempt < 40; attempt++ {
		err = replaceFile(stage, i.Exe, i.file(id+".displaced"))
		if err == nil {
			syncDir(filepath.Dir(i.Exe))
			os.Remove(i.file(id + ".displaced"))
			return nil
		}
		if !busy(err) {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	return err
}

func (i Install) commit(r Request) error {
	prior, e := i.Previous()
	if err := i.store("previous.json", r.Old); err != nil {
		return err
	}
	if err := os.Remove(i.file("pending.json")); err != nil {
		return err
	}
	syncDir(i.Dir)
	if e == nil && prior.Digest != r.Old.Digest {
		os.Remove(i.backup(prior))
	}
	return nil
}

// Recover is idempotent across a crash on either side of the replacement.
// Refuse to overwrite a different executable that appeared in the meantime.
func (i Install) Recover() error {
	var r recoveryRecord
	if err := readJSON(i.file("pending.json"), &r); err != nil {
		return err
	}
	if r.Version != Protocol || !r.valid() || r.Prior != nil && (!validDigest(r.Prior.Digest) || number(r.Prior.Tag) == 0) {
		return errors.New("invalid recovery record")
	}
	got, err := Digest(i.Exe)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if got != r.Old.Digest {
		if got != "" && got != r.New.Digest {
			return errors.New("unrecognized installed file; preserving both copies")
		}
		src := i.backup(r.Old)
		if err = check(src, r.Old.Digest); err != nil {
			return err
		}
		st, err := os.Stat(src)
		if err != nil {
			return err
		}
		tmp := i.Candidate(r.ID)
		if err = i.clone(src, tmp, st.Mode().Perm()); err != nil {
			return err
		}
		if got == "" {
			err = os.Rename(tmp, i.Exe)
		} else {
			err = i.replace(tmp, r.ID)
		}
		if err != nil {
			return err
		}
		if err = check(i.Exe, r.Old.Digest); err != nil {
			return err
		}
	}
	if r.Prior != nil {
		if err = i.store("previous.json", r.Prior); err != nil {
			return err
		}
	} else if err = os.Remove(i.file("previous.json")); err != nil && !os.IsNotExist(err) {
		return err
	}
	os.Remove(i.Candidate(r.ID))
	if err = os.Remove(i.file("pending.json")); err != nil {
		return err
	}
	syncDir(i.Dir)
	if r.Prior == nil || r.Prior.Digest != r.Old.Digest {
		os.Remove(i.backup(r.Old))
	}
	return nil
}
