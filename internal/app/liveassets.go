package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"notepad/internal/latex"
	"notepad/internal/mermaid"
)

// asset is a picture or a Mermaid diagram the live preview shows, loaded
// or drawn off the main thread, or why it could not be.
type asset struct {
	img   ui.ImageSource
	w, h  float32 // its natural size, in DIPs
	depth float32 // of a formula, how far it goes below the baseline
	err   error
}

var (
	// assets are the pictures and diagrams loaded, for the session, by
	// key: "mermaid:" and a diagram's source, "math:" and a formula's, or
	// "file:" and a picture's path.
	assets = map[string]*asset{}
	// loading are the keys being loaded.
	loading = map[string]bool{}
	// assetsVer counts the assets loaded: the live previews read it, to
	// show them in place of their "Loading" note.
	assetsVer = ui.NewSignal[uint64](0)
)

var (
	assetBox  = s.Of(s.Width(s.Fill), s.Padding(6, 0), s.Gap(8))
	assetNote = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Padding(4, 8),
		s.Background(s.Palette.Surface), s.Radius(4))
	assetErr = s.Of(s.FontSize(12), s.TextColor(s.Palette.Danger))
)

// loadAsset loads the asset of key with load, on a goroutine of its own,
// once, post running on the main thread to keep it. It returns the asset
// loaded, or nil until it is.
func loadAsset(key string, post func(func()), load func(a *asset) error) *asset {
	if a := assets[key]; a != nil || loading[key] || post == nil {
		return a
	}
	loading[key] = true
	go func() {
		a := &asset{}
		func() {
			defer func() {
				if r := recover(); r != nil {
					a.err = fmt.Errorf("%v", r)
				}
			}()
			a.err = load(a)
		}()
		switch img := a.img.(type) {
		case *ui.SVG:
			a.w, a.h = img.Size()
		case *ui.Bitmap:
			w, h := img.Size()
			a.w, a.h = float32(w), float32(h)
		}
		if a.err == nil && (a.w <= 0 || a.h <= 0) {
			a.err = errors.New("the picture has no size")
		}
		post(func() {
			delete(loading, key)
			assets[key] = a
			assetsVer.Update(inc)
		})
	}()
	return nil
}

// diagramAsset draws the Mermaid diagram src.
func diagramAsset(src string, post func(func())) *asset {
	return loadAsset("mermaid:"+src, post, func(a *asset) (err error) {
		svg, err := mermaid.Render(context.Background(), src)
		if err != nil {
			return err
		}
		a.img, err = ui.ParseSVG([]byte(svg))
		return err
	})
}

// mathScale is how much larger than the text around it a formula
// shows: the letters of TeX's font are smaller than the editor's for the
// same size.
const mathScale = 1.2

// mathAsset draws the TeX formula tex, display math or within text, for
// text size DIPs large.
func mathAsset(tex string, display bool, size float32, post func(func())) *asset {
	key := fmt.Sprintf("math:%t:%g:%s", display, size, tex)
	return loadAsset(key, post, func(a *asset) (err error) {
		m, err := latex.Render(context.Background(), tex, display)
		if err != nil {
			return err
		}
		em := size * mathScale
		a.img, err = ui.ParseSVG(m.At(em))
		a.depth = m.Depth * em
		return err
	})
}

// pictureAsset loads the picture at dest, relative to the folder of the
// document at path.
func pictureAsset(path, dest string, post func(func())) *asset {
	dir := "."
	if path != "" {
		dir = filepath.Dir(path)
	}
	return loadAsset("file:"+dir+"|"+dest, post, func(a *asset) (err error) {
		a.img, err = markdown.FileImages(dir)(dest)
		return err
	})
}

// fit is the size a shows at, its natural size or narrower to fit
// width, keeping its shape.
func (a *asset) fit(width float32) (w, h float32) {
	w = a.w
	if width > 0 && w > width {
		w = width
	}
	return w, a.h * w / a.w
}

// assetHeight is how high a block of assets is, shown width wide.
func assetHeight(as []*asset, width float32) float32 {
	var h float32 = 12
	for k, a := range as {
		if k > 0 {
			h += 8
		}
		if a == nil || a.err != nil {
			h += 24
		} else {
			_, ah := a.fit(width)
			h += ah
		}
	}
	return h
}

// assetView shows a, loaded, loading (nil) or failed, at its natural
// size or narrower to fit width, keeping its shape. label names it.
func assetView(a *asset, label, failed string, width float32) {
	switch {
	case a == nil:
		ui.Text("Loading " + label + "…").Style(assetNote)
	case errors.Is(a.err, fs.ErrNotExist):
		ui.Text(failed + " (not found)").Style(assetNote)
	case a.err != nil:
		ui.Text(failed + ": " + a.err.Error()).Style(assetErr)
	default:
		// Sized here rather than by the layout: the editor takes a block
		// to be as high as its first layout makes it.
		w, h := a.fit(width)
		size := s.Of(s.Width(w), s.Height(h), s.Shrink(0))
		switch img := a.img.(type) {
		case *ui.SVG:
			// A formula's paths are in currentColor, the text's.
			ui.Image(img).Label(label).Style(size, s.TextColor(s.Palette.Text))
		case *ui.Bitmap:
			ui.Image(img).Label(label).Style(size)
		}
	}
}
