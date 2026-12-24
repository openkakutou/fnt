package fnt

import (
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// corpusPicturesEnv names a JSON list of cases: a font of the corpus, a picture of the real Ikemen GO showing
// text printed with it (a capture of 1280x720, the 4:3 picture being the 960x720 in its middle), and the texts it
// may show. Each text is drawn by the oracle (DrawText's rules) at the whole scales given and searched for in the
// picture; the best share of the glyphs' pixels the picture has within 24/255 is reported.
const corpusPicturesEnv = "FNT_CORPUS_PICTURES"

type pictureCase struct {
	Name    string    `json:"name"`
	Font    string    `json:"font"`
	Picture string    `json:"picture"`
	Texts   []string  `json:"texts"`
	Bank    int32     `json:"bank"`
	Scales  []float64 `json:"scales"`
	// Region is x, y, width and height of the part of the 960x720 picture searched; all of it when absent.
	Region [4]int `json:"region"`
	Out    string `json:"out"`
}

func TestCorpus_TextIsDrawnAsInTheRealProgramsPictures(t *testing.T) {
	list := os.Getenv(corpusPicturesEnv)
	if list == "" {
		t.Skip(corpusPicturesEnv + " is not set")
	}
	roots := corpusRoots(t)
	data, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	var cases []pictureCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) { runPictureCase(t, roots[0], c) })
	}
}

func loadOracleFont(path string) (*oracleFnt, error) {
	if strings.EqualFold(filepath.Ext(path), ".fnt") {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return oracleLoadV1(data)
	}
	def, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return oracleLoadV2(def, oracleSheetsBeside(path))
}

func runPictureCase(t *testing.T, root string, c pictureCase) {
	fontPath := c.Font
	if !filepath.IsAbs(fontPath) {
		fontPath = filepath.Join(root, fontPath)
	}
	font, err := loadOracleFont(fontPath)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(c.Picture)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	full, err := png.Decode(file)
	if err != nil {
		t.Fatal(err)
	}
	picture := cropCenter(full, 960, 720)
	if c.Region != [4]int{} {
		picture = cropRect(picture, c.Region)
	}
	scales := c.Scales
	if len(scales) == 0 {
		scales = []float64{0.5, 0.75, 1, 1.25, 1.5, 1.75, 2, 2.25, 2.5, 3, 3.5, 4}
	}
	best := match{}
	for _, text := range c.Texts {
		glyphs, _, _ := font.render(text, c.Bank)
		for _, scale := range scales {
			found := searchPicture(picture, scaleUp(glyphs, scale))
			if found.share > best.share {
				best = found
				best.text, best.scale = text, scale
			}
		}
	}
	t.Logf("RESULT %s: %q at scale %.2f, %.1f%% of %d glyph pixels equal at %d,%d of the region", c.Name, best.text, best.scale, 100*best.share, best.pixels, best.x, best.y)
	if c.Out != "" && best.pixels > 0 {
		glyphs, _, _ := font.render(best.text, c.Bank)
		writeSideBySide(t, filepath.Join(c.Out, "fnt-"+c.Name+".png"), picture, scaleUp(glyphs, best.scale), best)
	}
}

type match struct {
	text         string
	scale        float64
	x, y, pixels int
	share        float64
}

func cropCenter(img image.Image, w, h int) *image.RGBA {
	b := img.Bounds()
	x0 := b.Min.X + (b.Dx()-w)/2
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.Set(x, y, img.At(x0+x, b.Min.Y+y))
		}
	}
	return out
}

func cropRect(img *image.RGBA, r [4]int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, r[2], r[3]))
	for y := 0; y < r[3]; y++ {
		for x := 0; x < r[2]; x++ {
			out.SetRGBA(x, y, img.RGBAAt(r[0]+x, r[1]+y))
		}
	}
	return out
}

