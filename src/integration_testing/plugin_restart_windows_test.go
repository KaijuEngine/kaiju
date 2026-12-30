//go:build editor && debug

package integration_testing

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"
	"kaijuengine.com/automation/mcp"
)

// This needs a desktop GPU and a Go toolchain. Always build a disposable
// installation: both the editor and its stdio bridge map the same image.
func TestMCPPluginRestart(t *testing.T) {
	if os.Getenv("KAIJU_TEST_PLUGIN_REBUILD") != "1" {
		t.Skip("set KAIJU_TEST_PLUGIN_REBUILD=1 to exercise executable replacement")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Minute)
	defer cancel()
	src, err := filepath.Abs("..")
	check(err)
	root := t.TempDir()
	exe, project := filepath.Join(root, "kaiju.exe"), filepath.Join(root, "Project")
	cfg := filepath.Join(root, "Local", "KaijuEngine", "Editor")
	plugin := filepath.Join(cfg, "plugins", "probe")
	check(os.MkdirAll(plugin, 0700))
	key := rand.Text()
	addr, err := net.Listen("tcp", "127.0.0.1:0")
	check(err)
	port := addr.Addr().(*net.TCPAddr).Port
	addr.Close()
	command := func(program string, args ...string) *exec.Cmd {
		c := exec.CommandContext(ctx, program, args...)
		c.Dir = src
		c.Env = append(os.Environ(), "APPDATA="+filepath.Join(root, "Roaming"), "LOCALAPPDATA="+filepath.Join(root, "Local"), "KAIJU_MCP_TOKEN="+key, "CGO_ENABLED=0")
		c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		return c
	}
	for _, c := range []*exec.Cmd{
		command("go", "build", "-tags=debug,editor,filedrop,rawsrc", "-o", exe, "."),
		command(exe, "-newproject="+project, "-enginemode=custom", "-enginepath="+src),
	} {
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	settings := fmt.Sprintf(`{"ShowFirstTimePopups":false,"MCP":{"Enabled":true,"AllowSave":true,"AllowBuild":true,"AllowLaunch":true,"AllowPluginRebuild":true,"Port":%d,"APIKey":%q}}`, port, key)
	check(os.WriteFile(filepath.Join(cfg, "settings.json"), []byte(settings), 0600))

	// Include all replacement children in cleanup, even on assertion failure.
	group, err := windows.CreateJobObject(nil, nil)
	check(err)
	defer windows.CloseHandle(group)
	log, err := os.Create(filepath.Join(root, "editor.log"))
	check(err)
	defer log.Close()
	editor := command(exe, "-openproject="+project)
	editor.Stdout, editor.Stderr = log, log
	check(editor.Start())
	defer editor.Wait()
	defer editor.Process.Kill()
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(editor.Process.Pid))
	check(err)
	defer windows.CloseHandle(proc)
	check(windows.AssignProcessToJobObject(group, proc))
	defer windows.TerminateJobObject(group, 0)
	http := mcp.Client(fmt.Sprintf("http://127.0.0.1:%d/mcp", port), key)
	for {
		res, err := http(ctx, "inspect", json.RawMessage(`{"query":"session"}`))
		if err == nil && res.Data.(map[string]any)["workspace"] == "stage" {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("editor not ready", err)
		}
		time.Sleep(250 * time.Millisecond)
	}
	proxy := command(exe, "mcp", "--attach", "--port", strconv.Itoa(port))
	in, err := proxy.StdinPipe()
	check(err)
	out, err := proxy.StdoutPipe()
	check(err)
	check(proxy.Start())
	defer proxy.Wait()
	defer in.Close()
	dec := json.NewDecoder(out)
	request := func(tool, args string) map[string]any {
		t.Helper()
		_, err := fmt.Fprintf(in, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s,"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":{}}}}`+"\n", tool, args)
		check(err)
		var reply struct {
			Result struct {
				StructuredContent map[string]any
				Content           any
				IsError           bool
			}
			Error any
		}
		check(dec.Decode(&reply))
		if reply.Error != nil || reply.Result.IsError {
			t.Fatalf("proxy failure: %+v", reply)
		}
		return reply.Result.StructuredContent
	}
	check(os.WriteFile(filepath.Join(plugin, "plugin.json"), []byte(`{"Name":"Probe","PackageName":"probe","Enabled":true}`), 0600))
	check(os.WriteFile(filepath.Join(plugin, "go.mod"), []byte("module example.com/probe\n\ngo 1.27.0\n\nrequire kaijuengine.com v0.0.0\n"), 0600))
	for _, crash := range []bool{false, true} {
		source := pluginRestartSource
		workspace := "stage"
		if crash {
			workspace = "probe-v1"
			request("execute", `{"script":"actions.run('editor.openWorkspace',{workspace='probe-v1'})"}`)
			source = strings.Replace(source, "/* launch */", `panic("intentional plugin startup crash")`, 1)
		}
		check(os.WriteFile(filepath.Join(plugin, "plugin.go"), []byte(source), 0600))
		plan := request("execute", `{"script":"return actions.can_run('editor.rebuildPlugins',{})"}`)["value"].(map[string]any)
		if plan["ok"] != true || plan["data"].(map[string]any)["workspace"] != workspace {
			t.Fatal(plan)
		}
		res := request("execute", `{"script":"actions.run('editor.rebuildPlugins',{})"}`)
		id := res["action"].(map[string]any)["data"].(map[string]any)["jobId"]
		t.Log("rebuild", id, "crash", crash)
		for {
			status := request("inspect", fmt.Sprintf(`{"query":"actions.status","params":{"id":%q}}`, id))["result"].(map[string]any)
			if status["id"] != id {
				t.Fatal(status)
			}
			if status["state"] == "succeeded" || status["state"] == "failed" {
				if crash && (status["state"] != "failed" || status["recovery"] != "succeeded") || !crash && status["state"] != "succeeded" {
					t.Fatal(status)
				}
				t.Log(status)
				break
			}
			time.Sleep(250 * time.Millisecond)
		}
		state := request("inspect", `{"query":"editor.state"}`)["result"].(map[string]any)
		if state["workspace"] != workspace || !slices.Contains(state["workspaces"].([]any), any("probe-v1")) {
			t.Fatal("wrong workspace after restart")
		}
		direct, err := http(ctx, "inspect", json.RawMessage(`{"query":"session"}`))
		check(err)
		if direct.Data.(map[string]any)["project"].(map[string]any)["root"] != project {
			t.Fatal("wrong project")
		}
	}
}

const pluginRestartSource = `package probe

import (
 "kaijuengine.com/editor"
 "kaijuengine.com/editor/editor_plugin"
 w "kaijuengine.com/editor/editor_workspace"
 c "kaijuengine.com/editor/editor_workspace/common_workspace"
 r "kaijuengine.com/editor/editor_workspace_registry"
)
type Plugin struct{}
func init(){editor.RegisterPlugin("example.com/probe",&Plugin{}); r.Register(&Workspace{})}
func(*Plugin)Launch(editor_plugin.EditorInterface)error{/* launch */; return nil}
type Workspace struct{}
func(*Workspace)ID()string{return "probe-v1"}
func(*Workspace)DisplayName()string{return "Rebuild Probe"}
func(*Workspace)IsRequired()bool{return true}
func(*Workspace)Initialize(w.WorkspaceEditorInterface)error{return nil}
func(*Workspace)Shutdown(){}
func(*Workspace)Open(){}
func(*Workspace)Close(){}
func(*Workspace)Focus(){}
func(*Workspace)Blur(){}
func(*Workspace)Hotkeys()[]c.HotKey{return nil}
func(*Workspace)Update(float64){}
func(*Workspace)IsFocusedOnInput()bool{return false}`
