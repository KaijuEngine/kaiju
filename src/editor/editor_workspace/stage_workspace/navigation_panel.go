package stage_workspace

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/editor/navpreview"
	"kaijuengine.com/engine/navdebug"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

// The panel edits session display options. Authored changes still go through
// the normal component inspector, including its history and template support.
type navigationPanel struct {
	Document                   *document.Document
	w                          *StageWorkspace
	options                    navdebug.Options
	shown                      navdebug.Options
	displayed                  bool
	pages                      []navPage
	profiles                   []string
	open, small, wide, probing bool
	message                    string
	activeTab                  string
}

type navOption struct {
	Key, Name, Help string
	value           *bool
}
type navPage struct {
	Name, Title, Help string
	Rows              [][2]navOption
}

func navigationPages(o *navdebug.Options, m *localization.Messages) []navPage {
	return []navPage{
		{"Surfaces", m.Label("editor.stage.surfaces", "Surfaces"), m.Label("editor.stage.surfacesHelp", "Inspect baked geometry, blockers and paths."), [][2]navOption{
			{{"Walk", m.Label("editor.stage.walkable", "Walkable"), m.Label("editor.stage.walkableHelp", "Green surfaces support walking."), &o.Walk}, {"Swim", m.Label("editor.stage.swim", "Swimming"), m.Label("editor.stage.swimHelp", "Blue surfaces support swimming."), &o.Swim}},
			{{"Edges", m.Label("editor.stage.edges", "Edges"), m.Label("editor.stage.edgesHelp", "Show polygon boundaries."), &o.Edges}, {"Paths", m.Label("editor.stage.paths", "Paths"), m.Label("editor.stage.pathsHelp", "Show path probes and agent paths."), &o.Paths}},
			{{"Cuts", m.Label("editor.stage.cuts", "Static cuts"), m.Label("editor.stage.cutsHelp", "Red boxes permanently remove geometry from the bake."), &o.Cuts}, {"Silhouettes", m.Label("editor.stage.silhouettes", "Silhouettes"), m.Label("editor.stage.silhouettesHelp", "Show dynamic obstacles and their current blocking state."), &o.Silhouettes}},
			{{"Tiles", m.Label("editor.stage.tiles", "Tiles"), m.Label("editor.stage.tilesHelp", "Show navigation tile boundaries."), &o.Tiles}, {"Dirty", m.Label("editor.stage.dirty", "Dirty tiles"), m.Label("editor.stage.dirtyHelp", "Show layers awaiting reconstruction."), &o.Dirty}},
		}},
		{"Planner", m.Label("editor.stage.planner", "Planner"), m.Label("editor.stage.plannerHelp", "Inspect planning, agent movement and connectivity."), [][2]navOption{
			{{"Agents", m.Label("editor.stage.agents", "Agents"), m.Label("editor.stage.agentsHelp", "Show agent positions."), &o.Agents}, {"Clearance", m.Label("editor.stage.clearance", "Clearance"), m.Label("editor.stage.clearanceHelp", "Show agent radii and standing heights."), &o.Clearance}},
			{{"Avoidance", m.Label("editor.stage.avoid", "Avoidance"), m.Label("editor.stage.avoidHelp", "Show steering and avoidance vectors for moving agents."), &o.Avoidance}, {"Nodes", m.Label("editor.stage.nodes", "Search nodes"), m.Label("editor.stage.nodesHelp", "Show nodes visited during path search."), &o.Nodes}},
			{{"Regions", m.Label("editor.stage.regions", "Regions"), m.Label("editor.stage.regionsHelp", "Color navigation regions."), &o.Regions}, {"Portals", m.Label("editor.stage.portals", "Portals"), m.Label("editor.stage.portalsHelp", "Show crossings between tiles."), &o.Portals}},
			{{"Connectivity", m.Label("editor.stage.connections", "Connectivity"), m.Label("editor.stage.connectionsHelp", "Show the polygon connectivity graph."), &o.Connectivity}, {"Sectors", m.Label("editor.stage.sectors", "Sectors"), m.Label("editor.stage.sectorsHelp", "Show streaming sector boundaries."), &o.Sectors}},
		}},
		{"Baker", m.Label("editor.stage.baker", "Baker"), m.Label("editor.stage.bakerHelp", "Inspect intermediate Recast and Detour data."), [][2]navOption{
			{{"Heightfield", m.Label("editor.stage.heightfield", "Heightfield"), m.Label("editor.stage.heightHelp", "Show rasterized spans."), &o.Heightfield}, {"Compact", m.Label("editor.stage.spans", "Compact spans"), m.Label("editor.stage.spansHelp", "Inspect the compact heightfield."), &o.Compact}},
			{{"Contours", m.Label("editor.stage.contours", "Contours"), m.Label("editor.stage.contoursHelp", "Show region contours."), &o.Contours}, {"Detail", m.Label("editor.stage.detailMesh", "Detail mesh"), m.Label("editor.stage.detailMeshHelp", "Inspect surface triangulation."), &o.Detail}},
			{{"TileCache", m.Label("editor.stage.cache", "Tile cache"), m.Label("editor.stage.cacheHelp", "Inspect cached tile layers."), &o.TileCache}, {"BVTree", m.Label("editor.stage.tree", "Bounds tree"), m.Label("editor.stage.treeHelp", "Show Detour bounding volume nodes."), &o.BVTree}},
		}},
	}
}

