package authoring

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
)

// UILayout holds one script's working copy, independent of the stage. A save
// request freezes it until the session authorizes and commits the write.
type UILayout struct {
	owner            *pfs.FileSystem
	path, id, source string
	digest           [sha256.Size]byte
	preview          string
	save             bool
}

const maxUISource = 256 << 10
const blankLayout = "<!doctype html>\n<html><head></head><body id=\"root\"></body></html>\n"

func validateUIPath(d *Document, name string) error {
	if d == nil || d.Files == nil || d.Cache == nil {
		return errors.New("UI authoring requires a project")
	}
	if !strings.HasPrefix(name, pfs.ContentFolder+"/") || (path.Ext(name) != ".html" && path.Ext(name) != ".css") {
		return errors.New("expected a .html or .css file under Content/")
	}
	return db.ValidateSourcePath(d.Files, name)
}

func readUISource(d *Document, name string) (string, error) {
	if err := validateUIPath(d, name); err != nil {
		return "", err
	}
	file, err := d.Files.Open(name)
	if err != nil {
		return "", err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxUISource+1))
	if err != nil {
		return "", err
	}
	if err = checkUISize(string(data)); err != nil {
		return "", err
	}
	return string(data), nil
}

func checkUISize(s string) error {
	if len(s) > maxUISource || !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return errors.New("expected UTF-8 UI source up to 256 KiB without NUL bytes")
	}
	return nil
}

func (u *UILayout) open(d *Document, key string) error {
	cc, err := d.asset(key, "")
	if err != nil {
		return err
	}
	if cc.Virtual || cc.Product != "" || (cc.Config.Type != "Html" && cc.Config.Type != "Css") {
		return errors.New("expected a UI source asset")
	}
	source, err := readUISource(d, cc.Path)
	if err != nil {
		return err
	}
	*u = UILayout{owner: d.Files, path: cc.Path, id: cc.Id(), source: source, digest: sha256.Sum256([]byte(source))}
	return nil
}

func (u *UILayout) info() args {
	return args{"path": u.path, "asset": u.id, "bytes": len(u.source), "new": u.id == ""}
}

func (u *UILayout) replace(d *Document, a args, create bool) (any, error) {
	var key, source = "html", blankLayout
	if path.Ext(u.path) == ".css" {
		key, source = "css", ""
	}
	if a[key] != nil || !create {
		var ok bool
		if source, ok = a[key].(string); !ok {
			return nil, fmt.Errorf("expected %s source", key)
		}
	} else if a["css"] != nil || a["html"] != nil {
		return nil, fmt.Errorf("expected %s source", key)
	}
	if _, err := validateUISource(d, u.path, source); err != nil {
		return nil, err
	}
	u.source = source
	return u.info(), nil
}

