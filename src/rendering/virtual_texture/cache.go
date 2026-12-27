package virtual_texture

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
)

type Stats struct {
	Resident int `json:"resident"`
	Capacity int `json:"capacity"`
	Pending  int `json:"pending"`
	Loaded   int `json:"loaded"` // cumulative, including initially pinned pages
	Evicted  int `json:"evicted"`
}

type slot struct {
	page    Page
	touched uint64
}

type Cache struct {
	// Atlas and Table are RGBA8 UNORM. Upload both in full on creation,
	// then upload Dirty atlas regions followed by TableDirty each Update.
	Atlas, Table              *image.NRGBA
	Dirty, TableDirty         []image.Rectangle
	product                   *Product
	side, pinned, fallbackMip int
	slots                     []slot
	resident                  []uint16 // physical slot + 1 or zero
	pending                   []Page
	queued                    map[Page]bool
	touched                   uint64
	loaded, evicted           int
	spans                     []image.Rectangle
	tile, scratch             []byte
	feedbackDirty             bool
}

// NewCache pins the sharpest mip that fits in one page and the final mip.
// UV lookup can always fall back, even with no feedback or a failed read.
func NewCache(product *Product, side int) (*Cache, error) {
	if product == nil || product.source == nil || len(product.levels) == 0 || side < 2 || side > 32 {
		return nil, fmt.Errorf("SVT cache requires an open product and a physical side of 2 to 32 pages")
	}
	levels := product.levels
	last := len(levels) - 1
	w, h := max(2, levels[0].cols), levels[last].tableY+1
	c := &Cache{
		product: product, side: side,
		slots:    make([]slot, 0, side*side),
		queued:   make(map[Page]bool),
		resident: make([]uint16, len(product.blocks)),
		Atlas:    image.NewNRGBA(image.Rect(0, 0, side*Stride, side*Stride)),
		Table:    image.NewNRGBA(image.Rect(0, 0, w, h)),
		spans:    make([]image.Rectangle, h),
		tile:     make([]byte, pageBytes), scratch: make([]byte, pageBytes),
	}
	binary.LittleEndian.PutUint16(c.Table.Pix, uint16(product.Width-1))
	binary.LittleEndian.PutUint16(c.Table.Pix[2:], uint16(product.Height-1))
	for m, l := range levels {
		if l.cols == 1 && l.rows == 1 {
			c.fallbackMip = m
			break
		}
	}
	if err := c.load(Page{Mip: last}); err != nil {
		return nil, err
	}
	if c.fallbackMip != last {
		if err := c.load(Page{Mip: c.fallbackMip}); err != nil {
			return nil, err
		}
	}
	c.pinned = len(c.slots)
	c.rebuild()
	return c, nil
}

// Fallback returns a tightly packed copy without gutters or unused texels.
func (c *Cache) Fallback() *image.NRGBA {
	l := c.product.levels[c.fallbackMip]
	dst := image.NewNRGBA(image.Rect(0, 0, l.width, l.height))
	src := c.rect(int(c.resident[l.start]) - 1).Min.Add(image.Pt(Border, Border))
	draw.Draw(dst, dst.Rect, c.Atlas, src, draw.Src)
	return dst
}

// SetFeedbackID reserves table pixel (1,0) for the renderer. Zero disables
// writes from this texture. A changed header is dirty on the next Update.
func (c *Cache) SetFeedbackID(id uint16) {
	if binary.LittleEndian.Uint16(c.Table.Pix[4:]) != id {
		binary.LittleEndian.PutUint16(c.Table.Pix[4:], id)
		c.feedbackDirty = true
	}
}

func (c *Cache) Stats() Stats {
	return Stats{Resident: len(c.slots), Capacity: cap(c.slots), Pending: len(c.pending), Loaded: c.loaded, Evicted: c.evicted}
}

// Request queues a valid missing page once. A cache hit refreshes LRU
// position without queuing work. The queue holds at most two poolfuls.
func (c *Cache) Request(page Page) bool {
	index := c.product.index(page)
	if index < 0 {
		return false
	}
	if s := c.resident[index]; s != 0 {
		c.touched++
		c.slots[s-1].touched = c.touched
		return false
	}
	if c.queued[page] || len(c.pending) >= 2*cap(c.slots) {
		return false
	}
	c.queued[page] = true
	c.pending = append(c.pending, page)
	return true
}

