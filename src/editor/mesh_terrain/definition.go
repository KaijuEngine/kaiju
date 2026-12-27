package mesh_terrain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"uuid"
)

const definitionDir = sourceDir + "/definitions"
const maxDefinitionBytes = 1 << 20

// A definition is shared configuration. A terrain stores a snapshot so an
// external change never alters a saved scene or the result of undo.
type Definition struct {
	Version  int             `json:"version"`
	Default  BuildProfile    `json:"default"`
	Profiles []BuildProfile  `json:"profiles,omitempty"`
	Variants []BuildVariant  `json:"variants,omitempty"`
	Layers   []PriorityLayer `json:"layers,omitempty"`
}

type PriorityLayer struct {
	Name     string `json:"name"`
	Priority int    `json:"priority"`
}

type BuildVariant struct {
	Target  string `json:"target"`
	Profile string `json:"profile"`
}

func definitionPath(name string) (string, error) {
	if name == "" || len(name) > 128 || DefaultPath(name) != sourceDir+"/"+name+suffix {
		return "", errors.New("use a definition name up to 128 bytes without path separators or special filename characters")
	}
	return definitionDir + "/" + name + ".json", nil
}

func (d *Document) checkDefinition() error {
	if d.Definition != "" || d.DefinitionHash != "" {
		if _, err := definitionPath(d.Definition); err != nil {
			return err
		}
		if hash, err := hex.DecodeString(d.DefinitionHash); err != nil || len(hash) != sha256.Size {
			return errors.New("invalid terrain definition revision")
		}
	}
	if len(d.Variants) > 256 {
		return errors.New("too many terrain build targets")
	}
	for i, v := range d.Variants {
		if v.Target == "" || strings.TrimSpace(v.Target) != v.Target || len(v.Target) > 128 ||
			!slices.ContainsFunc(d.Profiles, func(p BuildProfile) bool { return strings.EqualFold(p.Name, v.Profile) }) {
			return fmt.Errorf("build target %q needs a name and an existing profile %q", v.Target, v.Profile)
		}
		if slices.ContainsFunc(d.Variants[:i], func(other BuildVariant) bool { return strings.EqualFold(other.Target, v.Target) }) {
			return fmt.Errorf("duplicate terrain build target %q", v.Target)
		}
	}
	return nil
}

// ResolveVariant uses the first declared profile for an unmapped platform.
// A terrain without any saved profiles uses its active settings.
func (d *Document) ResolveVariant(target string) BuildProfile {
	for _, v := range d.Variants {
		if strings.EqualFold(v.Target, strings.TrimSpace(target)) {
			for _, p := range d.Profiles {
				if strings.EqualFold(p.Name, v.Profile) {
					return p.clone()
				}
			}
		}
	}
	if len(d.Profiles) > 0 {
		return d.Profiles[0].clone()
	}
	return d.BuildProfile()
}

func (s *Session) EditVariant(action, target, profile string) error {
	target, profile = strings.TrimSpace(target), strings.TrimSpace(profile)
	if target == "" {
		return errors.New("enter a build target such as windows or android")
	}
	return s.Edit(func(d *Document) error {
		i := slices.IndexFunc(d.Variants, func(v BuildVariant) bool { return strings.EqualFold(v.Target, target) })
		switch action {
		case "map":
			v := BuildVariant{target, profile}
			if i < 0 {
				d.Variants = append(d.Variants, v)
			} else {
				d.Variants[i] = v
			}
		case "unmap":
			if i < 0 {
				return fmt.Errorf("unknown terrain build target %q", target)
			}
			d.Variants = slices.Delete(d.Variants, i, i+1)
		case "resolve":
			d.ResolveVariant(target).Apply(d)
		default:
			return errors.New("choose map, unmap or resolve for a build target")
		}
		return nil
	})
}

func (def *Definition) validate() error {
	if def.Version != 1 {
		return errors.New("unsupported terrain definition version")
	}
	names := make(map[string]bool)
	for _, l := range def.Layers {
		key := strings.ToLower(strings.TrimSpace(l.Name))
		if key == "" || names[key] {
			return fmt.Errorf("definition requires unique root layer names, check %q", l.Name)
		}
		names[key] = true
	}
	d := Document{Profiles: def.Profiles, Variants: def.Variants}
	def.Default.Apply(&d)
	if err := d.checkBuildProfiles(); err != nil {
		return err
	}
	return d.checkDefinition()
}

