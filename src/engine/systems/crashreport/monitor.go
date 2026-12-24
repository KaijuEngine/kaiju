//go:build !js

package crashreport

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"time"
)

const monitorArg = "--kaiju-crash-monitor"

type session struct {
	Config        Config
	App, Revision string
	Start         time.Time
}

// Enter before main, flags, game initialization and graphics bootstrap. Never
// run a crash monitor for the monitor itself.
func init() {
	if len(os.Args) == 2 && os.Args[1] == monitorArg {
		if s, r, ok := readSession(os.Stdin); ok {
			show(s.Config, r)
		}
		os.Exit(0)
	}
}

func launch(c Config, app string) (*os.File, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	rd, wr, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer rd.Close()
	cmd := exec.Command(exe, monitorArg)
	cmd.Stdin = rd
	hideConsole(cmd)
	if err := cmd.Start(); err != nil {
		wr.Close()
		return nil, err
	}
	go cmd.Wait()
	rev := Revision
	if rev == "" {
		if info, ok := debug.ReadBuildInfo(); ok {
			for _, s := range info.Settings {
				if s.Key == "vcs.revision" {
					rev = s.Value
				}
			}
		}
	}
	c.Version = clean(c.Version, 48)
	if err := json.NewEncoder(wr).Encode(session{c, clean(app, 80), rev, time.Now()}); err != nil {
		wr.Close()
		return nil, err
	}
	return wr, nil
}

type recorder struct {
	pipe           *os.File
	logs, hardware bool
}

var active atomic.Pointer[recorder]

// Start is called once for interactive desktop sessions. Keep the pipe
// open until process exit, including teardown and panics unwinding main.
func Start(c Config, app string) error {
	if c.Destination == "" || runtime.GOOS == "android" || active.Load() != nil {
		return nil
	}
	wr, err := launch(c, app)
	if err != nil {
		return err
	}
	if err := debug.SetCrashOutput(wr, debug.CrashOptions{}); err != nil {
		wr.Close()
		return err
	}
	active.Store(&recorder{wr, c.Logs, c.Hardware})
	Breadcrumb("Starting engine")
	return nil
}

// Preview opens a separate dialog with synthetic data. Opening a draft or
// sending the test report still requires a deliberate click in the dialog.
func Preview(c Config, app string) error {
	if c.Destination == "" {
		return fmt.Errorf("choose a crash reporting destination first")
	}
	c.Restart = false
	wr, err := launch(c, app)
	if err != nil {
		return err
	}
	defer wr.Close()
	_, err = io.WriteString(wr, "+Loading stage\n+Stage loaded\n!Test crash report\n")
	return err
}

// Breadcrumb records a short public activity label. Never supply free-form
// user input, paths, credentials, identifiers or arbitrary log messages.
func Breadcrumb(label string) {
	if a := active.Load(); a != nil {
		io.WriteString(a.pipe, "+"+clean(label, 96)+"\n")
	}
}

func GPU(name string) {
	if a := active.Load(); a != nil && a.hardware {
		io.WriteString(a.pipe, "="+clean(name, 96)+"\n")
	}
}

func LoggingEnabled() bool { a := active.Load(); return a != nil && a.logs }

// Failure signals an unrecoverable returned error, without exposing its text.
func Failure(reason string) {
	if a := active.Load(); a != nil {
		io.WriteString(a.pipe, "!"+clean(reason, 96)+"\n")
	}
}

// Each event is a single short write. The first line outside the event
// protocol starts the runtime traceback. Keep draining even after reaching
// the cap so the dying runtime can finish writing and exit.
func readSession(in io.Reader) (session, Report, bool) {
	br := bufio.NewReaderSize(in, 16<<10)
	var s session
	header, err := br.ReadSlice('\n')
	if err != nil || json.Unmarshal(header, &s) != nil || s.Config.Validate() != nil || s.Config.Destination == "" {
		return s, Report{}, false
	}
	r := newReport(s.App, s.Config, s.Revision)
	for {
		line, err := br.ReadSlice('\n')
		if len(line) == 0 {
			return s, Report{}, false
		}
		if err == nil && len(line) <= 128 {
			switch line[0] {
			case '+':
				if len(r.Breadcrumbs) == 32 {
					r.Breadcrumbs = r.Breadcrumbs[1:]
				}
				r.Breadcrumbs = append(r.Breadcrumbs, time.Now().UTC().Format("15:04:05 ")+strings.TrimSpace(string(line[1:])))
				continue
			case '=':
				if s.Config.Hardware {
					r.GPU = clean(string(line[1:]), 96)
				}
				continue
			}
		}
		var b strings.Builder
		b.Write(line)
		io.Copy(&b, io.LimitReader(br, 128<<10))
		io.Copy(io.Discard, br)
		r.Uptime = max(0, int64(time.Since(s.Start).Seconds()))
		r.diagnose(b.String())
		return s, r, true
	}
}

func saveReport(r Report) (string, error) {
	dir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "Kaiju-crash-*.json")
	if err != nil {
		return "", err
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	err = enc.Encode(r)
	closeErr := f.Close()
	if err != nil {
		return "", err
	}
	return f.Name(), closeErr
}

func restart() {
	exe, err := os.Executable()
	if err == nil {
		exec.Command(exe).Start()
	}
}
