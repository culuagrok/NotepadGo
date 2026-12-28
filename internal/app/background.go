package app

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The session stores an independent default for each group and the
// overrides on each tab. A nil override inherits the group. An empty
// background hides that group's image on this tab.
type backgroundSet struct {
	Normal *background `json:"normal,omitempty"`
	Sticky *background `json:"sticky,omitempty"`
	Paper  *background `json:"paper,omitempty"`
}

type backgroundGroup string

const (
	normalGroup backgroundGroup = "normal notes"
	stickyGroup backgroundGroup = "sticky notes"
	paperGroup  backgroundGroup = "Paper Mode notes"
)

func (n *note) backgroundGroup() backgroundGroup {
	if n.paper {
		return paperGroup
	}
	if n.ws != nil && n.ws.sticky {
		return stickyGroup
	}
	return normalGroup
}

func (bs *backgroundSet) slot(k backgroundGroup) **background {
	switch k {
	case stickyGroup:
		return &bs.Sticky
	case paperGroup:
		return &bs.Paper
	default:
		return &bs.Normal
	}
}

func (bs backgroundSet) normalized() backgroundSet {
	for _, k := range []backgroundGroup{normalGroup, stickyGroup, paperGroup} {
		if b := *bs.slot(k); b != nil {
			v := b.normalized()
			*bs.slot(k) = &v
		}
	}
	return bs
}

func (n *note) background() background {
	k := n.backgroundGroup()
	if b := *n.backgrounds.slot(k); b != nil {
		return *b
	}
	if n.ws != nil {
		if b := *n.ws.group().backgrounds.slot(k); b != nil {
			return *b
		}
	}
	return background{}
}

func (n *note) trackedBackground() background {
	n.ver.Get()
	if n.ws != nil {
		n.ws.trackedAppearance()
	}
	return n.background()
}

// Replace settings instead of mutating values already handed to the
// session writer. Edits always start on just this note.
func (n *note) setBackground(b background) {
	b = b.normalized()
	if n.background() == b {
		return
	}
	k := n.backgroundGroup()
	if b.Path == "" && *n.ws.group().backgrounds.slot(k) == nil {
		n.useGroupBackground()
		return
	}
	*n.backgrounds.slot(k) = &b
	n.touchView()
	n.ws.touch()
}

func (n *note) useGroupBackground() {
	*n.backgrounds.slot(n.backgroundGroup()) = nil
	n.touchView()
	n.ws.touch()
}

func (n *note) applyGroupBackground() {
	g, k, b := n.ws.group(), n.backgroundGroup(), n.background()
	slot := g.backgrounds.slot(k)
	if b.Path == "" {
		*slot = nil
	} else {
		*slot = &b
	}
	for _, w := range g.windows {
		for _, other := range w.notes {
			if other.backgroundGroup() != k {
				continue
			}
			*other.backgrounds.slot(k) = nil
			if other.movingBackground {
				other.showSettings()
			}
		}
	}
	g.touch()
	g.redraw()
}

// X and Y are free placement offsets in fractions of the visible page.
// Corner placements instead keep the two image edges flush on resize.
type background struct {
	Path      string  `json:"path"`
	X         float32 `json:"x,omitempty"`
	Y         float32 `json:"y,omitempty"`
	Scale     int     `json:"scale"`
	Opacity   int     `json:"opacity"`
	Placement string  `json:"placement,omitempty"`
	Repeat    string  `json:"repeat,omitempty"`
	TileScale int     `json:"tileScale,omitempty"`
}

const (
	topLeft       = "Top left"
	topRight      = "Top right"
	bottomLeft    = "Bottom left"
	bottomRight   = "Bottom right"
	repeatImage   = "Repeat" // legacy Placement
	originalTiles = "Original size"
	pageTiles     = "Page size"
)

