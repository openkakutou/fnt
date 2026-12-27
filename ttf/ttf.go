// Package ttf turns the characters of a TrueType font into pictures as Ikemen GO
// does (GenerateGlyphs, font_gl33.go:437-594, v1.0.0): rasterized by
// golang/freetype at 72 DPI with full hinting, each at a whole pixel size. What
// is done with them, the size asked and the place of each, is the caller's.
package ttf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"

	"github.com/golang/freetype"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// glyphPadding surrounds each glyph, so its edge is not cropped
// (font_gl33.go:457-459).
const glyphPadding = 2

// Font is a TrueType file and the glyphs drawn from it so far. It is not safe
// for use by several goroutines at once.
type Font struct {
	font *truetype.Font
	sets map[int]*glyphSet
}

// Glyph is a rasterized glyph. Pixels are white, the alpha being the
// glyph's coverage; they are nil for a glyph with nothing to draw. W and H
// include the padding; Advance, BearingH and BearingV are in pixels at the
// glyph's raster size.
type Glyph struct {
	Pixels             []color.RGBA
	W, H               int
	Advance            int
	BearingH, BearingV int
}

// glyphSet is the glyphs of a font at one pixel size.
type glyphSet struct {
	size   int
	face   font.Face
	glyphs map[rune]*Glyph
}

// Parse reads the bytes of a TrueType file, blanking a malformed kern table when
// that is all golang/freetype objects to (LoadTrueTypeFont, font_gl33.go:
// 597-611). golang/freetype panics on some damaged files: that is an error here.
func Parse(data []byte) (parsedFont *Font, failure error) {
	defer func() {
		cause := recover()
		if cause != nil {
			parsedFont, failure = nil, fmt.Errorf("damaged TrueType file: %v", cause)
		}
	}()
	parsed, err := truetype.Parse(data)
	if err != nil && err.Error() == "freetype: invalid TrueType format: bad kern table length" {
		parsed, err = truetype.Parse(stripKernTable(data))
	}
	if err != nil {
		return nil, err
	}
	return &Font{font: parsed, sets: map[int]*glyphSet{}}, nil
}

// stripKernTable is a copy of a font whose kern table is empty, a workaround
// for golang/freetype issue 8 (font.go:140-173 @ 54d4148a). The directory of a
// collection's first font is used. A font too short to have a directory is
// returned as it is.
func stripKernTable(ttf []byte) []byte {
	if len(ttf) < 12 {
		return ttf
	}
	offset := 0
	if string(ttf[:4]) == "ttcf" {
		if len(ttf) < 16 {
			return ttf
		}
		offset = int(binary.BigEndian.Uint32(ttf[12:16]))
		if offset < 0 || len(ttf)-offset < 12 {
			return ttf
		}
	}
	numTables := int(binary.BigEndian.Uint16(ttf[offset+4 : offset+6]))
	tableDir := offset + 12
	if len(ttf) < tableDir+16*numTables {
		return ttf
	}
	out := bytes.Clone(ttf)
	for i := 0; i < numTables; i++ {
		p := tableDir + 16*i
		if string(out[p:p+4]) == "kern" {
			// The directory entry stays, its table is empty.
			binary.BigEndian.PutUint32(out[p+12:p+16], 0)
			break
		}
	}
	return out
}

// Glyph is the glyph of r at size pixels, rasterized the first time it is asked
// for and kept; nil for a size under 1. One that golang/freetype panics on, in a
// damaged file, is invisible.
func (f *Font) Glyph(size int, r rune) *Glyph {
	if size < 1 {
		return nil
	}
	set, ok := f.sets[size]
	if !ok {
		face := truetype.NewFace(f.font, &truetype.Options{Size: float64(size), DPI: 72, Hinting: font.HintingFull})
		set = &glyphSet{size: size, face: face, glyphs: map[rune]*Glyph{}}
		f.sets[size] = set
	}
	g, ok := set.glyphs[r]
	if !ok {
		g = f.rasterizeOrBlank(set, r)
		set.glyphs[r] = g
	}
	return g
}

// rasterizeOrBlank is rasterize, or a glyph with nothing to draw when the font's
// data makes golang/freetype panic: glyphs are made in the middle of a match.
func (f *Font) rasterizeOrBlank(set *glyphSet, r rune) (g *Glyph) {
	defer func() {
		if recover() != nil {
			g = &Glyph{W: 1, H: 1}
		}
	}()
	return f.rasterize(set, r)
}

// rasterize is GenerateGlyphs for one rune (font_gl33.go:456-604): the glyph
// drawn with the padding around it, from its bounds; one that has no bounds
// is invisible, and one that has no size takes the font's.
func (f *Font) rasterize(set *glyphSet, r rune) *Glyph {
	bounds, advance, ok := set.face.GlyphBounds(r)
	if !ok {
		advance, _ = set.face.GlyphAdvance(r)
		bounds = f.font.Bounds(fixed.Int26_6(set.size))
	}
	w, h := int((bounds.Max.X-bounds.Min.X)>>6), int((bounds.Max.Y-bounds.Min.Y)>>6)
	if w == 0 || h == 0 {
		bounds = f.font.Bounds(fixed.Int26_6(set.size))
		w, h = int((bounds.Max.X-bounds.Min.X)>>6), int((bounds.Max.Y-bounds.Min.Y)>>6)
		// A font under 48 points can yield 0; 1 is the least.
		if w == 0 || h == 0 {
			w, h = 1, 1
		}
	}
	ascent, descent := int(-bounds.Min.Y)>>6, int(bounds.Max.Y)>>6
	g := &Glyph{
		W: w + 2*glyphPadding, H: h + 2*glyphPadding, Advance: int(advance),
		BearingV: descent, BearingH: int(bounds.Min.X)>>6 - glyphPadding,
	}
	if !ok {
		return g
	}
	dot := freetype.Pt(glyphPadding-int(bounds.Min.X)>>6, glyphPadding+ascent)
	img := image.NewRGBA(image.Rect(0, 0, g.W, g.H))
	if !f.draw(img, r, dot, font.HintingFull, set.size) {
		// A font with broken hinting bytecode draws that glyph unhinted.
		if !f.draw(img, r, dot, font.HintingNone, set.size) {
			return g
		}
	}
	g.Pixels = coverage(img)
	return g
}

// draw draws r on img as a freetype context does, reporting whether it could.
func (f *Font) draw(img *image.RGBA, r rune, dot fixed.Point26_6, hinting font.Hinting, size int) bool {
	c := freetype.NewContext()
	c.SetDPI(72)
	c.SetFont(f.font)
	c.SetFontSize(float64(size))
	c.SetHinting(hinting)
	c.SetClip(img.Bounds())
	c.SetDst(img)
	c.SetSrc(image.White)
	_, err := c.DrawString(string(r), dot)
	return err == nil
}

// coverage is the white pixels of the glyph's coverage, nil when it has none.
func coverage(img *image.RGBA) []color.RGBA {
	out := make([]color.RGBA, img.Rect.Dx()*img.Rect.Dy())
	any := false
	for i := range out {
		a := img.Pix[4*i+3]
		if a != 0 {
			any = true
		}
		out[i] = color.RGBA{255, 255, 255, a}
	}
	if !any {
		return nil
	}
	return out
}
