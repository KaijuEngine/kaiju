package editor_plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	githubRepository = regexp.MustCompile(`^github\.com/([a-zA-Z0-9-]+/[a-zA-Z0-9_-][a-zA-Z0-9_.-]*)$`)
	githubRef        = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_./-]*$`)
	githubSHA        = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// InstallGitHubLua resolves a public repository URL (optionally @tag, @branch
// or @commit) once. Both files are fetched from that immutable revision. No
// other repository content, build steps or executable code are installed.
func InstallGitHubLua(ctx context.Context, repoURL string, validate func(id, source string) error) error {
	dir, err := PluginsFolder()
	if err != nil {
		return err
	}
	return installGitHubLua(ctx, githubLuaClient(), dir, repoURL, validate)
}

func githubLuaClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
}

func installGitHubLua(ctx context.Context, client *http.Client, dir, repoURL string, validate func(id, source string) error) error {
	if validate == nil {
		return errors.New("Lua tool validation is required")
	}
	ext, err := fetchGitHubLua(ctx, client, repoURL)
	if err != nil {
		return err
	}
	if err := validate(ext.ID, ext.Source); err != nil {
		return fmt.Errorf("%s: %w", ext.Entry, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return storeLuaExtension(dir, luaManifest{"lua", 1, ext}, []byte(ext.Source))
}

func fetchGitHubLua(ctx context.Context, client *http.Client, repoURL string) (LuaExtension, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	path, ref := parseGitURL(repoURL)
	match := githubRepository.FindStringSubmatch(path)
	if match == nil || !githubRef.MatchString(ref) || strings.Contains(ref, "..") {
		return LuaExtension{}, errors.New("expected a public GitHub repository URL, optionally followed by @ref")
	}
	if ref == "latest" {
		ref = "HEAD"
	}
	repo := match[1]
	fetch := func(address, accept string) ([]byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", accept)
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: %s", address, resp.Status)
		}
		return readLimited(resp.Body, maxLuaFile)
	}
	sha, err := fetch("https://api.github.com/repos/"+repo+"/commits/"+url.PathEscape(ref), "application/vnd.github.sha")
	if err != nil {
		return LuaExtension{}, err
	}
	commit := strings.TrimSpace(string(sha))
	if !githubSHA.MatchString(commit) {
		return LuaExtension{}, errors.New("GitHub returned an invalid commit ID")
	}
	base := "https://raw.githubusercontent.com/" + repo + "/" + commit + "/"
	data, err := fetch(base+pluginConfigFile, "application/json")
	if err != nil {
		return LuaExtension{}, err
	}
	m, err := parseLuaManifest(data)
	if err != nil {
		return LuaExtension{}, fmt.Errorf("%s: %w", pluginConfigFile, err)
	}
	source, err := fetch(base+m.Entry, "text/plain")
	if err != nil {
		return LuaExtension{}, err
	}
	m.Repository, m.Commit = "https://github.com/"+repo, commit
	m.Source = string(source)
	return m.LuaExtension, nil
}

// Only publish a fully validated directory. Never replace a developer's
// local checkout or an existing installation with the same tool namespace.
func storeLuaExtension(dir string, m luaManifest, source []byte) error {
	_, counts, err := scanLuaExtensions(dir, nil)
	if counts == nil {
		return err
	}
	if counts[m.ID] > 0 {
		return fmt.Errorf("extension %q is already installed", m.ID)
	}
	dest := filepath.Join(dir, "lua_"+m.ID)
	if _, err := os.Lstat(dest); err == nil {
		return fmt.Errorf("%s already exists", dest)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > maxLuaFile {
		return errors.New("installed manifest exceeds 64 KiB")
	}
	temp, err := os.MkdirTemp(dir, luaStaging+"*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	if err := os.WriteFile(filepath.Join(temp, m.Entry), source, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(temp, pluginConfigFile), data, 0o644); err != nil {
		return err
	}
	return os.Rename(temp, dest)
}
