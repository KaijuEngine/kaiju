package editor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"strings"

	"kaijuengine.com/automation/mcp"
	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/settings_workspace"
	"kaijuengine.com/editor/virtual_texture_stats"
	"kaijuengine.com/engine/aidriver"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

type editorMCP struct {
	tools    session.Toolbox
	server   *http.Server
	config   editor_settings.MCPSettings
	cancel   context.CancelFunc
	local    mcp.Handler
	shutdown func()
	unlock   func()
}

func (ed *Editor) initializeMCP() {
	state := &editorMCP{}
	state.tools.OnRegister = ed.registerScriptTool
	ed.mcpServer = state
	ed.host.OnClose.Add(func() {
		state.stop()
		if state.unlock != nil {
			state.unlock()
		}
	})
}
func (state *editorMCP) stop() {
	if state.cancel != nil {
		state.cancel()
		state.cancel = nil
	}
	if state.server != nil {
		state.server.Close()
		state.server = nil
	}
	if state.shutdown != nil {
		state.shutdown()
		state.shutdown = nil
	}
	state.local = nil
}
func (ed *Editor) lockProject() error {
	if ed.mcpServer == nil {
		ed.initializeMCP()
	}
	state := ed.mcpServer
	if state.unlock != nil {
		state.unlock()
		state.unlock = nil
	}
	unlock, err := authoring.AcquireEditorLock(ed.ProjectFileSystem().FullPath(""))
	if err != nil {
		return err
	}
	state.unlock = unlock
	return nil
}
func (ed *Editor) updateMCP() {
	if ed.mcpServer == nil {
		ed.initializeMCP()
	}
	state := ed.mcpServer
	cfg := ed.settings.MCP
	if cfg == state.config && (!cfg.Enabled || state.server != nil) {
		return
	}
	state.stop()
	state.config = cfg
	if !cfg.Enabled {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	state.cancel = cancel
	s := ed.automationSession()
	state.shutdown, state.local = s.Shutdown, s.Handler()
	srv, err := session.Listen(ctx, int(cfg.Port), cfg.APIKey, state.local)
	if err != nil {
		cancel()
		slog.Error("MCP disabled", "error", err)
		return
	}
	state.server = srv
	slog.Info("Editor MCP listening", "address", srv.Addr)
}

func (ed *Editor) MCPStatus() string {
	if !ed.settings.MCP.Enabled {
		return ed.dialogMessages().Label("editor.misc.mcpDisabled", "MCP (disabled)")
	}
	if ed.mcpServer == nil || ed.mcpServer.server == nil {
		return ed.dialogMessages().Label("editor.misc.mcpOffline", "MCP (offline, check log)")
	}
	return "MCP (" + ed.mcpServer.server.Addr + "/mcp)"
}
func (ed *Editor) automationSession() session.Session {
	cfg := ed.settings.MCP
	permissions := automation.Permissions{Save: cfg.AllowSave, Build: cfg.AllowBuild, Launch: cfg.AllowLaunch, PluginRebuild: cfg.AllowPluginRebuild}
	live := &liveAdapter{ed, permissions}
	s := automation.Session("editor", live, permissions)
	s.Metadata = live.sessionMetadata
	if ed.mcpServer != nil {
		s.Tools = &ed.mcpServer.tools
	}
	return s
}
func (ed *Editor) AutomationHelp() string {
	var text strings.Builder
	for _, op := range ed.automationSession().Help("") {
		fmt.Fprintf(&text, "%s  %s\n", op.Name, op.Usage)
	}
	return text.String()
}
func (ed *Editor) RunAutomationScript(script string, done func(any, error)) func() {
	if ed.mcpServer == nil {
		ed.initializeMCP()
	}
	if ed.mcpServer.local == nil {
		s := ed.automationSession()
		ed.mcpServer.shutdown, ed.mcpServer.local = s.Shutdown, s.Handler()
	}
	h := ed.mcpServer.local
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		defer cancel()
		raw, _ := json.Marshal(session.Args{"script": script})
		r, err := h(ctx, "execute", raw)
		ed.host.RunOnMainThread(func() { done(r.Data, err) })
	}()
	return cancel
}

type liveAdapter struct {
	ed          *Editor
	permissions automation.Permissions
}

func (l *liveAdapter) main(ctx context.Context, fn func() (any, error)) (any, error) {
	return l.onEditorThread(ctx, func() (any, error) {
		return l.withReadyStage(fn)
	})
}

