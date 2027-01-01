package authoring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	ms "kaijuengine.com/editor/authoring/materialstudio"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/editor/project/navcook"
	db "kaijuengine.com/editor/project/project_database/content_database"
	pfs "kaijuengine.com/editor/project/project_file_system"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/stages"
	"kaijuengine.com/localization"
	"kaijuengine.com/materials"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
	"kaijuengine.com/rendering/loaders/kaiju_mesh"
	"kaijuengine.com/rendering/textures"
)

// ValidationIssue identifies the authoring location even when names repeat.
type ValidationIssue struct {
	Code      string `json:"code"`
	Path      string `json:"path"`
	Asset     string `json:"asset,omitempty"`
	Entity    string `json:"entity,omitempty"`
	Name      string `json:"name,omitempty"`
	Component string `json:"component,omitempty"`
	Field     string `json:"field,omitempty"`
	Message   string `json:"message"`
}

type ValidationReport struct {
	Valid             bool              `json:"valid"`
	Stages            int               `json:"stages"`
	Templates         int               `json:"templates"`
	Entities          int               `json:"entities"`
	Components        int               `json:"components"`
	Animations        int               `json:"animations"`
	Motions           int               `json:"motions"`
	Terrains          int               `json:"terrains,omitempty"`
	Materials         int               `json:"materials"`
	EditableMaterials int               `json:"editableMaterials"`
	RoundTrips        []string          `json:"sourceRoundTrips"`
	Warnings          []ValidationIssue `json:"warnings,omitempty"`
	Issues            []ValidationIssue `json:"issues"`
}

type projectCheck struct {
	messages       *localization.Messages
	doc            *Document
	report         ValidationReport
	cameras        map[string]bool
	streamingSlots map[string]int
	meshes         map[string]kaiju_mesh.KaijuMeshSet
	animations     project.AnimationLoader
}

func (v *projectCheck) issue(loc ValidationIssue, code, message string) {
	loc.Code, loc.Message = code, message
	v.report.Issues = append(v.report.Issues, loc)
}

// ValidateProject uses the active Stage snapshot and the other saved Stages.
// All edits for the serialization probes are isolated from the live document.
func (d *Document) ValidateProject(ctx context.Context) (ValidationReport, error) {
	return d.ValidateProjectForDisplay(ctx, nil)
}