// Update makes up to budget pages resident, in request order. A corrupt
// page never displaces a good one. Successful loads are published even
// when another request fails, and failed pages can be requested again.
func (c *Cache) Update(budget int) (bool, error) {
	c.Dirty = c.Dirty[:0]
	c.TableDirty = c.TableDirty[:0]
	if c.feedbackDirty {
		c.TableDirty = append(c.TableDirty, image.Rect(1, 0, 2, 1))
		c.feedbackDirty = false
	}
	count := min(max(0, budget), len(c.pending), cap(c.slots)-c.pinned)
	var firstErr error
	for _, page := range c.pending[:count] {
		delete(c.queued, page)
		if err := c.load(page); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if count > 0 {
		c.pending = c.pending[:copy(c.pending, c.pending[count:])]
		c.rebuild()
	}
	return len(c.Dirty) != 0 || len(c.TableDirty) != 0, firstErr
}

func (c *Cache) rect(s int) image.Rectangle {
	x, y := s%c.side*Stride, s/c.side*Stride
	return image.Rect(x, y, x+Stride, y+Stride)
}

func (c *Cache) load(page Page) error {
	index := c.product.index(page)
	if err := c.product.readTile(index, c.tile, c.scratch); err != nil {
		return fmt.Errorf("loading SVT page %+v: %w", page, err)
	}
	s := len(c.slots)
	if s == cap(c.slots) {
		s = c.pinned
		for i := s + 1; i < len(c.slots); i++ {
			if c.slots[i].touched < c.slots[s].touched {
				s = i
			}
		}
		old := c.slots[s].page
		c.resident[c.product.index(old)] = 0
		c.mark(old)
		c.evicted++
	} else {
		c.slots = append(c.slots, slot{})
	}
	c.touched++
	c.slots[s] = slot{page, c.touched}
	c.resident[index] = uint16(s + 1)
	r := c.rect(s)
	for row := range Stride {
		dst := c.Atlas.PixOffset(r.Min.X, r.Min.Y+row)
		copy(c.Atlas.Pix[dst:dst+Stride*4], c.tile[row*Stride*4:])
	}
	c.loaded++
	c.Dirty = append(c.Dirty, r)
	c.mark(page)
	return nil
}

// Only the changed page and descendants overlapping its UV footprint can
// need new pointers. Merge affected spans per row to bound upload calls.
func (c *Cache) mark(page Page) {
	parent := c.product.levels[page.Mip]
	for _, l := range c.product.levels[:page.Mip+1] {
		x0, y0 := page.X*l.width/parent.width, page.Y*l.height/parent.height
		x1 := min(l.cols, ((page.X+1)*l.width+parent.width-1)/parent.width)
		y1 := min(l.rows, ((page.Y+1)*l.height+parent.height-1)/parent.height)
		for y := l.tableY + y0; y < l.tableY+y1; y++ {
			c.spans[y] = c.spans[y].Union(image.Rect(x0, y, x1, y+1))
		}
	}
}

func (c *Cache) rebuild() {
	for mip, l := range c.product.levels {
		for row := range l.rows {
			y := l.tableY + row
			span := c.spans[y]
			if span.Empty() {
				continue
			}
			c.spans[y] = image.Rectangle{}
			var dirty image.Rectangle
			for x := span.Min.X; x < span.Max.X; x++ {
				i := c.Table.PixOffset(x, y)
				value := c.lookup(mip, x, row)
				if [4]byte(c.Table.Pix[i:i+4]) != value {
					copy(c.Table.Pix[i:], value[:])
					dirty = dirty.Union(image.Rect(x, y, x+1, y+1))
				}
			}
			if !dirty.Empty() {
				if n := len(c.TableDirty); n > 0 {
					prev := &c.TableDirty[n-1]
					if prev.Min.X == dirty.Min.X && prev.Max.X == dirty.Max.X && prev.Max.Y == dirty.Min.Y {
						prev.Max.Y = dirty.Max.Y
						continue
					}
				}
				c.TableDirty = append(c.TableDirty, dirty)
			}
		}
	}
}

// Odd sizes can make one desired tile straddle two parent tiles. An invalid
// entry tells the shader to walk the next level at the actual fragment UV.
func ancestor(tile, child, parent int) (int, bool) {
	lo := tile * parent / child
	hi := (int64(min((tile+1)*TileSize, child))*int64(parent) - 1) / (int64(child) * TileSize)
	return lo, int64(lo) == hi
}

func (c *Cache) lookup(mip, x, y int) [4]byte {
	l := c.product.levels[mip]
	for m := mip; m < len(c.product.levels); m++ {
		parent := c.product.levels[m]
		px, okX := ancestor(x, l.width, parent.width)
		py, okY := ancestor(y, l.height, parent.height)
		if !okX || !okY {
			break
		}
		if s := int(c.resident[parent.start+py*parent.cols+px]) - 1; s >= 0 {
			return [4]byte{byte(s % c.side), byte(s / c.side), byte(m), 255}
		}
	}
	return [4]byte{}
}
