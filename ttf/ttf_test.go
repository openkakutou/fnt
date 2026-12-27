package ttf

import (
	"bytes"
	"math/rand/v2"
	"testing"

	"golang.org/x/image/font/gofont/goregular"
)

func parsed(t *testing.T) *Font {
	t.Helper()
	f, err := Parse(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestGlyph_AHasPaddedWhiteCoverageAndASpaceHasNone(t *testing.T) {
	f := parsed(t)
	a := f.Glyph(40, 'A')
	if a == nil || a.Pixels == nil || len(a.Pixels) != a.W*a.H {
		t.Fatalf("glyph A = %+v", a)
	}
	// The padding keeps the edge rows and columns clear (font_gl33.go:476-478).
	for x := 0; x < a.W; x++ {
		if a.Pixels[x].A != 0 || a.Pixels[(a.H-1)*a.W+x].A != 0 {
			t.Fatalf("padding row not clear at column %d", x)
		}
	}
	lit := 0
	for _, p := range a.Pixels {
		if p.A != 0 {
			lit++
			if p.R != 255 || p.G != 255 || p.B != 255 {
				t.Fatalf("pixel %+v is not white", p)
			}
		}
	}
	if lit == 0 {
		t.Error("glyph A has no coverage")
	}
	if a.Advance>>6 < 20 || a.Advance>>6 > 40 {
		t.Errorf("advance of A = %d px at 40, want 20..40", a.Advance>>6)
	}
	if sp := f.Glyph(40, ' '); sp == nil || sp.Pixels != nil || sp.Advance == 0 {
		t.Errorf("space = %+v, want no pixels and an advance", sp)
	}
}

// Go Regular at 40 px, worked out from the font: the capital A is about 0.71
// em tall (28 or 29 px at 40), starts at its origin and has no descent; the g
// hangs about 0.2 em (8 px) below the baseline. Each glyph image is padded by
// 2 px on every side and its left bearing is the bounds' minus the padding
// (font_gl33.go:476-478 and 520-530 @ 54d4148a).
func TestGlyph_ImageIsPaddedByTwoPixelsAroundItsBounds(t *testing.T) {
	f := parsed(t)
	cases := []struct {
		r                        rune
		w, h, bearingH, bearingV int
	}{
		{'A', 31, 33, -2, 0},
		{'g', 23, 34, -1, 8},
	}
	for _, c := range cases {
		g := f.Glyph(40, c.r)
		if g.W != c.w || g.H != c.h || g.BearingH != c.bearingH || g.BearingV != c.bearingV {
			t.Errorf("%c: %dx%d bearings %d,%d; want %dx%d bearings %d,%d", c.r, g.W, g.H, g.BearingH, g.BearingV, c.w, c.h, c.bearingH, c.bearingV)
		}
	}
}

func TestGlyph_IsRasterizedOnceAndASizeUnderOneIsNil(t *testing.T) {
	f := parsed(t)
	if f.Glyph(40, 'B') != f.Glyph(40, 'B') {
		t.Error("a glyph is rasterized again on each ask")
	}
	if f.Glyph(0, 'B') != nil || f.Glyph(-3, 'B') != nil {
		t.Error("a size under 1 has glyphs")
	}
}

func TestParse_RefusesWhatIsNotATrueTypeFile(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("nope"), goregular.TTF[:100]} {
		if _, err := Parse(data); err == nil {
			t.Errorf("%d bytes: no error", len(data))
		}
	}
}

// golang/freetype panics on some damaged files. Whatever the damage, a font gives an
// error or glyphs, never a panic: they are made in the middle of a match.
func TestADamagedFileNeverPanics(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for range 1500 {
		data := bytes.Clone(goregular.TTF)
		for range 1 + random.IntN(40) {
			data[random.IntN(len(data))] = byte(random.IntN(256))
		}
		f, err := Parse(data)
		if err != nil {
			continue
		}
		for _, r := range "Ag8é" {
			if f.Glyph(20, r) == nil {
				t.Fatal("no glyph")
			}
		}
	}
}