func (l *liveAdapter) withReadyStage(fn func() (any, error)) (any, error) {
	if err := l.ed.stageView.Manager().CheckStageReady(); err != nil {
		return nil, err
	}
	if _, ok := l.ed.Workspace("stage"); !ok || l.ed.stageView.WorkspaceHost() == nil {
		return nil, errors.New("open a project with the stage workspace enabled first")
	}
	return fn()
}

// Session discovery must also work before a project has been opened.
func (l *liveAdapter) onEditorThread(ctx context.Context, fn func() (any, error)) (any, error) {
	type response struct {
		value any
		err   error
	}
	result := make(chan response, 1)
	l.ed.host.RunOnMainThread(func() {
		if ctx.Err() != nil {
			return
		}
		v, err := fn()
		result <- response{v, err}
	})
	select {
	case r := <-result:
		return r.value, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (l *liveAdapter) document() *authoring.Document {
	m := l.ed.stageView.Manager()
	d := &authoring.Document{KeepAssets: l.ed.project.Settings.KeepAssets, ProjectPPU: l.ed.project.Settings.PixelsPerUnit, Lighting: l.ed.host.LightingProfiles, SavedLighting: l.ed.stageView.SavedLighting, Stage: m.Snapshot(), Name: m.StageName(), Cache: l.ed.Cache(), Files: l.ed.ProjectFileSystem(), Bindings: l.ed.project.EntityData()}
	d.GIJobs = &l.ed.stageView.GIJobs
	d.ProjectDisplay = l.ed.project.Settings.Display
	d.GIPreview, d.GIPlatform = l.ed.stageView.GITransient()
	return d.Clone()
}
func (l *liveAdapter) Snapshot(ctx context.Context) (*authoring.Document, error) {
	v, err := l.main(ctx, func() (any, error) { return l.document(), nil })
	if err != nil {
		return nil, err
	}
	return v.(*authoring.Document), nil
}

func (l *liveAdapter) ProjectSnapshot(ctx context.Context) (*authoring.Document, error) {
	v, err := l.main(ctx, func() (any, error) {
		return &authoring.Document{KeepAssets: l.ed.project.Settings.KeepAssets, ProjectPPU: l.ed.project.Settings.PixelsPerUnit, ProjectDisplay: l.ed.project.Settings.Display, Cache: l.ed.Cache(), Files: l.ed.ProjectFileSystem()}, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(*authoring.Document), nil
}

func (l *liveAdapter) Apply(ctx context.Context, before, after *authoring.Document, save, frame bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	models := editor_stage_manager.NewStageImport(before.Stage, after.Stage)
	var draws <-chan struct{}
	for {
		done, err := l.main(ctx, func() (any, error) {
			ed := l.ed
			m := ed.stageView.Manager()
			if before.Files != ed.ProjectFileSystem() || before.Cache != ed.Cache() || before.Stage.Id != m.StageId() {
				return nil, errors.New("project or stage changed during import")
			}
			if ed.history.IsInTransaction() {
				return nil, errors.New("finish the current editor operation first")
			}
			if ready, err := models.Prepare(ctx, ed.host); err != nil || !ready {
				return nil, err
			}
			if ready, err := models.PrepareEntities(ctx, m, &ed.project); err != nil || !ready {
				return nil, err
			}
			if !reflect.DeepEqual(l.document().Stage, before.Stage) {
				return nil, errors.New("stage changed while script ran, inspect and retry")
			}
			if save && (!l.permissions.Save || !ed.settings.MCP.AllowSave) {
				return nil, errors.New("save permission required")
			}
			ed.history.BeginTransaction()
			defer func() {
				if ed.history.IsInTransaction() {
					ed.history.RollbackTransaction()
				}
			}()
			if err := m.ApplyStageContext(ctx, &ed.project, after.Stage, models); err != nil {
				return nil, err
			}
			if err := mcp.BeginCommit(ctx); err != nil {
				return nil, err
			}
			if save {
				name := strings.TrimSpace(after.Name)
				if name == "" {
					name = "Main"
				}
				if err := ed.writeStage(name); err != nil {
					return nil, err
				}
			}
			// The stage itself has been written. Even if updating the project or
			// debug index fails, keep history aligned with the persisted stage.
			ed.history.CommitTransaction()
			if ed.workspaceState == "animation" {
				if w, ok := ed.currentWorkspace.(interface{ StageChanged() }); ok {
					w.StageChanged()
				}
			}
			draws = models.SubmitDraws(ed.host)
			if save {
				if err := ed.recordStageSave(); err != nil {
					return nil, err
				}
			}
			if frame && len(m.List()) > 0 {
				ed.stageView.Camera().FrameBounds(m.StageBounds())
			}
			return true, nil
		})
		if err != nil {
			return err
		}
		if done == true {
			break
		}
	}
	// Order subsequent captures after registration. After commit a
	// disconnect stops waiting, but cannot roll back a saved Stage.
	if draws != nil {
		select {
		case <-draws:
		case <-ctx.Done():
		}
	}
	return nil
}

// CheckUIWrite runs on the editor main thread inside WriteContent, immediately
// before persistence. Never invalidate the artist's open document from MCP.
func (l *liveAdapter) CheckUIWrite(path string) error {
	w, _ := l.ed.Workspace("ui")
	if studio, ok := w.(interface{ EditingUI(string) bool }); ok && studio.EditingUI(path) {
		return errors.New("document is open in UI Studio, use ui.current and ui.apply")
	}
	return nil
}

// Called by WriteContent on the main thread. Protect inactive tabs too.
func (l *liveAdapter) CheckTerrainWrite(path string) error {
	w, _ := l.ed.Workspace("mesh-terrain")
	if terrain, ok := w.(interface{ EditingTerrain(string) bool }); ok && terrain.EditingTerrain(path) {
		return errors.New("source is open in the Terrain tab, use terrain.current and terrain.apply")
	}
	return nil
}

// Long offline renders check grants on both sides of the render without
// running the renderer or FFmpeg on the editor thread.
func (l *liveAdapter) CheckProjectWrite(ctx context.Context, before *authoring.Document) error {
	_, err := l.main(ctx, func() (any, error) { return nil, l.checkProjectWrite(before) })
	return err
}

func (l *liveAdapter) checkProjectWrite(before *authoring.Document) error {
	ed := l.ed
	if !l.permissions.Save || !ed.settings.MCP.AllowSave {
		return errors.New("save permission required")
	}
	if ed.mcpServer == nil || ed.mcpServer.unlock == nil || before.Files != ed.ProjectFileSystem() || before.Cache != ed.Cache() {
		return errors.New("project changed or no editor write lock")
	}
	if ed.history.IsInTransaction() {
		return errors.New("finish the current editor operation first")
	}
	return nil
}

// Called inside WriteContent on the editor thread after checking save grants.
func (l *liveAdapter) BakeRVT(ctx context.Context, before *authoring.Document, id, revision string, levels int) (session.Args, error) {
	if !reflect.DeepEqual(l.document().Stage, before.Stage) {
		return nil, errors.New("Stage changed while script ran, inspect and retry")
	}
	return before.BakeRVT(ctx, l.ed.host, id, revision, levels)
}

func (l *liveAdapter) WriteContent(ctx context.Context, before *authoring.Document, write automation.ContentWrite) (session.Args, error) {
	v, err := l.main(ctx, func() (any, error) {
		ed := l.ed
		if err := l.checkProjectWrite(before); err != nil {
			return nil, err
		}
		if before.Lighting.Default.MemoryMiB != 0 && !reflect.DeepEqual(before.Lighting, ed.host.LightingProfiles) {
			return nil, errors.New("lighting changed while script ran, inspect and retry")
		}
		previousPPU := before.ProjectPPU
		previousDisplay := before.ProjectDisplay
		if previousDisplay != ed.project.Settings.Display {
			return nil, errors.New("project display settings changed, inspect and retry")
		}
		if previousPPU != ed.project.Settings.PixelsPerUnit {
			return nil, errors.New("project PPU changed, inspect and retry")
		}
		result, err := write(ctx, before)
		if err != nil {
			return nil, err
		}
		if before.ProjectPPU != previousPPU {
			ed.project.Settings.PixelsPerUnit = before.ProjectPPU
			data_binding_renderer.ApplyProjectPPU(ed.host, ed.stageView.Manager(), before.ProjectPPU)
		}
		if before.ProjectDisplay != previousDisplay {
			ed.project.Settings.Display = before.ProjectDisplay
		}
		if before.ProjectPPU != previousPPU || before.ProjectDisplay != previousDisplay {
			if w, ok := workspaceAs[*settings_workspace.SettingsWorkspace](ed, settings_workspace.ID); ok {
				w.RequestReload()
			}
		}
		if cfg, ok := result["lighting"].(lighting.Config); ok {
			ed.stageView.SetLightingProfiles(cfg, true)
			ed.ContentPreviewer().LightingSaved()
		}
		ids, _ := result["ids"].([]string)
		if len(ids) > 0 {
			ed.events.OnContentAdded.Execute(ids)
		}
		if result["kind"] == "Terrain" && result["renamed"] == true {
			id := result["id"].(string)
			ed.events.OnContentRenamed.Execute(id)
			ed.events.OnContentRefreshed.Execute([]string{id})
		}
		if updated, _ := result["updated"].(bool); updated {
			id, _ := result["id"].(string)
			if result["kind"] == "Terrain" {
				// terrain.save retains the document ID in id for Stage links.
				id, _ = result["assetId"].(string)
			}
			if result["kind"] == "Mesh" {
				ed.events.OnContentRefreshed.Execute([]string{id})
				if cc, err := ed.Cache().Read(id); err == nil {
					editor_workspace.RefreshParticleMeshes(ed.host, cc)
				}
			}
			ed.events.OnContentChangesSaved.Execute(id)
			if materials, ok := result["updatedMaterials"].([]string); ok {
				if err := editor_workspace.RefreshStreamingMaterials(ed, materials); err != nil {
					result["warning"] = err.Error()
				}
			}
		}
		if result["packaging"] == true {
			ed.events.OnContentRefreshed.Execute(nil)
			return result, nil
		}
		if err := ed.project.PackageDebug(); err != nil {
			return nil, fmt.Errorf("content saved, refreshing debug assets: %w", err)
		}
		return result, nil
	})
	if err != nil {
		return nil, err
	}
	return v.(session.Args), nil
}

func (l *liveAdapter) Invoke(ctx context.Context, name string, args session.Args) (any, error) {
	// Rebuild status must be available while the replacement is loading Stage.
	if name == "actions.status" {
		return l.onEditorThread(ctx, func() (any, error) {
			id, _ := args["id"].(string)
			job, ok := l.ed.buildJobs.lookup(id)
			if !ok {
				return nil, errors.New("unknown or expired build job")
			}
			if err := l.authorize(job.action); err != nil {
				return nil, err
			}
			return job, nil
		})
	}
	if name == "playtest.results" {
		r, err := l.readPlaytest(ctx, args, false)
		return r.Data, err
	}
	if name == "vfx.gpu_profile" || name == "render.profile" {
		return l.profileGPU(ctx, args, name == "vfx.gpu_profile")
	}
	return l.main(ctx, func() (any, error) {
		ed := l.ed
		m := ed.stageView.Manager()
		switch name {
		case "editor.state":
			return l.workspaceState(), nil
		case "viewport.display", "viewport.configure":
			view := &ed.stageView
			state := automation.ViewportState{Configured: view.ViewportDisplay(), Saved: view.SavedViewportDisplay(), Lighting: view.IsLighting()}
			if name == "viewport.display" {
				return state, nil
			}
			if before, ok := args["before"].(automation.ViewportState); !ok || before != state {
				return nil, errors.New("viewport changed while script ran, inspect and retry")
			}
			display, ok := args["display"].(rendering.ViewportDisplay)
			if !ok {
				return nil, errors.New("invalid viewport display")
			}
			return true, view.SetViewportDisplay(display)
		case "render.virtualTextures":
			return virtual_texture_stats.Read(ed.host), nil
		case "render.gi_stats":
			return ed.stageView.ProbeStats(), nil
		case "render.capabilities":
			if len(args) != 0 {
				return nil, errors.New("render.capabilities takes no options")
			}
			return ed.host.Window.GpuInstance.PrimaryDevice().RayTracingCapabilities(), nil
		case "render.configure":
			if !reflect.DeepEqual(args["before"], ed.host.LightingProfiles) {
				return nil, errors.New("lighting changed while script ran, inspect and retry")
			}
			cfg, ok := args["lighting"].(lighting.Config)
			if !ok {
				return nil, errors.New("invalid lighting preview")
			}
			ed.stageView.SetLightingProfiles(cfg, false)
			if preview, ok := args["previewGI"].(*lighting.GIBake); ok && preview != nil {
				platform, _ := args["giPlatform"].(string)
				if ed.stageView.OnGIPreview != nil {
					ed.stageView.OnGIPreview(platform, preview)
				} else {
					p := cfg.Resolve(m.StageId(), platform)
					p.BakedGI.Enabled = true
					ed.stageView.PreviewLightingGI(p, cfg.BakeFor(m.StageId(), platform), preview, platform)
				}
			}
			return true, nil
		case "animation.current", "animation.preview":
			return l.invokeAnimation(name, args)
		case "motion.current", "motion.preview", "motion.workspace":
			return l.invokeMotion(name, args)
		case "terrain.current", "terrain.apply", "terrain.show", "terrain.preview", "terrain.review",
			"terrain.inspector", "terrain.set_tool", "terrain.tool_action", "terrain.trial",
			"terrain.accept", "terrain.discard", "terrain.view", "terrain.pick", "terrain.set_view":
			return l.invokeTerrain(ctx, name, args)
		case "vfx.current", "vfx.preview", "vfx.share", "vfx.context":
			return l.invokeVFX(name, args)
		case "material.current", "material.preview", "material.snapshot":
			return l.invokeMaterial(name, args)
		case "ui.current", "ui.apply", "ui.share":
			w, ok := ed.Workspace("ui")
			studio, available := w.(interface {
				StudioSnapshot() (automation.UIState, error)
				ApplyStudio(string, *authoring.StudioDocument, session.Args) error
			})
			if !ok || !available || ed.currentWorkspace != w {
				return nil, errors.New("open UI Studio first")
			}
			if name == "ui.current" {
				return studio.StudioSnapshot()
			}
			if name == "ui.share" {
				proposal, _ := args["proposal"].(automation.StudioProposal)
				review, ok := w.(interface {
					ShareStudio(automation.StudioProposal) error
				})
				if !ok || proposal.Document == nil {
					return nil, errors.New("UI review is unavailable")
				}
				if err := review.ShareStudio(proposal); err != nil {
					return nil, err
				}
				return session.Args{"name": proposal.Name, "revision": proposal.Document.Revision(), "path": proposal.Document.Path()}, nil
			}
			base, _ := args["base"].(string)
			doc, _ := args["document"].(*authoring.StudioDocument)
			data, _ := args["data"].(session.Args)
			suiteRevision, _ := args["suiteRevision"].(string)
			// The artist may have edited the source, sample or protections
			// since the calling script checked the private copy.
			current, err := studio.StudioSnapshot()
			if err != nil {
				return nil, err
			}
			if doc == nil || current.Document == nil || base != current.Document.Revision() || current.Document.ID() != doc.ID() || !reflect.DeepEqual(data, current.Data) {
				return nil, errors.New("UI Studio changed, refresh ui.current")
			}
			suite, err := automation.LoadStudioSuite(ed.ProjectFileSystem(), doc.ID())
			if err != nil {
				return nil, err
			}
			if suite.Revision != suiteRevision {
				return nil, errors.New("UI suite changed, refresh ui.current")
			}
			if err := authoring.CheckStudioProtections(current.Document.Source(), doc.Source(), suite.Protections); err != nil {
				return nil, err
			}
			if err := studio.ApplyStudio(base, doc, data); err != nil {
				return nil, err
			}
			return session.Args{"revision": doc.Revision(), "path": doc.Path()}, nil
		case "actions.definitions":
			return ed.Actions().Definitions(), nil
		case "actions.list":
			q, _ := args["query"].(string)
			return ed.Actions().Search(q), nil
		case "selection":
			return stageEntityIDs(m.Selection()), nil
		case "navigation.overlay", "navigation.overlay_status":
			if ed.currentWorkspace == nil || ed.currentWorkspace.ID() != "stage" {
				return nil, errors.New("open the Stage workspace for navigation diagnostics")
			}
			if name == "navigation.overlay_status" {
				return ed.stageView.Navigation.Inspect(ed.stageView.OnNavigationPanel), nil
			}
			return ed.stageView.Navigation.Apply(args, ed.stageView.OnNavigationPanel)
		case "viewport.gi_probes", "viewport.gi_status":
			return ed.probeViewport(ctx, name, args)
		case "viewport.camera_status":
			if len(args) != 0 {
				return nil, errors.New("viewport.camera_status takes no options")
			}
			return l.cameraPreviewStatus()
		case "viewport.camera":
			if ed.currentWorkspace == nil || ed.currentWorkspace.ID() != "stage" {
				return nil, errors.New("open the Stage workspace before pinning a preview")
			}
			if preset, ok := args["preset"].(string); ok && len(args) == 1 {
				w, h, err := ed.project.Settings.PreviewSize(preset, 1280, 720)
				if err != nil {
					return nil, err
				}
				if !ed.stageView.PinCameraPreview(w, h) {
					return nil, errors.New("preset outside camera preview size limits")
				}
				return true, nil
			}
			var size struct{ Width, Height int }
			data, err := json.Marshal(args)
			if err != nil || json.Unmarshal(data, &size) != nil || len(args) > 0 && (len(args) != 2 || size.Width == 0 || size.Height == 0) {
				return nil, errors.New("provide width and height, or {} to unpin")
			}
			if !ed.stageView.PinCameraPreview(size.Width, size.Height) {
				return nil, errors.New("width and height must be in 64..4096")
			}
			return true, nil
		case "viewport.mode":
			mode, _ := args["mode"].(string)
			kind, _ := ed.stageView.ActiveViewportKind()
			view := ed.stageView.ViewportRenderView(kind)
			if view == nil {
				return nil, errors.New("open the stage viewport first")
			}
			modes := map[string]rendering.RenderViewMode{"normal": rendering.RenderViewModeNormal, "wireframe": rendering.RenderViewModeWireframe, "unlit": rendering.RenderViewModeUnlit, "profile": rendering.RenderViewModeProfile}
			m, ok := modes[mode]
			if !ok {
				return nil, errors.New("choose normal, wireframe, unlit or profile")
			}
			view.SetViewMode(m)
			return mode, nil
		case "viewport.pick", "viewport.pick_all":
			var pt struct{ X, Y matrix.Float }
			data, _ := json.Marshal(args)
			if err := json.Unmarshal(data, &pt); err != nil {
				return nil, err
			}
			point := matrix.NewVec2(pt.X, pt.Y)
			if name == "viewport.pick_all" {
				if ed.currentWorkspace == nil || ed.currentWorkspace.ID() != "stage" || ed.stageView.Camera().Camera() == nil {
					return nil, errors.New("open the stage viewport first")
				}
				size := ed.stageView.ViewportSize()
				if args["x"] == nil || args["y"] == nil || point.X() < 0 || point.Y() < 0 || point.X() >= size.X() || point.Y() >= size.Y() {
					return nil, errors.New("provide x and y inside the active Stage viewport")
				}
				hits, ok := ed.stageView.PicksAtViewportPoint(point)
				if !ok {
					return nil, errors.New("picking target not ready, retry after a frame")
				}
				result := make([]session.Args, len(hits))
				for i, e := range hits {
					result[i] = session.Args{"name": e.Name(), "id": e.StageData.Description.Id}
				}
				return result, nil
			}
			id, ok := ed.stageView.PickIDAtViewportPoint(point)
			if !ok {
				return nil, errors.New("picking target not ready, retry after a frame")
			}
			e, ok := m.EntityByPickID(id)
			if !ok {
				return nil, nil
			}
			return session.Args{"name": e.Name(), "id": e.StageData.Description.Id}, nil
		case "actions.run", "actions.can_run", "history.undo", "history.redo":
			id, _ := args["id"].(string)
			if name == "history.undo" {
				id = string(ActionEditorUndo)
			}
			if name == "history.redo" {
				id = string(ActionEditorRedo)
			}
			req := editor_action.Request{ID: editor_action.ActionID(id), Params: args["params"], Source: editor_action.SourceMCP}
			if err := l.authorize(req.ID); err != nil {
				return nil, err
			}
			if name == "actions.can_run" {
				return ed.Actions().CanRun(req), nil
			}
			switch req.ID {
			case ActionEditorRebuildPlugins, ActionMeshTerrainSave, ActionMeshTerrainSaveAs, ActionMeshTerrainCompile, ActionMeshTerrainPublish:
				if err := mcp.BeginCommit(ctx); err != nil {
					return nil, err
				}
			}
			r := ed.Actions().Run(req)
			if !r.OK {
				return nil, errors.New(r.Error)
			}
			return r, nil
		}
		return nil, fmt.Errorf("unknown editor operation %q", name)
	})
}
func (l *liveAdapter) effectivePermissions() automation.Permissions {
	p := l.permissions
	cfg := l.ed.settings.MCP
	p.Save = p.Save && cfg.AllowSave
	p.Build = p.Build && cfg.AllowBuild
	p.Launch = p.Launch && cfg.AllowLaunch
	p.PluginRebuild = p.PluginRebuild && cfg.AllowPluginRebuild
	return p
}

func (l *liveAdapter) authorize(id editor_action.ActionID) error {
	p := l.effectivePermissions()
	required, ok := actionAccess(id)
	if !ok {
		return fmt.Errorf("action %q unavailable through automation", id)
	}
	if required.PluginRebuild && !p.PluginRebuild {
		return errors.New("pluginRebuild permission required")
	}
	if required.Launch && !p.Launch {
		return errors.New("launch permission required")
	}
	if required.Build && !p.Build {
		return errors.New("build permission required")
	}
	if required.Save && !p.Save {
		if strings.HasPrefix(string(id), "editor.openWorkspace.") {
			return errors.New("changing workspaces can save settings, save permission required")
		}
		return errors.New("save permission required")
	}
	return nil
}

// actionAccess is the shared allowlist for authorization and help. Never
// infer permission to invoke an action from its presence in the registry.
func actionAccess(id editor_action.ActionID) (automation.Permissions, bool) {
	// Build actions also save the current stage before compiling.
	switch id {
	case ActionEditorRebuildPlugins:
		return automation.Permissions{PluginRebuild: true, Build: true, Launch: true}, true
	case ActionEditorBuildAndOpen, ActionEditorBuildAndRun, ActionEditorBuildAndRunDebug, ActionEditorBuildAndRunRelease, ActionEditorRunCurrentStage, ActionEditorRunPlaytest:
		return automation.Permissions{Launch: true, Build: true, Save: true}, true
	case ActionEditorBuild, ActionEditorBuildDebug, ActionEditorBuildRelease, ActionEditorBuildWeb:
		return automation.Permissions{Build: true, Save: true}, true
	case ActionMeshTerrainSave, ActionMeshTerrainSaveAs, ActionMeshTerrainCompile, ActionMeshTerrainPublish,
		ActionEditorSaveAll, ActionEditorSaveStage, ActionVFXSave, "animation.saveClip", "stage.animateSelection", ActionStageCreateTemplate, ActionStageSetGridVisible, ActionEditorOpenWorkspace:
		return automation.Permissions{Save: true}, true
	case ActionStageLivePreview, ActionStageStopPreview, ActionStagePreviewStatus, ActionStageCopyCamera, ActionStagePreviewGuides, ActionStagePlayNavigation, ActionStageAudioMonitor, ActionStageCloseAudioMonitor, ActionStagePreviewTexture, ActionStageCloseTexturePreview:
		return automation.Permissions{}, true
	case ActionEditorUndo, ActionEditorRedo, ActionEditorOpenPalette,
		ActionStageSpawnEntity, ActionStageSpawnLight, ActionStageSpawnCamera, ActionStageSpawnPrimitive,
		ActionStageSpawnSound, ActionStageSpawnMusic, ActionStagePreviewAudio, ActionStageStopAudio,
		ActionStageSpawnReference, ActionStageCheckReferences,
		ActionStageFitBox,
		ActionStageSpawnCube, ActionStageSpawnSphere, ActionStageSpawnPlane, ActionStageSpawnCapsule, ActionStageSpawnCylinder, ActionStageSpawnCone, ActionStageSpawnArrow,
		ActionStageSelectAll, ActionStageClearSelection, ActionStageSelectByID, ActionStageDeleteSelection, ActionStageDuplicate, ActionStageCopySelection, ActionStagePasteSelection, ActionStageCutSelection, ActionStageRemoveFromParent,
		ActionStageOrientView, ActionStageSetTransformSpace,
		ActionStageToggleViewportLayout, ActionStageToggleContentPanel, ActionStageToggleHierarchyPanel, ActionStageToggleDetailsPanel,
		ActionStageRenameActor, ActionStageFocusSelection, ActionStageAlignWithView, ActionStageTransformMove, ActionStageTransformRotate, ActionStageTransformScale,
		ActionStageWireframeMove, ActionStageWireframeRotate, ActionStageWireframeScale:
		return automation.Permissions{}, true
	default:
		if strings.HasPrefix(string(id), "editor.openWorkspace.") {
			return automation.Permissions{Save: true}, true
		}
		return automation.Permissions{}, false
	}
}

// ActionHelp reads definitions under the registry lock. Dynamic availability
// (selection, busy state, workspace) still requires actions.can_run.
func (l *liveAdapter) ActionHelp(query string) []session.Args {
	var topics []session.Args
	if l.ed.actions == nil {
		return nil
	}
	query = strings.TrimPrefix(query, "actions.run.")
	for _, def := range l.ed.actions.Definitions() {
		id := string(def.ID)
		if !strings.EqualFold(query, id) && !strings.EqualFold(query, def.Label) && !slices.Contains(def.Tags, query) {
			continue
		}
		p, ok := actionAccess(def.ID)
		if !ok {
			continue
		}
		requires := []string{"actions"}
		if p.Save {
			requires = append(requires, "save")
		}
		if p.Build {
			requires = append(requires, "build")
		}
		if p.Launch {
			requires = append(requires, "launch")
		}
		if p.PluginRebuild {
			requires = append(requires, "pluginRebuild")
		}
		topics = append(topics, session.Args{
			"name": id, "description": def.Description, "parameters": def.Parameters,
			"undoable": def.UndoPolicy != editor_action.UndoPolicyNone, "async": p.Build,
			"defaultParams": def.DefaultParams, "requiredWorkspace": def.RequiredWorkspace,
			"requires": requires, "example": fmt.Sprintf("return actions.can_run(%q,kaiju.params())", id),
		})
	}
	return topics
}

func (l *liveAdapter) Capture(ctx context.Context, a session.Args) (mcp.Result, error) {
	ed := l.ed
	if a["variation"] != nil {
		return mcp.Result{}, errors.New("render a private variation in a headless session or accept it before capturing the editor")
	}
	target, _ := a["target"].(string)
	if target == "playtest" {
		return l.readPlaytest(ctx, a, true)
	}
	if target == "camera_preview" {
		return l.captureCameraPreview(ctx, a)
	}
	if target == "terrain" {
		return l.captureTerrain(ctx, a)
	}
	if target == "vfx" {
		return l.captureVFX(ctx, a)
	}
	if target == "studio" {
		return l.captureMaterial(ctx, a)
	}
	if target == "" || target == "editor" || target == "window" {
		return aidriver.Capture(ctx, ed.host, a)
	}
	if target != "viewport" {
		return mcp.Result{}, errors.New("choose editor, viewport, camera_preview, terrain, ui, studio, vfx or playtest")
	}
	if a["settle"] == nil {
		a["settle"] = 3
	}
	a["target"] = "window"
	r, err := aidriver.Capture(ctx, ed.host, a)
	if err != nil {
		return r, err
	}
	img, err := png.Decode(bytes.NewReader(r.PNG))
	if err != nil {
		return mcp.Result{}, err
	}
	box, err := l.main(ctx, func() (any, error) {
		if ed.currentWorkspace == nil || (ed.currentWorkspace.ID() != "stage" && ed.currentWorkspace.ID() != "lighting" && ed.currentWorkspace.ID() != "animation") {
			return nil, errors.New("open the Stage, Lighting or Animation workspace first")
		}
		x, y, w, h := ed.stageView.ViewportRect()
		if w <= 0 || h <= 0 {
			return nil, fmt.Errorf("%s capture area is empty", target)
		}
		sx := float32(img.Bounds().Dx()) / float32(ed.host.Window.Width())
		sy := float32(img.Bounds().Dy()) / float32(ed.host.Window.Height())
		return image.Rect(int(x*sx), int(y*sy), int((x+w)*sx), int((y+h)*sy)).Intersect(img.Bounds()), nil
	})
	if err != nil {
		return mcp.Result{}, err
	}
	rect := box.(image.Rectangle)
	if rect.Empty() {
		return mcp.Result{}, errors.New("requested area is outside the captured frame")
	}
	crop := img.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(rect)
	var buf bytes.Buffer
	if err := png.Encode(&buf, crop); err != nil {
		return mcp.Result{}, err
	}
	r.PNG = buf.Bytes()
	meta := r.Data.(session.Args)
	meta["target"] = target
	meta["width"] = rect.Dx()
	meta["height"] = rect.Dy()
	return r, nil
}
