package fnt

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// differencesV1 lists how a parsed v1 font differs from what Ikemen GO's loadFntV1 builds from the same bytes.
func differencesV1(f *Font, o *oracleFnt) []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if f.Ver != o.ver || f.Ver2 != o.ver2 {
		add("ver %d,%d, Ikemen GO %d,%d", f.Ver, f.Ver2, o.ver, o.ver2)
	}
	if f.Size != (Point{int(o.Size[0]), int(o.Size[1])}) {
		add("size %v, Ikemen GO %v", f.Size, o.Size)
	}
	if f.Spacing != (Point{int(o.Spacing[0]), int(o.Spacing[1])}) {
		add("spacing %v, Ikemen GO %v", f.Spacing, o.Spacing)
	}
	if f.Offset != (Point{int(o.offset[0]), int(o.offset[1])}) {
		add("offset %v, Ikemen GO %v", f.Offset, o.offset)
	}
	if f.Colors != int(o.colors) {
		add("colors %d, Ikemen GO %d", f.Colors, o.colors)
	}
	if f.Type != o.Type {
		add("type %q, Ikemen GO %q", f.Type, o.Type)
	}
	if f.Image.Width != o.stripW || f.Image.Height != o.stripH {
		add("image %dx%d, Ikemen GO %dx%d", f.Image.Width, f.Image.Height, o.stripW, o.stripH)
	}
	if !slices.Equal(f.Image.Pixels, o.strip) {
		add("image pixels differ (%d bytes, Ikemen GO %d)", len(f.Image.Pixels), len(o.strip))
	}
	for i, c := range f.Image.Palette {
		p := o.rawPalette[i]
		if uint32(c.R) != p&0xff || uint32(c.G) != p>>8&0xff || uint32(c.B) != p>>16&0xff {
			add("palette colour %d is %v, Ikemen GO %06x", i, c, p&0xffffff)
			break
		}
	}
	if len(f.Glyphs) != len(o.images[0]) {
		add("%d glyphs, Ikemen GO %d", len(f.Glyphs), len(o.images[0]))
	}
	var runes []rune
	for r := range o.images[0] {
		runes = append(runes, r)
	}
	sort.Slice(runes, func(i, j int) bool { return runes[i] < runes[j] })
	for _, r := range runes {
		want := o.images[0][r]
		got, ok := f.Glyphs[r]
		if !ok || got.X != int(want.ofs) || got.Width != int(want.w) {
			add("glyph %U is %+v, Ikemen GO x %d width %d", r, got, want.ofs, want.w)
			if len(out) > 8 {
				break
			}
		}
	}
	return out
}

// differencesV2 lists how a parsed v2 font differs from loadFntV2 with LoadFntSff.
func differencesV2(f *FontV2, o *oracleFnt) []string {
	var out []string
	add := func(format string, args ...any) { out = append(out, fmt.Sprintf(format, args...)) }
	if f.Size != (Point{int(o.Size[0]), int(o.Size[1])}) {
		add("size %v, Ikemen GO %v", f.Size, o.Size)
	}
	if f.Spacing != (Point{int(o.Spacing[0]), int(o.Spacing[1])}) {
		add("spacing %v, Ikemen GO %v", f.Spacing, o.Spacing)
	}
	if f.Offset != (Point{int(o.offset[0]), int(o.offset[1])}) {
		add("offset %v, Ikemen GO %v", f.Offset, o.offset)
	}
	if f.Colors != int(o.colors) {
		add("colors %d, Ikemen GO %d", f.Colors, o.colors)
	}
	if f.Type != o.Type || f.BankType != o.BankType {
		add("type %q/%q, Ikemen GO %q/%q", f.Type, f.BankType, o.Type, o.BankType)
	}
	for bank, glyphs := range o.images {
		for r, want := range glyphs {
			got, ok := f.Banks[int(bank)][r]
			if !ok || got.Width != int(want.w) || got.AxisX != want.axisX || got.Group != want.group || got.Image != want.image {
				add("bank %d glyph %U is %+v, Ikemen GO width %d axis %d sprite %d,%d", bank, r, got, want.w, want.axisX, want.group, want.image)
				if len(out) > 8 {
					return out
				}
			}
		}
	}
	for bank, glyphs := range f.Banks {
		if len(glyphs) != len(o.images[int32(bank)]) {
			add("bank %d has %d glyphs, Ikemen GO %d", bank, len(glyphs), len(o.images[int32(bank)]))
		}
	}
	return out
}

func TestOracle_AgreesWithTheV1ReaderOnTheElecbyteFonts(t *testing.T) {
	files, err := filepath.Glob("testdata/elecbyte/*.fnt")
	if err != nil || len(files) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Parse(data)
			if err != nil {
				t.Fatal(err)
			}
			want, err := oracleLoadV1(data)
			if err != nil {
				t.Fatal(err)
			}

			if diffs := differencesV1(got, want); len(diffs) != 0 {
				t.Errorf("differences from Ikemen GO:\n%s", strings.Join(diffs, "\n"))
			}
		})
	}
}

func TestOracle_AgreesWithTheV2ReaderOnTheElecbyteFonts(t *testing.T) {
	for _, name := range []string{"f-4x6", "num1", "font2"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("testdata/elecbyte", name+".def")
			def, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			got, err := LoadV2(path)
			if err != nil {
				t.Fatal(err)
			}
			want, err := oracleLoadV2(def, oracleSheetsBeside(path))
			if err != nil {
				t.Fatal(err)
			}

			if diffs := differencesV2(got, want); len(diffs) != 0 {
				t.Errorf("differences from Ikemen GO:\n%s", strings.Join(diffs, "\n"))
			}
		})
	}
}

// num1's digits are 9 wide with a spacing of 1 (read from the file's [Def] and [Map] by hand): "111" is
// 9 + 1 + 9 + 1 + 9 = 29, and so is "1 1", a space being the font's Size.x (9) wide.
func TestOracle_MeasuresATextAsTextWidthDoes(t *testing.T) {
	data, err := os.ReadFile("testdata/elecbyte/num1.fnt")
	if err != nil {
		t.Fatal(err)
	}
	o, err := oracleLoadV1(data)
	if err != nil {
		t.Fatal(err)
	}

	for text, want := range map[string]int32{"111": 29, "1 1": 29, "1": 9, "": 0} {
		if got := o.textWidth(text, 0, 0); got != want {
			t.Errorf("width of %q = %d, want %d", text, got, want)
		}
	}
}
