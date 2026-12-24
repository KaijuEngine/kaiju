//go:build !js

package crashreport

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

func TestTargets(t *testing.T) {
	for _, tc := range []struct {
		mode, target string
		valid        bool
	}{
		{"", "", true}, {GitHub, "Org/game-1.0", true}, {GitHub, "evil/..", false}, {GitHub, "org/repo?x=1", false}, {GitHub, "a/b/issues", false},
		{HTTPS, "http://localhost:9000", false}, {HTTPS, "https://example.org/crashes", true}, {HTTPS, "https://user:pass@host/", false}, {HTTPS, "https://example.org?secret=1", false}, {HTTPS, "https:///oops", false}, {"smtp", "", false},
	} {
		if (Config{Destination: tc.mode, Target: tc.target}.Validate() == nil) != tc.valid {
			t.Errorf("%+v", tc)
		}
	}
}

func TestMonitorPipe(t *testing.T) {
	if mode := os.Getenv("KAIJU_TEST_CRASH_CHILD"); mode != "" {
		if err := debug.SetCrashOutput(os.Stdout, debug.CrashOptions{}); err != nil {
			panic(err)
		}
		active.Store(&recorder{pipe: os.Stdout})
		for i := range 40 {
			Breadcrumb(fmt.Sprintf("Action %d", i))
		}
		GPU("excluded")
		switch mode {
		case "normal":
			os.Exit(0)
		case "startup":
			Failure("Engine startup failed")
			os.Exit(1)
		case "main":
			panic("private data C:/Users/developer/secrets")
		case "worker":
			go func() { a := []int{}; _ = a[2] }()
			select {}
		}
	}
	for mode, reason := range map[string]string{"normal": "", "startup": "Engine startup failed", "main": "Unhandled panic", "worker": "index out of range"} {
		t.Run(mode, func(t *testing.T) {
			cmd := exec.Command(os.Args[0], "-test.run=^TestMonitorPipe$")
			cmd.Env = append(os.Environ(), "KAIJU_TEST_CRASH_CHILD="+mode, "GOTRACEBACK=single")
			var b bytes.Buffer
			json.NewEncoder(&b).Encode(session{Config{Destination: GitHub, Target: "example/game"}, "Test", "rev", time.Now()})
			cmd.Stdout = &b
			if err := cmd.Run(); (err == nil) != (mode == "normal") {
				t.Fatalf("unexpected exit: %v", err)
			}
			_, r, ok := readSession(&b)
			if ok != (reason != "") || r.Error != reason {
				t.Fatalf("unexpected report: %+v", r)
			}
			if !ok {
				return
			}
			if len(r.Breadcrumbs) != 32 || !strings.HasSuffix(r.Breadcrumbs[0], "Action 8") || !strings.HasSuffix(r.Breadcrumbs[31], "Action 39") {
				t.Fatal(r.Breadcrumbs)
			}
			if mode != "startup" && !strings.Contains(strings.Join(r.Stack, " "), "report_test.go:") {
				t.Fatalf("no source frame: %+v", r)
			}
			data, _ := json.Marshal(r)
			for _, s := range []string{"excluded", "private", "developer", "Users", "+0x"} {
				if strings.Contains(string(data), s) {
					t.Errorf("exposed %s in %s", s, data)
				}
			}
		})
	}
}

func TestDraft(t *testing.T) {
	c := Config{Destination: GitHub, Target: "KaijuEngine/kaiju"}
	r := newReport("Test & Game", c, "rev")
	r.diagnose("panic: secret\n\ngoroutine 1 [running]:\napp(secret)\n\tC:\\Users\\user\\app.go:42 +0x20\n")
	for i := range 32 {
		r.Breadcrumbs = append(r.Breadcrumbs, fmt.Sprintf("%d %s", i, strings.Repeat("x", 80)))
	}
	r.Comment = "hi #1 &title=oops % + ?"
	d, err := prepare(c, r)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(d.issueURL)
	if err != nil || len(d.issueURL) > 2000 || u.Host != "github.com" || u.Path != "/KaijuEngine/kaiju/issues/new" {
		t.Fatal(d.issueURL)
	}
	q := u.Query()
	if len(q) != 2 || d.preview != q.Get("title")+"\n\n"+q.Get("body") || !strings.Contains(d.preview, r.Comment) || !strings.Contains(d.preview, "31 xxx") || !strings.Contains(d.preview, "app.go:42") || strings.Contains(d.preview, "user") {
		t.Fatal(d.preview)
	}
	r2 := Report{}
	r2.diagnose("panic: other\n\t/another/app.go:42 +0x10")
	if r2.Fingerprint != r.Fingerprint {
		t.Fatal("paths or values affected fingerprint")
	}
}

func TestHTTPSConsentAndRedirect(t *testing.T) {
	var received []byte
	count := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		count++
		if req.Method != "POST" || req.Header.Get("Content-Type") != "application/json" {
			t.Error("wrong request")
		}
		received, _ = io.ReadAll(req.Body)
		if req.URL.Path == "/redirect" {
			http.Redirect(w, req, "/elsewhere", 307)
		}
	}))
	defer server.Close()
	previous := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	defer func() { http.DefaultTransport = previous }()
	c := Config{Destination: HTTPS, Target: server.URL}
	r := newReport("Test", c, "abc")
	d, err := prepare(c, r)
	if err != nil || count != 0 {
		t.Fatalf("preview side effect: %v", err)
	}
	if err := deliver(c, d); err != nil {
		t.Fatal(err)
	}
	if count != 1 || string(received) != d.preview {
		t.Error("unexpected payload")
	}
	c.Target += "/redirect"
	if err := deliver(c, d); err == nil || count != 2 {
		t.Error("accepted redirect")
	}
}
