package common_workspace

import (
	theme "kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Collection bridges a markup viewport and Kaiju's native VirtualList. Both
// the single-column region list and the wrapping palette bind only visible
// rows. Delegates read the CURRENT index on click, even after a quick scroll.
type Collection struct {
	list        *ui.VirtualList
	viewport    *ui.UI
	cards       map[*ui.UI]*card
	count       int
	size        matrix.Vec2
	scale       float32
	lastScroll  float32
	reveal      int
	pending     bool
	grid        bool
	item        func(int) CollectionItem
	click, drag func(int)
}
type CollectionItem struct {
	Name     string
	Selected bool
	Texture  *rendering.Texture
	UV       matrix.Vec4
}
type card struct {
	index    int
	label    *ui.Label
	image    *ui.Panel
	selected bool
}

func NewCollection(man *ui.Manager, viewport *ui.UI, grid bool, item func(int) CollectionItem, click, drag func(int)) *Collection {
	v := &Collection{viewport: viewport, cards: map[*ui.UI]*card{}, grid: grid, item: item, click: click, drag: drag}
	v.list = man.Add().ToVirtualList()
	v.list.Init()
	v.list.Base().Layout().SetPositioning(ui.PositioningAbsolute)
	viewport.ToPanel().AddChild(v.list.Base())
	v.list.ReserveVerticalScrollbar()
	v.list.SetOverscan(2)
	v.list.SetDelegate(v)
	v.Resize()
	return v
}

func (v *Collection) Resize() {
	// A direct scroll may only move the panel transform, skipping layout.
	if scroll := v.Scroll(); scroll != v.lastScroll {
		v.lastScroll = scroll
		v.list.Base().SetDirty(ui.DirtyTypeLayout)
	}
	// Wait for the first real layout. Before this the panel still clamps all
	// scroll requests to zero, including a related-asset jump to the last row.
	if v.pending && v.list.Base().ToPanel().MaxScroll()[1] > 0 {
		v.list.ScrollToIndex(v.reveal, ui.VirtualAlignNearest)
		v.pending = false
	}
	size := v.viewport.Layout().PixelSize()
	scale := v.viewport.Host().Window.UIScale()
	if size[0] < 2 || size[1] < 2 || size == v.size && scale == v.scale {
		return
	}
	v.size, v.scale = size, scale
	v.list.Base().Layout().Scale(size[0], size[1])
	if v.grid {
		v.list.SetLayout(ui.NewFixedGridLayout(80*scale, 66*scale, 4*scale, 4*scale))
	} else {
		v.list.SetFixedRowHeight(26 * scale)
	}
	// Grid wrapping can reposition a cell without changing its index.
	v.list.ReloadData()
}

func (v *Collection) Reload(count int) {
	if count != v.count {
		v.pending = false
		v.count = count
		v.list.ReloadData()
	} else {
		v.list.RefreshVisible()
	}
}
func (v *Collection) Reveal(index int)    { v.reveal, v.pending = index, true }
func (v *Collection) Scroll() float32     { return v.list.Base().ToPanel().ScrollY() }
func (v *Collection) SetScroll(y float32) { v.list.Base().ToPanel().SetScrollY(y) }
func (v *Collection) RowCount() int       { return v.count }
func (v *Collection) CreateRow(man *ui.Manager) *ui.UI {
	c := &card{index: -1}
	p := man.Add().ToPanel()
	p.Init(nil, ui.ElementTypePanel)
	p.DontFitContent()
	p.SetOverflow(ui.OverflowHidden)
	row := p.Base()
	v.cards[row] = c
	if v.grid {
		c.image = man.Add().ToPanel()
		c.image.Init(nil, ui.ElementTypePanel)
		c.image.DontFitContent()
		c.image.AllowClickThrough()
		c.image.SetUseBlending(true)
		c.image.Base().Layout().SetPositioning(ui.PositioningAbsolute)
		p.AddChild(c.image.Base())
	}
	c.label = man.Add().ToLabel()
	c.label.Init(" ")
	c.label.SetBaseline(rendering.FontBaselineCenter)
	c.label.SetJustify(rendering.FontJustifyCenter)
	c.label.SetWrap(false)
	c.label.SetTextOverflowEllipsis(true)
	c.label.Base().Layout().SetPositioning(ui.PositioningAbsolute)
	p.AddChild(c.label.Base())
	row.AddEvent(ui.EventTypeClick, func() {
		if c.index >= 0 && c.index < v.count {
			v.click(c.index)
		}
	})
	if v.drag != nil {
		row.AddEvent(ui.EventTypeDragStart, func() {
			if c.index >= 0 && c.index < v.count {
				v.drag(c.index)
			}
		})
	}
	row.AddEvent(ui.EventTypeEnter, func() {
		if !c.selected {
			p.SetColor(theme.Hover)
		}
	})
	row.AddEvent(ui.EventTypeExit, func() {
		if !c.selected {
			p.SetColor(theme.Panel)
		}
	})
	return row
}
func (v *Collection) BindRow(i int, row *ui.UI) {
	c := v.cards[row]
	c.index = i
	data := v.item(i)
	c.selected = data.Selected
	bg, fg := theme.Panel, theme.Text
	if data.Selected {
		bg, fg = theme.Selected, theme.Hot
	}
	row.ToPanel().SetColor(bg)
	w, h, top := max(v.size[0]-18*v.scale, 1), 26*v.scale, float32(0)
	if v.grid {
		w, h, top = 80*v.scale, 66*v.scale, 46*v.scale
		c.image.Base().SetVisibility(data.Texture != nil)
		if tex := data.Texture; tex != nil {
			if c.image.Background() != tex {
				c.image.SetBackground(tex)
				c.image.SetColor(matrix.ColorWhite())
			}
			c.image.Base().ShaderData().BorderLen = matrix.Vec2{}
			c.image.Base().ShaderData().UVs = data.UV
			x, y := float32(tex.Width)*data.UV[2], float32(tex.Height)*data.UV[3]
			factor := 42 * v.scale / max(1, x, y)
			c.image.Base().Layout().Scale(x*factor, y*factor)
			c.image.Base().Layout().SetOffset((w-x*factor)/2, (top-y*factor)/2)
		}
	}
	row.Layout().Scale(w, h)
	c.label.Base().Layout().SetOffset(0, top)
	c.label.Base().Layout().Scale(w, h-top)
	c.label.SetMaxWidth(max(1, w-4*v.scale))
	c.label.SetFontSize(12 * v.scale)
	c.label.SetColor(fg)
	c.label.SetBGColor(bg)
	c.label.SetText(data.Name)
}
func (v *Collection) UnbindRow(_ int, row *ui.UI) { v.cards[row].index = -1 }