func (u *UILayout) Call(d *Document, name string, a map[string]any) (any, error) {
	file, _ := a["path"].(string)
	id, _ := a["id"].(string)
	frozen := u.save || u.preview != ""
	switch name {
	case "ui.create":
		if frozen {
			return nil, errors.New("UI output already requested")
		}
		if err := validateUIPath(d, file); err != nil {
			return nil, err
		}
		if _, err := d.Files.Lstat(file); !errors.Is(err, fs.ErrNotExist) {
			if err == nil {
				return nil, errors.New("UI source exists, use ui.open")
			}
			return nil, err
		}
		next := UILayout{owner: d.Files, path: file}
		v, err := next.replace(d, a, true)
		if err == nil {
			*u = next
		}
		return v, err
	case "ui.open":
		if frozen {
			return nil, errors.New("UI output already requested")
		}
		if file == "" {
			file = id
		}
		if err := u.open(d, file); err != nil {
			return nil, err
		}
		return u.info(), nil
	case "ui.inspect", "ui.source":
		if file != "" && file != u.path {
			// Path-qualified inspections never overwrite unsaved work.
			other := UILayout{}
			if err := other.open(d, file); err != nil {
				return nil, err
			}
			u = &other
		}
	}
	if u.path == "" {
		return nil, errors.New("open or create a UI source first")
	}
	switch name {
	case "ui.source":
		return u.source, nil
	case "ui.inspect":
		if path.Ext(u.path) == ".css" {
			info := u.info()
			count, err := validateUICSS(u.source, false)
			if err != nil {
				return nil, err
			}
			info["rules"] = count
			return info, nil
		}
		parsed, err := parseUILayout(u.source)
		if err != nil {
			return nil, err
		}
		return parsed.inspect(u.info(), id)
	case "ui.validate", "ui.preview", "ui.save":
		if name != "ui.validate" && frozen {
			return nil, errors.New("UI output already requested")
		}
		_, err := validateUISource(d, u.path, u.source)
		if err != nil {
			return nil, err
		}
		info := u.info()
		if path.Ext(u.path) == ".css" {
			if name == "ui.preview" {
				return nil, errors.New("preview an HTML layout with the stylesheet linked")
			}
		} else if name != "ui.save" || a["data"] != nil {
			expanded, err := expandUILayout(u.source, a["data"])
			if err != nil {
				return nil, err
			}
			result, err := validateUISource(d, u.path, expanded)
			if err != nil {
				return nil, err
			}
			info["count"] = len(result.nodes)
			if name == "ui.preview" {
				u.preview = expanded
			}
		}
		if name == "ui.save" {
			u.save = true
		}
		info["valid"] = true
		return info, nil
	}
	if frozen {
		return nil, errors.New("UI output already requested")
	}
	if name == "ui.replace" {
		return u.replace(d, a, false)
	}
	if path.Ext(u.path) != ".html" {
		return nil, errors.New("edit a stylesheet with ui.replace{css=...}")
	}
	layout, err := parseUILayout(u.source)
	if err != nil {
		return nil, err
	}
	next, err := layout.edit(name, id, a)
	if err != nil {
		return nil, err
	}
	return u.replace(d, args{"html": next}, false)
}

// Preview returns bounded, expanded markup after validation. No callbacks or
// code from the project are needed for a visual preview.
func (u *UILayout) Preview() (string, error) {
	if u.preview == "" {
		return "", errors.New("no UI preview requested")
	}
	return u.preview, nil
}

func (u *UILayout) Save(d *Document) (string, error) {
	if !u.save {
		return "", errors.New("no UI save requested")
	}
	if err := validateUIPath(d, u.path); err != nil {
		return "", err
	}
	if u.owner != d.Files {
		return "", errors.New("UI draft belongs to another project session")
	}
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return "", err
		}
		defer release()
	}
	if _, err := validateUISource(d, u.path, u.source); err != nil {
		return "", err
	}
	if u.id == "" {
		cc, err := db.CreateDocumentAt(d.Files, d.Cache, u.path, []byte(u.source))
		if err != nil {
			return "", err
		}
		u.id = cc.Id()
	} else {
		cc, err := d.Cache.Read(u.id)
		if err != nil || cc.Path != u.path {
			return "", errors.New("UI source was moved, reopen it")
		}
		folder := path.Dir(u.path)
		key := db.ManifestPath(folder)
		d.Files.Lock(key)
		defer d.Files.Unlock(key)
		manifest, err := db.ReadManifest(d.Files, folder)
		if err != nil {
			return "", err
		}
		before, err := readUISource(d, u.path)
		if err != nil {
			return "", err
		}
		if manifest.Files[path.Base(u.path)].ID != u.id || sha256.Sum256([]byte(before)) != u.digest {
			return "", errors.New("UI source changed on disk, reopen it")
		}
		if err := d.Cache.WriteDocument(d.Files, u.id, []byte(u.source)); err != nil {
			return "", err
		}
	}
	u.digest = sha256.Sum256([]byte(u.source))
	u.save = false
	return u.id, nil
}