// scaleUp resamples img by scale with the nearest pixel, as the renderer does for a font's sprites.
func scaleUp(img *image.RGBA, scale float64) *image.RGBA {
	b := img.Bounds()
	w, h := int(float64(b.Dx())*scale+0.5), int(float64(b.Dy())*scale+0.5)
	out := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.SetRGBA(x, y, img.RGBAAt(min(int(float64(x)/scale), b.Dx()-1), min(int(float64(y)/scale), b.Dy()-1)))
		}
	}
	return out
}

func closeColors(a, b color.RGBA) bool {
	d := func(x, y byte) int {
		if x > y {
			return int(x - y)
		}
		return int(y - x)
	}
	return d(a.R, b.R) <= 24 && d(a.G, b.G) <= 24 && d(a.B, b.B) <= 24
}

// searchPicture finds where the template's opaque pixels best equal the picture: a coarse pass over a sample of
// them at every place, then the whole template at the few best.
func searchPicture(picture *image.RGBA, tmpl *image.RGBA) match {
	type px struct {
		x, y int
		c    color.RGBA
	}
	var opaque []px
	tb := tmpl.Bounds()
	for y := 0; y < tb.Dy(); y++ {
		for x := 0; x < tb.Dx(); x++ {
			if c := tmpl.RGBAAt(x, y); c.A > 128 {
				opaque = append(opaque, px{x, y, c})
			}
		}
	}
	if len(opaque) == 0 {
		return match{}
	}
	step := max(1, len(opaque)/200)
	var sample []px
	for i := 0; i < len(opaque); i += step {
		sample = append(sample, opaque[i])
	}
	pb := picture.Bounds()
	type cand struct{ x, y, hits int }
	var top []cand
	for oy := 0; oy+tb.Dy() <= pb.Dy(); oy++ {
		for ox := 0; ox+tb.Dx() <= pb.Dx(); ox++ {
			hits := 0
			for _, p := range sample {
				if closeColors(picture.RGBAAt(ox+p.x, oy+p.y), p.c) {
					hits++
				}
			}
			if len(top) < 6 || hits > top[len(top)-1].hits {
				top = append(top, cand{ox, oy, hits})
				for i := len(top) - 1; i > 0 && top[i].hits > top[i-1].hits; i-- {
					top[i], top[i-1] = top[i-1], top[i]
				}
				if len(top) > 6 {
					top = top[:6]
				}
			}
		}
	}
	best := match{pixels: len(opaque)}
	for _, cnd := range top {
		for dy := -2; dy <= 2; dy++ {
			for dx := -2; dx <= 2; dx++ {
				ox, oy := cnd.x+dx, cnd.y+dy
				if ox < 0 || oy < 0 || ox+tb.Dx() > pb.Dx() || oy+tb.Dy() > pb.Dy() {
					continue
				}
				hits := 0
				for _, p := range opaque {
					if closeColors(picture.RGBAAt(ox+p.x, oy+p.y), p.c) {
						hits++
					}
				}
				if share := float64(hits) / float64(len(opaque)); share > best.share {
					best.share, best.x, best.y = share, ox, oy
				}
			}
		}
	}
	return best
}

func writeSideBySide(t *testing.T, path string, picture, tmpl *image.RGBA, m match) {
	t.Helper()
	tb := tmpl.Bounds()
	pad := 6
	out := image.NewRGBA(image.Rect(0, 0, tb.Dx()+2*pad, 2*(tb.Dy()+2*pad)))
	for y := 0; y < tb.Dy()+2*pad; y++ {
		for x := 0; x < tb.Dx()+2*pad; x++ {
			out.Set(x, y, picture.At(m.x-pad+x, m.y-pad+y))
		}
	}
	for y := 0; y < tb.Dy(); y++ {
		for x := 0; x < tb.Dx(); x++ {
			out.Set(pad+x, tb.Dy()+2*pad+pad+y, color.RGBA{30, 30, 30, 255})
			c := tmpl.RGBAAt(x, y)
			if c.A > 0 {
				out.Set(pad+x, tb.Dy()+2*pad+pad+y, c)
			}
		}
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, out); err != nil {
		t.Fatal(err)
	}
	_ = fmt.Sprint
}