func (p *navigationPanel) el(id string) *document.Element {
	e, _ := p.Document.GetElementById(id)
	return e
}

func (p *navigationPanel) init(w *StageWorkspace) error {
	p.w = w
	p.pages = navigationPages(&p.options, w.Host.Messages)
	c := &w.stageView.Navigation
	doc, err := markup.DocumentFromHTMLAsset(&w.UiMan, "editor/ui/workspace/stage_navigation.go.html", p.pages, map[string]func(*document.Element){
		"close":    func(*document.Element) { w.hideNavigation() },
		"minimize": func(*document.Element) { p.layout(!p.small) },
		"play":     func(*document.Element) { w.ToggleLiveNavigation() },
		"bake":     func(*document.Element) { p.message = ""; c.Bake(false) },
		"rebuild":  func(*document.Element) { p.message = ""; c.Bake(true) },
		"clear":    func(*document.Element) { p.message = ""; c.Clear() },
		"probe": func(*document.Element) {
			o := c.State().Options
			o.Visible, o.Paths = true, true
			if err := c.Configure(o); err != nil {
				p.message = err.Error()
				return
			}
			c.BeginProbe()
		},
		"clearProbe": func(*document.Element) { c.ClearProbe(); p.message = "" },
		"edit":       p.edit,
		"range":      p.editRange,
		"tab":        func(e *document.Element) { p.tab(e.Attribute("data-page")) },
	})
	if err != nil {
		return err
	}
	p.Document = doc
	editor_theme.StyleNativeControls(doc)
	p.tab("0")
	doc.Deactivate()
	return nil
}

func (p *navigationPanel) destroy() {
	if p.Document != nil {
		p.Document.Destroy()
	}
	*p = navigationPanel{}
}

func (p *navigationPanel) tab(active string) {
	for i := range p.pages {
		id := strconv.Itoa(i)
		page, button := p.el("navPage"+id), p.el("navTab"+id)
		if active == id {
			p.activeTab = strings.ToLower(p.pages[i].Name)
			p.Document.SetElementClasses(page, "section")
			p.Document.SetElementClasses(button, "active")
		} else {
			p.Document.SetElementClasses(page, "section", "hidden")
			p.Document.SetElementClasses(button)
		}
	}
}

func (p *navigationPanel) control(open *bool, tab string, collapsed *bool) navpreview.PanelState {
	if open != nil {
		p.show(*open)
	}
	if tab != "" {
		for i, page := range p.pages {
			if strings.EqualFold(tab, page.Name) {
				p.tab(strconv.Itoa(i))
				break
			}
		}
	}
	if collapsed != nil {
		p.layout(*collapsed)
	}
	return navpreview.PanelState{Open: p.open, Tab: p.activeTab, Collapsed: p.small}
}

func (p *navigationPanel) layout(small bool) {
	p.small, p.wide = small, p.w.hideDetails || p.w.maximized
	classes := []string{}
	if p.wide {
		classes = append(classes, "wide")
	}
	glyph := "\uE5CE"
	if p.small {
		classes = append(classes, "small")
		glyph = "\uE5CF"
		p.Document.SetElementClasses(p.el("navBody"), "section", "hidden")
	} else {
		p.Document.SetElementClasses(p.el("navBody"), "section")
	}
	p.el("navMinimize").UI.ToButton().Label().SetText(glyph)
	p.Document.SetElementClasses(p.el("navPanel"), classes...)
	p.el("navPanel").UIPanel.SetScrollY(0)
}