func readDefinition(root *os.Root, path string) (Definition, string, error) {
	var def Definition
	if root == nil {
		return def, "", errors.New("open a project before loading a definition")
	}
	f, err := root.Open(path)
	if err != nil {
		return def, "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxDefinitionBytes+1))
	if err != nil {
		return def, "", err
	}
	if len(b) > maxDefinitionBytes {
		return def, "", errors.New("terrain definition exceeds 1 MiB")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&def); err != nil {
		return def, "", err
	}
	if dec.Decode(new(any)) != io.EOF {
		return def, "", errors.New("unexpected trailing terrain definition data")
	}
	return def, fmt.Sprintf("%x", sha256.Sum256(b)), def.validate()
}

// SaveDefinition explicitly publishes settings, never source geometry or
// operation inputs. Refuse to replace a different author's newer settings.
func (s *Session) SaveDefinition(root *os.Root, name string) error {
	if root == nil || s.Stroking() {
		return errors.New("open a project and finish the stroke before saving a definition")
	}
	path, err := definitionPath(name)
	if err != nil {
		return err
	}
	def := Definition{Version: 1, Default: s.Doc.BuildProfile(), Profiles: s.Doc.Profiles, Variants: s.Doc.Variants}
	for _, l := range s.Doc.Layers {
		def.Layers = append(def.Layers, PriorityLayer{l.Name, l.Priority})
	}
	if err := def.validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(def, "", "  ")
	if err != nil {
		return err
	}
	if len(b) > maxDefinitionBytes {
		return errors.New("terrain definition exceeds 1 MiB")
	}
	saveMu.Lock()
	defer saveMu.Unlock()
	if err := root.MkdirAll(definitionDir, 0755); err != nil {
		return err
	}
	tmp := definitionDir + "/." + uuid.NewV4().String() + ".tmp"
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if name == s.Doc.Definition {
		_, hash, err := readDefinition(root, path)
		if err != nil {
			return err
		}
		if hash != s.Doc.DefinitionHash {
			return errors.New("terrain definition changed on disk, refresh before replacing it")
		}
		if err = root.Rename(tmp, path); err != nil {
			return err
		}
	} else if err = root.Link(tmp, path); err != nil {
		return fmt.Errorf("create definition %q (bind existing definitions first): %w", name, err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(b))
	if s.Doc.Definition != name || s.Doc.DefinitionHash != hash {
		prev := s.current()
		s.Doc.Definition, s.Doc.DefinitionHash = name, hash
		s.record(prev)
	}
	return nil
}

// BindDefinition refreshes matching root priorities while preserving local
// layers and operations. A failed replay leaves the previous snapshot intact.
func (s *Session) BindDefinition(root *os.Root, name string) error {
	path, err := definitionPath(name)
	if err != nil {
		return err
	}
	def, hash, err := readDefinition(root, path)
	if err != nil {
		return err
	}
	return s.Edit(func(d *Document) error {
		byName := map[string]int{}
		for i, l := range d.Layers {
			key := strings.ToLower(strings.TrimSpace(l.Name))
			if _, exists := byName[key]; exists {
				byName[key] = -1
			} else {
				byName[key] = i
			}
		}
		for _, row := range def.Layers {
			i, found := byName[strings.ToLower(strings.TrimSpace(row.Name))]
			if !found {
				d.Layers = append(d.Layers, Layer{Name: row.Name, Priority: row.Priority, Opacity: 1})
				continue
			}
			if i < 0 {
				return fmt.Errorf("ambiguous root layer %q", row.Name)
			}
			if d.Layers[i].Priority != row.Priority && containsLocked(d.Layers[i:i+1]) {
				return fmt.Errorf("unlock %q before changing its priority", row.Name)
			}
			d.Layers[i].Priority = row.Priority
		}
		d.Definition, d.DefinitionHash = name, hash
		d.Profiles, d.Variants = def.Profiles, def.Variants
		def.Default.Apply(d)
		return nil
	})
}

func (s *Session) RefreshDefinition(root *os.Root) error {
	return s.BindDefinition(root, s.Doc.Definition)
}

func (s *Session) UnbindDefinition() error {
	return s.Edit(func(d *Document) error {
		d.Definition, d.DefinitionHash = "", ""
		return nil
	})
}