// ValidateProjectForDisplay localizes report prose for the editor. Commands,
// automation and exports use ValidateProject to retain canonical diagnostics.
func (d *Document) ValidateProjectForDisplay(ctx context.Context, messages *localization.Messages) (ValidationReport, error) {
	if d.Files == nil || d.Cache == nil {
		return ValidationReport{}, errors.New(messages.Label("editor.validation.open", "open a project before validating"))
	}
	if err := ctx.Err(); err != nil {
		return ValidationReport{}, err
	}
	copyDoc := *d
	v := projectCheck{messages: messages, doc: &copyDoc, cameras: map[string]bool{}, meshes: map[string]kaiju_mesh.KaijuMeshSet{}}
	v.animations = project.LoadAnimations(d.Files, d.Cache)
	r := &v.report
	r.Issues = []ValidationIssue{}
	r.RoundTrips = []string{}
	if copyDoc.Lighting.Default.MemoryMiB == 0 {
		cfg, err := lighting.ReadProject(d.Files)
		if err != nil {
			v.issue(ValidationIssue{Path: lighting.ProjectPath}, "lighting.invalid", v.detail(err))
		} else {
			copyDoc.Lighting = cfg
		}
	}
	missing := map[string]bool{}
	err := d.Cache.SourceGaps(d.Files, func(file, id string) {
		missing[file] = true
		v.issue(ValidationIssue{Path: file, Asset: id}, "source.missing", v.messages.Label("editor.validation.restoreManifest", "Restore the source or remove the stale manifest entry."))
	}, func(file string) {
		v.issue(ValidationIssue{Path: file}, "source.unindexed", v.messages.Label("editor.validation.importSource", "Import this source to register a stable asset ID."))
	})
	if err != nil {
		return *r, err
	}
	if err := d.Cache.CheckConversions(); err != nil {
		v.issue(ValidationIssue{Path: pfs.ContentFolder}, "source.import", v.detail(err))
	}
	copyDoc.Bindings, err = d.ComponentBindings(ctx)
	if err != nil {
		v.issue(ValidationIssue{Path: "src"}, "component.discovery", v.messages.FormatLabel("editor.validation.schemas", "Cannot discover component schemas: {error}", localization.Args{"error": v.detail(err)}))
	}
	active := ""
	var saved []db.CachedContent
	items := d.Cache.List()
	slices.SortFunc(items, func(a, b db.CachedContent) int { return strings.Compare(a.Path, b.Path) })
	for _, cc := range items {
		if err := ctx.Err(); err != nil {
			return *r, err
		}
		if cc.Virtual || missing[cc.Path] {
			continue
		}
		loc := ValidationIssue{Path: cc.Path, Asset: cc.Id()}
		if cc.Missing || !d.Files.FileExists(cc.Path) {
			v.issue(loc, "source.missing", v.messages.Label("editor.validation.restoreSource", "Restore the missing source."))
			continue
		}
		switch cc.Config.Type {
		case "RVT":
			if src, err := d.OpenRVT("", cc.Id()); err != nil {
				v.issue(loc, "rvt.invalid", v.detail(err))
			} else if src.BakeIssue != "" {
				v.issue(loc, "rvt.bake", v.messages.FormatLabel("editor.validation.mips", "Rebuild or clear the low mips. {error}", localization.Args{"error": src.BakeIssue}))
			}
		case "Motion":
			r.Motions++
			sources := project.MotionSources{Files: d.Files, Index: d.Cache}
			if err := sources.Validate(cc.Id()); err != nil {
				v.issue(loc, "motion.invalid", v.detail(err))
			}
		case "Material":
			v.material(loc)
		case "Animation":
			r.Animations++
			plan, err := v.animations(cc.Id())
			if err == nil {
				err = project.ValidateAnimationProperties(plan, copyDoc.Bindings.ComponentSchema)
			}
			if err != nil {
				v.issue(loc, "animation.invalid", v.detail(err))
			}
		case "Template":
			saved = append(saved, cc)
		case "Stage":
			if cc.Id() == d.Stage.Id {
				active = cc.Path
			} else {
				saved = append(saved, cc)
			}
		}
	}
	if err := v.terrains(ctx); err != nil {
		return *r, err
	}
	if active != "" || len(d.Stage.Entities) > 0 {
		if active == "" {
			active = "(unsaved Stage)"
		}
		loc := ValidationIssue{Path: active, Asset: d.Stage.Id}
		v.hierarchy(loc, d.Stage, true)
		v.navigation(ctx, loc, d.Stage)
		v.giBakes(ctx, loc, d.Stage)
	}
	for _, cc := range saved {
		if err := ctx.Err(); err != nil {
			return *r, err
		}
		loc := ValidationIssue{Path: cc.Path, Asset: cc.Id()}
		if cc.Config.Type == "Template" {
			child, err := d.readTemplate(cc.Id())
			if err != nil {
				v.issue(loc, "template.invalid", v.detail(err))
				continue
			}
			r.Templates++
			v.hierarchy(loc, stages.Stage{Entities: []stages.EntityDescription{child}}, false)
			continue
		}
		data, err := d.Files.ReadFile(cc.Path)
		var stage stages.Stage
		if err == nil {
			stage, err = DecodeStage(data)
		}
		if err != nil {
			v.issue(loc, "stage.invalid", v.detail(err))
			continue
		}
		v.hierarchy(loc, stage, true)
		v.navigation(ctx, loc, stage)
		v.giBakes(ctx, loc, stage)
	}
	slices.Sort(r.RoundTrips)
	slices.SortFunc(r.Issues, func(a, b ValidationIssue) int {
		return slices.Compare([]string{a.Path, a.Entity, a.Component, a.Field, a.Code, a.Message}, []string{b.Path, b.Entity, b.Component, b.Field, b.Code, b.Message})
	})
	r.Valid = len(r.Issues) == 0
	return *r, ctx.Err()
}

func (v *projectCheck) navigation(ctx context.Context, loc ValidationIssue, s stages.Stage) {
	if _, _, err := navcook.Bake(ctx, s, v.doc.NavigationReader(), nil); err != nil {
		v.issue(loc, "navigation.invalid", v.detail(err))
	}
}