func (b background) normalized() background {
	if b.Path == "" {
		return background{}
	}
	if b.Placement == repeatImage {
		b.Placement, b.Repeat, b.TileScale = topLeft, pageTiles, b.Scale
	}
	if b.Repeat != originalTiles && b.Repeat != pageTiles {
		b.Repeat = ""
	}
	if b.Repeat != "" && b.TileScale == 0 {
		b.TileScale = 100
	}
	if b.TileScale != 0 {
		b.TileScale = min(400, max(10, b.TileScale))
	}
	switch b.Placement {
	case topLeft, topRight, bottomLeft, bottomRight:
		b.X, b.Y = 0, 0
	default:
		b.Placement = ""
		b.X = min(.5, max(-.5, b.X))
		b.Y = min(.5, max(-.5, b.Y))
	}
	b.Scale = min(250, max(10, b.Scale))
	b.Opacity = min(100, max(5, b.Opacity))
	return b
}

func (b background) box(r ui.Rect, img *ui.Bitmap) ui.Rect {
	iw, ih := img.Size()
	w, h := float32(iw), float32(ih)
	scale := min(r.W/w, r.H/h) * float32(b.Scale) / 100
	if b.Repeat == pageTiles {
		scale = min(r.W/w, r.H/h) * float32(b.TileScale) / 100
		scale = max(scale, r.W/(64*w), r.H/(64*h))
	}
	w, h = w*scale, h*scale
	x, y := r.W*(.5+b.X)-w/2, r.H*(.5+b.Y)-h/2
	switch b.Placement {
	case topLeft:
		x, y = 0, 0
	case topRight:
		x, y = r.W-w, 0
	case bottomLeft:
		x, y = 0, r.H-h
	case bottomRight:
		x, y = r.W-w, r.H-h
	}
	return ui.Rect{X: r.X + x, Y: r.Y + y, W: w, H: h}
}

func (b background) draw(p *ui.Painter, r ui.Rect, pic backgroundPicture, sheet s.Color) {
	img := pic.bitmap
	if img == nil || r.W <= 0 || r.H <= 0 {
		return
	}
	dst := b.box(r, img)
	if b.Repeat == originalTiles {
		img = pic.pattern
		scale := float32(b.TileScale) / 100
		dst.W, dst.H = pic.blockWidth*scale, pic.blockHeight*scale
	}
	p.Clip(r, 0, func() {
		if b.Repeat != "" {
			// Align repeated edges to device pixels, including fractional DPI.
			step := func(v float32) float32 { return max(1, float32(math.Round(float64(v*p.Scale())))) / p.Scale() }
			width, height := step(dst.W), step(dst.H)
			for y := float32(0); y < r.H; y += height {
				for x := float32(0); x < r.W; x += width {
					p.Image(img, ui.Rect{X: r.X + x, Y: r.Y + y, W: width, H: height}, ui.FillBox)
				}
			}
		} else {
			p.Image(img, dst, ui.FillBox)
		}
		if b.Opacity < 100 {
			p.Fill(r, sheet.Alpha(1-float32(b.Opacity)/100), 0)
		}
	})
}

type backgroundImage struct {
	bitmap, pattern         *ui.Bitmap
	blockWidth, blockHeight float32
}

type backgroundPicture struct {
	backgroundImage
	err   error
	views int
}

// Windows displaying the same file share one decode. Release it when
// the last visible sheet switches to another image or goes away.
func (g *group) watchPicture(path string, post func(func())) {
	if path == "" {
		return
	}
	pic := g.pictures[path]
	if pic == nil {
		pic = &backgroundPicture{}
		g.pictures[path] = pic
		go func() {
			img, err := readBackground(path)
			post(func() {
				if g.pictures[path] == pic && pic.bitmap == nil {
					pic.backgroundImage, pic.err = img, err
					g.redraw()
				}
			})
		}()
	}
	pic.views++
	ui.OnCleanup(func() {
		pic.views--
		if pic.views == 0 {
			delete(g.pictures, path)
		}
	})
}

func (g *group) picture(path string) backgroundPicture {
	if v := g.pictures[path]; v != nil {
		return *v
	}
	return backgroundPicture{}
}

