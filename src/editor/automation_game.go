package editor

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/project"
)

type automationGame struct {
	Handler mcp.Handler
	port    int
	exit    chan error
	cmd     *exec.Cmd
}

// --launch authorizes building and running this project's debug game for the
// command lifetime. Attach to its private, ephemeral endpoint, never a
// preexisting listener. The child owns the port from listen to shutdown.
func launchAutomationGame(ctx context.Context, root, stage string) (*automationGame, error) {
	dir, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	var game *automationGame
	err = buildProject(dir, false, true, func(path string) error {
		var args []string
		if stage != "" {
			doc, err := authoring.Open(dir, stage)
			if err != nil {
				return err
			}
			args = append(args, "-startStage="+doc.Stage.Id)
			doc.Close()
		}
		cmd := exec.CommandContext(ctx, path, args...)
		cmd.Dir = dir
		game, err = startAutomationGame(ctx, cmd)
		return err
	})
	return game, err
}

func startAutomationGame(ctx context.Context, cmd *exec.Cmd) (*automationGame, error) {
	return startInstrumentedGame(ctx, cmd, rand.Text())
}

// The CLI and editor derive a per-launch key independently. Neither the
// editor key nor the game's key travels in job metadata or command arguments.
func gameJobToken(editorKey, jobID string) string {
	mac := hmac.New(sha256.New, []byte(editorKey))
	io.WriteString(mac, "kaiju.game.job:"+jobID)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func startInstrumentedGame(ctx context.Context, cmd *exec.Cmd, token string) (*automationGame, error) {
	project.ConfigureGameRenderer(cmd)
	cmd.Env = append(cmd.Environ(), "KAIJU_MCP_TOKEN="+token, "AI_DRIVER_PORT=0")
	if cmd.Stderr == nil {
		cmd.Stderr = os.Stderr
	}
	logOutput := cmd.Stderr
	stdout, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout = writer
	err = cmd.Start()
	writer.Close()
	if err != nil {
		stdout.Close()
		return nil, err
	}
	game := &automationGame{cmd: cmd, exit: make(chan error, 1)}
	go func() { game.exit <- cmd.Wait(); close(game.exit); stdout.Close() }()
	ready := make(chan string, 1)
	go func() {
		// Reserve CLI stdout for MCP and machine-readable results. Continue
		// draining game output so a noisy child can never block the game loop.
		reader := bufio.NewReader(stdout)
		for {
			line, err := reader.ReadSlice('\n')
			if addr, ok := strings.CutPrefix(string(line), "KAIJU_GAME_MCP_READY="); ok && err == nil {
				ready <- strings.TrimSpace(addr)
				io.Copy(logOutput, reader)
				return
			}
			logOutput.Write(line)
			if err != nil && err != bufio.ErrBufferFull {
				return
			}
		}
	}()
	wait, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	select {
	case addr := <-ready:
		host, port, err := net.SplitHostPort(addr)
		n, e := strconv.Atoi(port)
		if err != nil || e != nil || host != "127.0.0.1" || n < 1 || n > 65535 {
			game.Close()
			return nil, errors.New("invalid game MCP address")
		}
		call := mcp.Client("http://"+addr+"/mcp", token)
		// Inspect crosses the main-thread boundary. This ensures launch and
		// stage loading have actually run before dispatching a test.
		if _, err := call(wait, "inspect", json.RawMessage(`{"query":"game.state"}`)); err != nil {
			game.Close()
			return nil, fmt.Errorf("game readiness: %w", err)
		}
		game.Handler = call
		game.port = n
		return game, nil
	case err := <-game.exit:
		if err != nil {
			return nil, fmt.Errorf("game exited during startup: %w", err)
		}
		return nil, errors.New("game exited before MCP was ready")
	case <-wait.Done():
		game.Close()
		return nil, fmt.Errorf("waiting for game MCP (upgrade exported engine sources if needed): %w", wait.Err())
	}
}

func (g *automationGame) Close() error {
	select {
	case err := <-g.exit:
		return err
	default:
	}
	if g.Handler != nil {
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, quitErr := g.Handler(ctx, "execute", json.RawMessage(`{"script":"kaiju.game.quit()"}`))
		cancel()
		// Quit is acknowledged before the remaining frames and renderer
		// teardown. Give the process its own bounded window to exit.
		ack := time.Since(start)
		timer := time.NewTimer(10 * time.Second)
		defer timer.Stop()
		select {
		case err := <-g.exit:
			slog.Info("automation game exited", "pid", g.cmd.Process.Pid, "request", ack, "total", time.Since(start), "quitError", quitErr, "exitError", err)
			return err
		case <-timer.C:
			slog.Warn("automation game shutdown timed out, forcing exit", "pid", g.cmd.Process.Pid, "request", ack, "quitError", quitErr)
		}
	}
	if err := g.cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("stop automation game: %w", err)
	}
	return <-g.exit
}