func (p *navigationPanel) show(open bool) {
	if p.open == open {
		return
	}
	p.open = open
	p.message = ""
	if !open {
		p.Document.Deactivate()
		return
	}
	p.w.closeViewMenu()
	p.w.DisplayPanel.Close()
	p.Document.Activate()
	p.layout(false)
	p.displayed = false
	p.refresh(p.w.stageView.Navigation.State())
	p.Document.MarkDirty()
}

func (w *StageWorkspace) toggleNavigation() {
	if w.NavigationPanel.open {
		w.hideNavigation()
		return
	}
	o := w.stageView.Navigation.State().Options
	o.Visible = true
	err := w.stageView.Navigation.Configure(o)
	w.NavigationPanel.show(true)
	if err != nil {
		w.NavigationPanel.message = err.Error()
	}
}

func (w *StageWorkspace) hideNavigation() {
	w.NavigationPanel.show(false)
	if w.stageView != nil {
		w.stageView.Navigation.Hide()
		if w.NavigationPanel.probing {
			w.stageView.StopInteractiveTool()
		}
	}
}

func (p *navigationPanel) apply() {
	p.message = ""
	if err := p.w.stageView.Navigation.Configure(p.options); err != nil {
		p.message = err.Error()
	}
}

func (p *navigationPanel) edit(e *document.Element) {
	p.options = p.w.stageView.Navigation.State().Options
	switch id := e.Attribute("id"); id {
	case "navProfile":
		p.options.Profile = e.UI.ToSelect().Value()
	case "navXRay":
		p.options.XRay = e.UI.ToCheckbox().IsChecked()
	default:
		for _, page := range p.pages {
			for _, row := range page.Rows {
				for _, opt := range row {
					if id == "nav"+opt.Key {
						*opt.value = e.UI.ToCheckbox().IsChecked()
					}
				}
			}
		}
	}
	p.apply()
}

func (p *navigationPanel) editRange(*document.Element) {
	read := func(id string) (float64, error) {
		return strconv.ParseFloat(strings.ReplaceAll(p.el(id).UI.ToInput().Text(), ",", "."), 32)
	}
	lo, e1 := read("navMinY")
	hi, e2 := read("navMaxY")
	if e1 != nil || e2 != nil || lo >= hi && (lo != 0 || hi != 0) {
		p.message = p.w.messages().Label("editor.stage.bounds", "Set Min Y below Max Y, or both to 0.")
		return
	}
	p.options = p.w.stageView.Navigation.State().Options
	p.options.MinY, p.options.MaxY = float32(lo), float32(hi)
	p.apply()
}

func (p *navigationPanel) refresh(s navpreview.State) {
	// A checkbox changes on click, then delivers its queued change event
	// on the next UI update. Only sync controls when the source changes.
	if !p.displayed || p.shown != s.Options || !slices.Equal(s.Profiles, p.profiles) {
		p.refreshControls(s)
		p.displayed = true
		p.shown = s.Options
	}
	p.refreshLabels(s)
}

func (p *navigationPanel) refreshControls(s navpreview.State) {
	p.options = s.Options
	profile := p.el("navProfile").UI.ToSelect()
	if !slices.Equal(s.Profiles, p.profiles) {
		p.profiles = slices.Clone(s.Profiles)
		profile.ClearOptions()
		for _, name := range p.profiles {
			profile.AddOption(name, name)
		}
	}
	if len(p.profiles) > 0 && profile.Value() != p.options.Profile {
		profile.PickOptionWithoutEvent(max(0, slices.Index(p.profiles, p.options.Profile)))
	}
	p.el("navXRay").UI.ToCheckbox().SetCheckedWithoutEvent(p.options.XRay)
	for _, page := range p.pages {
		for _, row := range page.Rows {
			for _, opt := range row {
				p.el("nav" + opt.Key).UI.ToCheckbox().SetCheckedWithoutEvent(*opt.value)
			}
		}
	}
	low, high := p.el("navMinY").UI.ToInput(), p.el("navMaxY").UI.ToInput()
	if !low.IsFocused() && !high.IsFocused() {
		low.SetTextWithoutEvent(strconv.FormatFloat(float64(p.options.MinY), 'f', -1, 32))
		high.SetTextWithoutEvent(strconv.FormatFloat(float64(p.options.MaxY), 'f', -1, 32))
	}
}

