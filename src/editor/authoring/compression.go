package authoring

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"kaijuengine.com/editor/project/compression"
)

// Compare the reviewed batch and its inputs again while holding the writer lock.
func (d *Document) TexturePlan(target string, changes []compression.Change) (compression.Policy, string, error) {
	p, err := compression.Load(d.Files)
	if err != nil {
		return p, "", err
	}
	next, err := p.With(changes, d.Cache.List())
	if err != nil {
		return p, "", err
	}
	digests, err := d.Cache.SourceHashes(d.Files)
	if err != nil {
		return p, "", err
	}
	raw, err := json.Marshal([]any{p.Revision, target, changes, digests})
	if err != nil {
		return p, "", err
	}
	return next, fmt.Sprintf("%x", sha256.Sum256(raw)), nil
}

func (d *Document) ApplyTexturePlan(target, revision string, changes []compression.Change) (args, error) {
	if d.source != nil {
		release, err := acquireLock(d.Files.Root)
		if err != nil {
			return nil, err
		}
		defer release()
	}
	next, digest, err := d.TexturePlan(target, changes)
	if err != nil {
		return nil, err
	}
	if len(changes) == 0 || digest != revision {
		return nil, errors.New("compression plan changed. Run compression.plan again")
	}
	saved, err := next.Save(d.Files)
	if err != nil {
		return nil, err
	}
	return args{"revision": saved.Revision, "applied": len(changes)}, nil
}