func readBackground(path string) (backgroundImage, error) {
	f, err := os.Open(path)
	if err != nil {
		return backgroundImage{}, err
	}
	defer f.Close()
	const limit = 32 << 20
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return backgroundImage{}, err
	}
	if len(data) > limit {
		return backgroundImage{}, errors.New("choose an image of 32 MiB or less")
	}
	if strings.EqualFold(filepath.Ext(path), ".svg") {
		svg, err := ui.ParseSVG(data)
		if err != nil {
			return backgroundImage{}, err
		}
		width, height := svg.Size()
		if !(width > 0 && height > 0) {
			return backgroundImage{}, errors.New("the SVG has no size")
		}
		// Rasterize once off the UI thread, including for large displays.
		pixels := func(side float32) int {
			return max(1, int(math.Round(2048*float64(side/max(width, height)))))
		}
		img := ui.NewBitmap(svg.Image(pixels(width), pixels(height), nil))
		// A vector tile uses its declared size, independent of the large
		// bitmap used when displaying the illustration across a page.
		w, h := max(1, float32(math.Round(float64(width)))), max(1, float32(math.Round(float64(height))))
		out := backgroundImage{bitmap: img, pattern: img, blockWidth: w, blockHeight: h}
		if min(w, h) < 256 && max(w, h) <= 2048 {
			out.packTiles(svg.Image(int(w)*2, int(h)*2, nil), 2)
		}
		return out, nil
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return backgroundImage{}, err
	}
	if int64(cfg.Width)*int64(cfg.Height) > 32_000_000 {
		return backgroundImage{}, errors.New("choose an image of 32 megapixels or less")
	}
	// Decode small patterns once. Keep MyGo's EXIF orientation handling
	// for camera photos.
	if min(cfg.Width, cfg.Height) < 256 && max(cfg.Width, cfg.Height) <= 4096 &&
		(format != "jpeg" || !bytes.Contains(data, []byte("Exif\x00\x00"))) {
		src, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return backgroundImage{}, err
		}
		out := backgroundImage{bitmap: ui.NewBitmap(src), blockWidth: float32(src.Bounds().Dx()), blockHeight: float32(src.Bounds().Dy())}
		out.packTiles(src, 1)
		return out, nil
	}
	img, err := ui.DecodeBitmap(data)
	if err != nil {
		return backgroundImage{}, err
	}
	w, h := img.Size()
	return backgroundImage{bitmap: img, pattern: img, blockWidth: float32(w), blockHeight: float32(h)}, nil
}

// Precompose a block of complete tiles once during loading. Even a 1x1
// pattern then takes just a handful of draws at its original size.
func (img *backgroundImage) packTiles(src image.Image, density int) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	cols, rows := (256*density+w-1)/w, (256*density+h-1)/h
	block := image.NewRGBA(image.Rect(0, 0, w*cols, h*rows))
	draw.Draw(block, block.Bounds(), src, src.Bounds().Min, draw.Src)
	for x := w; x < block.Bounds().Dx(); x *= 2 {
		draw.Draw(block, image.Rect(x, 0, 2*x, h), block, image.Point{}, draw.Src)
	}
	for y := h; y < block.Bounds().Dy(); y *= 2 {
		draw.Draw(block, image.Rect(0, y, block.Bounds().Dx(), 2*y), block, image.Point{}, draw.Src)
	}
	img.pattern = ui.NewBitmap(block)
	img.blockWidth *= float32(cols)
	img.blockHeight *= float32(rows)
}

func (n *note) chooseBackground() {
	w, post := n.ws, n.ws.posting(ui.Current().Post)
	win, k, before := w.win, n.backgroundGroup(), n.background()
	go func() {
		paths, err := openPicker(mygo.OpenDialogOptions{Parent: win, Filters: []mygo.FileFilter{
			{Name: "Images", Extensions: []string{"png", "jpg", "jpeg", "gif", "svg"}},
		}})
		if err == nil && len(paths) == 0 {
			return
		}
		var img backgroundImage
		if err == nil {
			img, err = readBackground(paths[0])
		}
		post(func() {
			if w.closed || w.active() != n || n.backgroundGroup() != k || n.background() != before {
				return
			}
			if err != nil {
				w.showError("Could not open the background image.", err)
				return
			}
			g, path := w.group(), paths[0]
			pic := g.pictures[path]
			if pic == nil {
				pic = &backgroundPicture{}
				g.pictures[path] = pic
			}
			pic.backgroundImage, pic.err = img, nil
			if before.Path != path {
				n.setBackground(background{Path: path, Scale: 100, Opacity: 40})
			}
			g.redraw()
		})
	}()
}