func (p *navigationPanel) refreshLabels(s navpreview.State) {
	status := fmt.Sprintf("%s · %s %d", navStatusLabel(p.w.messages(), s.Status), p.w.messages().Label("editor.stage.tiles", "Tiles"), s.Tiles)
	if s.PendingLayers > 0 {
		status += fmt.Sprintf(" · %s %d", p.w.messages().Label("editor.stage.dirtyLayers", "Dirty layers"), s.PendingLayers)
	}
	if s.Truncated {
		status = p.w.messages().Label("editor.stage.limit", "Display limit reached · narrow the view")
	}
	if s.Error != "" {
		status = navStatusLabel(p.w.messages(), s.Error)
	}
	if p.message != "" {
		status = navStatusLabel(p.w.messages(), p.message)
	}
	p.el("navState").InnerLabel().SetText(status)
	path := p.w.messages().Label("editor.stage.probeMesh", "Probe a path on the mesh")
	switch {
	case s.Picking && s.Start == nil:
		path = p.w.messages().Label("editor.stage.clickStart", "Click the start point · Esc to stop")
	case s.Picking:
		path = p.w.messages().Label("editor.stage.clickDestination", "Click the destination · Esc to stop")
	case s.PathStatus == "blocked":
		path = fmt.Sprintf("%s · %s %.2f m", p.w.messages().Label("editor.stage.blocked", "Blocked"), p.w.messages().Label("editor.stage.reachable", "Reachable"), s.Distance)
	case s.PathStatus == "unreachable":
		path = p.w.messages().Label("editor.stage.unreachable", "Destination unreachable")
	case s.PathStatus != "":
		path = fmt.Sprintf("%s · %s · %.2f m", p.w.messages().Label("editor.stage.path", "Path"), navStatusLabel(p.w.messages(), s.PathStatus), s.Distance)
	}
	p.el("navPath").InnerLabel().SetText(path)
	play := p.el("navPlay")
	if enabled := p.w.LiveNavigationEnabled(); play.HasClass("active") != enabled {
		if enabled {
			p.Document.SetElementClasses(play, "active")
		} else {
			p.Document.SetElementClasses(play)
		}
	}
	p.el("navPlayStatus").InnerLabel().SetText(p.w.LiveNavigationLabel())
}

func (p *navigationPanel) intercepts() bool {
	w := p.w
	if p.probing && w.Host.Window.Keyboard.KeyDown(hid.KeyboardKeyEscape) {
		w.stageView.StopInteractiveTool()
		return true
	}
	return p.open && !w.stageView.IsFlyCameraInputActive() && (w.overViewControl(p.el("navPanel")) || p.el("navProfile").UI.ToSelect().IsOpen())
}

func (p *navigationPanel) update() {
	w := p.w
	v := w.stageView
	c := &v.Navigation
	if c.State().Options.Visible {
		c.Update(w.Host, v.Manager().Snapshot, w.ed.Cache().NavigationReader(w.ed.ProjectFileSystem()))
	}
	s := c.State()
	if p.probing && !s.Picking {
		v.StopInteractiveTool()
	}
	if !p.probing && s.Picking {
		if !v.BeginInteractiveTool(p) {
			c.ClearProbe()
			p.message = p.w.messages().Label("editor.stage.finishTool", "Finish the current viewport tool first.")
		} else {
			p.probing = true
			p.message = ""
		}
	}
	if p.open {
		if p.wide != (w.hideDetails || w.maximized) {
			p.layout(p.small)
		}
		p.refresh(s)
	}
}

func (p *navigationPanel) ViewportToolLabel() string {
	return p.w.messages().Label("editor.stage.probe", "Probe path")
}
func (p *navigationPanel) StopViewportTool() {
	p.probing = false
	c := &p.w.stageView.Navigation
	if c.State().Picking {
		c.ClearProbe()
	}
}

func (p *navigationPanel) UpdateViewportTool(view *editor_stage_view.StageView) bool {
	win := view.WorkspaceHost().Window
	if win.Mouse.Pressed(hid.MouseButtonLeft) && !win.Keyboard.HasAlt() {
		ray := view.Camera().RayCast(&win.Mouse)
		cam := view.Camera().Camera()
		near := matrix.Float(cam.NearPlane())
		ray.Origin = ray.Point(near)
		p.message = ""
		if !view.Navigation.PickRay(ray.Origin, ray.Direction) {
			hit, e := transform_tools.RaycastStageSurface(view.Manager(), ray, matrix.Float(cam.FarPlane())-near)
			o := view.Navigation.State().Options
			if e != nil && (o.MinY == o.MaxY || (float32(hit[1]) >= o.MinY && float32(hit[1]) <= o.MaxY)) {
				view.Navigation.Pick(hit)
			} else {
				p.message = p.w.messages().Label("editor.stage.clickSurface", "Click a navigation or Stage surface.")
			}
		}
	}
	return true
}