func (v *projectCheck) asset(loc ValidationIssue, id, kind string) {
	if id == "" {
		return
	}
	if kind == "Texture" {
		if textures.IsEmbeddedBaked(id) {
			if err := CheckEmbeddedTexture(id); err != nil {
				v.issue(loc, "texture.invalid", v.detail(err))
			}
			return
		}
		id = ms.TextureID(id)
		switch id {
		case assets.TextureSquare, assets.TextureBlankSquare, assets.TexturePBRDefaultNormal, assets.TexturePBRDefaultMetallicRough:
			return
		}
	}
	if kind == "Material" {
		if v.cameras[id] {
			v.issue(loc, "material.assignment", v.messages.FormatLabel("editor.validation.effect", "Camera effect {id} cannot shade a mesh.", localization.Args{"id": fmt.Sprintf("%q", id)}))
			return
		}
		if SingleTextureMaterial(id) || id == assets.MaterialDefinitionPBROpaque {
			return
		}
	}
	if (kind == "Texture" || kind == "Material") && path.Base(id) == id && v.doc.Files.FileExists(pfs.StockFolder+"/"+id) {
		if kind == "Material" && path.Ext(id) == ".material" || kind == "Texture" && path.Ext(id) == ".png" {
			return
		}
	}
	cc, err := v.doc.Cache.Read(id)
	if err != nil || cc.Missing || !cc.MatchesType(kind) {
		v.issue(loc, "asset.reference", v.messages.FormatLabel("editor.validation.expectedAsset", "Expected a {kind} asset, found missing or incompatible ID {id}.", localization.Args{"kind": kind, "id": fmt.Sprintf("%q", id)}))
	}
}

func (v *projectCheck) material(loc ValidationIssue) {
	r := &v.report
	r.Materials++
	data, _, _, err := v.doc.StudioSource(loc.Asset)
	if err != nil {
		v.issue(loc, "material.source", v.detail(err))
		return
	}
	s, err := ms.ReadSource(data)
	if errors.Is(err, ms.ErrNoGraph) {
		v.issue(loc, "material.noGraph", v.messages.Label("editor.validation.graph", "No editable Studio graph. Author a Studio material and rebind its users."))
	} else if err != nil {
		v.issue(loc, "material.invalid", v.detail(err))
		return
	} else {
		r.EditableMaterials++
		if s.Doc.Domain == materials.DomainCamera {
			v.cameras[loc.Asset] = true
		}
		for _, p := range s.Doc.Parameters {
			if p.Type == materials.Texture2D || p.Type == materials.ColorTexture {
				at := loc
				at.Field = p.ID
				v.asset(at, p.Asset, "Texture")
			}
		}
		if err := ms.ValidateMetadata(s); err != nil {
			v.issue(loc, "material.metadata", v.detail(err))
		}
		if r.EditableMaterials == 1 {
			if err := probeStudio(s); err != nil {
				v.issue(loc, "material.roundTrip", v.detail(err))
			} else {
				r.RoundTrips = append(r.RoundTrips, loc.Path)
			}
		}
	}
	var m rendering.MaterialData
	if err := json.Unmarshal(data, &m); err != nil {
		v.issue(loc, "material.invalid", v.detail(err))
		return
	}
	if m.Program != nil {
		if err := m.ValidateProgram(); err != nil {
			v.issue(loc, "material.program", v.detail(err))
		}
		if len(m.Program.VirtualTextures) > 0 {
			if v.streamingSlots == nil {
				v.streamingSlots = map[string]int{}
			}
			v.streamingSlots[loc.Asset] = m.PublicTextureCount()
		}
	}
	for i, t := range m.Textures[:m.PublicTextureCount()] {
		loc.Field = fmt.Sprintf("Textures[%d]", i)
		v.asset(loc, t.Texture, "Texture")
	}
}

// Probe the same editable source envelope that Studio reads. No shader build,
// writes, editor history changes or permission to save are needed for inspect.
func probeStudio(s ms.State) error {
	name := s.Doc.Name + " check"
	var history ms.History
	if _, err := history.Edit(&s, "", func(next *ms.State) error { next.Doc.Name = name; return nil }); err != nil {
		return err
	}
	raw, err := json.Marshal(struct{ Studio ms.State }{s})
	if err != nil {
		return err
	}
	opened, err := ms.ReadSource(raw)
	if err != nil {
		return err
	}
	if opened.Doc.Name != name {
		return localization.Errorf("material edit lost on reopen")
	}
	return nil
}
