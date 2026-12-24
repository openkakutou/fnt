package fnt

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// v1Doc builds a v1 font of a w x h strip (the palette and pixels of parse_test.go's helpers) and its text.
func v1Doc(t *testing.T, w, h int, text string) (*DocumentV1, []byte, []byte) {
	t.Helper()
	pcx := buildPCXBlock(t, w, h, stripPixels(w, h), testPalette())
	data := buildFnt(pcx, text)
	doc, err := ReadDocumentV1(data)
	if err != nil {
		t.Fatal(err)
	}
	return doc, data, pcx
}

func mustBytes(t *testing.T, doc *DocumentV1) []byte {
	t.Helper()
	out, err := doc.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A font nothing was changed in is written as the bytes it was read from, whatever they hold: the real fonts,
// a text with CRLF line ends, a gap between the blocks and bytes after them.
func TestDocumentV1_Bytes_IsTheFileItself_WhenNothingChanged(t *testing.T) {
	files, _ := filepath.Glob("testdata/elecbyte/*.fnt")
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := ReadDocumentV1(data)
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if got := mustBytes(t, doc); !bytes.Equal(got, data) {
			t.Errorf("%s: written back differently (%d bytes against %d)", file, len(got), len(data))
		}
	}
	pcx := buildPCXBlock(t, 8, 4, stripPixels(8, 4), testPalette())
	odd := buildFnt(pcx, "[Def]\r\nSize = 4,4\r\n[Map]\r\nA\r\n")
	odd = append(odd, "trailer bytes"...)
	doc, err := ReadDocumentV1(odd)
	if err != nil {
		t.Fatal(err)
	}
	if got := mustBytes(t, doc); !bytes.Equal(got, odd) {
		t.Errorf("a file with a trailer was written back differently")
	}
}

const sizeText = "[Def]\r\n; the size\r\nSize = 3,6 ;keep this\r\nSpacing = 1,0\r\nFoo = bar\r\n\r\n[Map]\r\nA\r\nB 3 4\r\n"

// Only the line of the changed key changes: its value, with the key's spelling and what follows the value; the
// comment, the unknown key and the rest stay, the blocks move and the header says where they are.
func TestDocumentV1_Bytes_ChangesOnlyTheLineOfTheKeyThatChanged(t *testing.T) {
	doc, _, pcx := v1Doc(t, 8, 4, sizeText)
	doc.Font.Spacing = Point{10, 0}
	doc.Font.Size.Y = 9

	got := mustBytes(t, doc)

	want := buildFnt(pcx, strings.Replace(strings.Replace(sizeText, "Size = 3,6 ;keep this", "Size = 3,9 ;keep this", 1), "Spacing = 1,0", "Spacing = 10,0", 1))
	if !bytes.Equal(got, want) {
		t.Errorf("written\n%q\nwant\n%q", got[len(got)-len(sizeText)-2:], want[len(want)-len(sizeText)-2:])
	}
}

func TestDocumentV1_Bytes_AddsTheKeyAFontDidNotWrite(t *testing.T) {
	doc, _, pcx := v1Doc(t, 8, 4, sizeText)
	doc.Font.Offset = Point{2, -1}
	doc.Font.Colors = 16

	got := mustBytes(t, doc)

	// after the last line of the section that holds a key, in the order of the fields
	wantText := strings.Replace(sizeText, "Foo = bar\r\n", "Foo = bar\r\nOffset = 2,-1\r\nColors = 16\r\n", 1)
	if want := buildFnt(pcx, wantText); !bytes.Equal(got, want) {
		t.Errorf("written text\n%q\nwant\n%q", got[len(got)-len(wantText)-2:], wantText)
	}
}

func TestDocumentV1_Bytes_RewritesTheTypeInTheSpellingOfTheModel(t *testing.T) {
	doc, _, pcx := v1Doc(t, 8, 4, "[Def]\nSize = 3,6\nType = Fixed\n")
	doc.Font.Type = "variable"

	got := mustBytes(t, doc)

	if want := buildFnt(pcx, "[Def]\nSize = 3,6\nType = variable\n"); !bytes.Equal(got, want) {
		t.Errorf("written %q, want %q", got, want)
	}
}

// The font written reads, by Ikemen GO's rules and by the library's, as the model that was edited.
func assertReadsAs(t *testing.T, written []byte, model *Font) {
	t.Helper()
	got, err := Parse(written)
	if err != nil {
		t.Fatalf("Parse of the written font: %v", err)
	}
	if got.Size != model.Size || got.Spacing != model.Spacing || got.Offset != model.Offset || got.Colors != model.Colors || got.Type != model.Type {
		t.Errorf("def fields read back %v %v %v %d %q, want %v %v %v %d %q",
			got.Size, got.Spacing, got.Offset, got.Colors, got.Type, model.Size, model.Spacing, model.Offset, model.Colors, model.Type)
	}
	if len(got.Glyphs) != len(model.Glyphs) {
		t.Errorf("%d glyphs read back, want %d", len(got.Glyphs), len(model.Glyphs))
	}
	for r, g := range model.Glyphs {
		if got.Glyphs[r] != g {
			t.Errorf("glyph %q read back %+v, want %+v", r, got.Glyphs[r], g)
		}
	}
	if !bytes.Equal(got.Image.Pixels, model.Image.Pixels) || got.Image.Palette != model.Image.Palette {
		t.Errorf("image or palette read back differently")
	}
	ref, err := oracleLoadV1(written)
	if err != nil {
		t.Fatalf("Ikemen GO refuses the written font: %v", err)
	}
	if diffs := differencesV1(got, ref); len(diffs) != 0 {
		t.Errorf("Ikemen GO reads it differently:\n%s", strings.Join(diffs, "\n"))
	}
}

const mapText = "[Def]\nSize = 3,6\n[Map]\nA\nB\nC 20\nD\n"

// A glyph of a [Map] changed: its line says its own x and width, and the lines after it say what they
// said before, with a position of their own only where the running offset no longer gives it.
func TestDocumentV1_Bytes_RewritesAGlyphLineAndOnlyTheLinesItShifts(t *testing.T) {
	cases := []struct {
		name, want string
		edit       func(*Font)
	}{
		{"width of a glyph before an implicit one", "[Def]\nSize = 3,6\n[Map]\nA 0 5\nB 3 3\nC 20\nD\n",
			func(f *Font) { f.Glyphs['A'] = Glyph{X: 0, Width: 5} }},
		{"width of a glyph before an explicit one", "[Def]\nSize = 3,6\n[Map]\nA\nB 3 5\nC 20\nD\n",
			func(f *Font) { f.Glyphs['B'] = Glyph{X: 3, Width: 5} }},
		{"removed glyph", "[Def]\nSize = 3,6\n[Map]\nA\nB\nD 23 3\n",
			func(f *Font) { delete(f.Glyphs, 'C') }},
		{"added glyph", "[Def]\nSize = 3,6\n[Map]\nA\nB\nC 20\nD\n0x45 30 4\n",
			func(f *Font) { f.Glyphs['E'] = Glyph{X: 30, Width: 4} }},
		{"size changed under implicit widths", "[Def]\nSize = 4,6\n[Map]\nA 0 3\nB 3 3\nC 20 3\nD 23 3\n",
			func(f *Font) { f.Size.X = 4 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc, _, pcx := v1Doc(t, 40, 6, mapText)
			tc.edit(doc.Font)

			got := mustBytes(t, doc)

			if want := buildFnt(pcx, tc.want); !bytes.Equal(got, want) {
				t.Errorf("written text %q, want %q", got[32+len(pcx):], tc.want)
			}
			assertReadsAs(t, got, doc.Font)
		})
	}
}

func TestDocumentV1_Bytes_KeepsTheCommentOfAGlyphLineItRewrites(t *testing.T) {
	doc, _, pcx := v1Doc(t, 40, 6, "[Def]\nSize = 3,6\n[Map]\n; the letters\nA ; first\nB\n")
	doc.Font.Glyphs['A'] = Glyph{X: 0, Width: 4}

	got := mustBytes(t, doc)

	want := buildFnt(pcx, "[Def]\nSize = 3,6\n[Map]\n; the letters\nA 0 4 ; first\nB 3 3\n")
	if !bytes.Equal(got, want) {
		t.Errorf("written text %q", got[32+len(pcx):])
	}
}

// Pixels edited: the strip is encoded again, the text block is the bytes it was, and the font reads back.
func TestDocumentV1_Bytes_EncodesAnEditedStripAndLeavesTheTextAlone(t *testing.T) {
	doc, original, pcx := v1Doc(t, 16, 4, "[Def]\r\nSize = 4,4 ;x\r\n[Map]\r\nA\r\n")
	doc.Font.Image.Pixels[5] = 200
	doc.Font.Image.Pixels[40] = 0xC1 // a value that must be escaped in a run

	got := mustBytes(t, doc)

	textStart := len(original) - len("[Def]\r\nSize = 4,4 ;x\r\n[Map]\r\nA\r\n")
	if !bytes.HasSuffix(got, original[textStart:]) {
		t.Errorf("the text block changed")
	}
	if bytes.Equal(got[32:32+len(pcx)], pcx) {
		t.Error("the picture was not written again")
	}
	assertReadsAs(t, got, doc.Font)
}

func TestDocumentV1_Bytes_ChangesOnlyThePaletteBytesOfAnEditedPalette(t *testing.T) {
	doc, original, pcx := v1Doc(t, 8, 4, "[Def]\nSize = 4,4\n[Map]\nA\n")
	doc.Font.Image.Palette[7] = RGB{1, 2, 3}

	got := mustBytes(t, doc)

	if len(got) != len(original) {
		t.Fatalf("length %d, want %d", len(got), len(original))
	}
	first := 32 + len(pcx) - 768 + 7*3
	var changed []int
	for i := range got {
		if got[i] != original[i] {
			changed = append(changed, i)
		}
	}
	if len(changed) != 3 || changed[0] != first || changed[2] != first+2 {
		t.Errorf("bytes changed at %v, want the three of colour 7 from %d", changed, first)
	}
	assertReadsAs(t, got, doc.Font)
}

func TestDocumentV1_Bytes_WritesAStripOfAnotherSize(t *testing.T) {
	doc, _, _ := v1Doc(t, 8, 4, "[Def]\nSize = 4,4\n[Map]\nA\n")
	doc.Font.Image.Width, doc.Font.Image.Height = 10, 3
	doc.Font.Image.Pixels = stripPixels(10, 3)

	assertReadsAs(t, mustBytes(t, doc), doc.Font)
}

func TestDocumentV1_Bytes_RefusesToEditABlockThatOverlapsTheOther(t *testing.T) {
	pcx := buildPCXBlock(t, 8, 4, stripPixels(8, 4), testPalette())
	data := buildFnt(pcx, "[Def]\nSize = 4,4\n[Map]\nA\n")
	binary.LittleEndian.PutUint32(data[24:], 40) // the text starts inside the picture
	doc, err := ReadDocumentV1(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := mustBytes(t, doc); !bytes.Equal(got, data) {
		t.Fatal("an unchanged file is written back as it is")
	}
	doc.Font.Size = Point{9, 9}

	if _, err := doc.Bytes(); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Errorf("error = %v, want one saying the blocks overlap", err)
	}
}

func TestReadDocumentV1_RefusesWhatParseRefuses(t *testing.T) {
	if _, err := ReadDocumentV1([]byte("not a font")); err == nil {
		t.Error("no error for a file that is not a font")
	}
}

// --- v2 -----------------------------------------------------------------------------------------

func TestDocumentV2_Bytes_IsTheDefinitionItself_WhenNothingChanged(t *testing.T) {
	files, _ := filepath.Glob("testdata/elecbyte/*.def")
	if len(files) == 0 {
		t.Fatal("no fixtures")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		doc := ReadDocumentV2(data)
		if got := doc.Bytes(); !bytes.Equal(got, data) {
			t.Errorf("%s: written back differently", file)
		}
	}
	bom := []byte("\xef\xbb\xbf[Def]\r\nSize=4,4\r\n; end")
	if got := ReadDocumentV2(bom).Bytes(); !bytes.Equal(got, bom) {
		t.Errorf("a definition with a BOM and no final line end was written back differently")
	}
}

const defText = "; a font\n[Def]\nType = bitmap\nSize = 3,6 ; pixels\nSpacing=1,0\nColors = 16\nFile = f.sff\nUnknown = 7\n\n[Other]\nSize = 99,99\n"

func TestDocumentV2_Bytes_ChangesOnlyTheLinesOfTheKeysThatChanged(t *testing.T) {
	doc := ReadDocumentV2([]byte(defText))
	doc.Font.Size = Point{5, 8}
	doc.Font.Spacing = Point{2, 1}
	doc.Font.Type = "fixed"

	got := string(doc.Bytes())

	want := "; a font\n[Def]\nType = fixed\nSize = 5,8 ; pixels\nSpacing=2,1\nColors = 16\nFile = f.sff\nUnknown = 7\n\n[Other]\nSize = 99,99\n"
	if got != want {
		t.Errorf("written\n%q\nwant\n%q", got, want)
	}
	reread, _ := parseDefV2([]byte(got))
	if reread.Size != doc.Font.Size || reread.Spacing != doc.Font.Spacing || reread.Type != "fixed" {
		t.Errorf("read back %v %v %q", reread.Size, reread.Spacing, reread.Type)
	}
}

func TestDocumentV2_Bytes_AddsAKeyAndTheBankType(t *testing.T) {
	doc := ReadDocumentV2([]byte(defText))
	doc.Font.Offset = Point{0, 2}
	doc.Font.BankType = "sprite"

	got := string(doc.Bytes())

	want := "; a font\n[Def]\nType = bitmap\nSize = 3,6 ; pixels\nSpacing=1,0\nColors = 16\nFile = f.sff\nUnknown = 7\nOffset = 0,2\nBankType = sprite\n\n[Other]\nSize = 99,99\n"
	if got != want {
		t.Errorf("written\n%q\nwant\n%q", got, want)
	}
}

// With several [Def] sections the font has the last value written, and Type and Colors are those of the last
// section: an edit goes where the value comes from.
func TestDocumentV2_Bytes_EditsTheSectionTheValueComesFrom(t *testing.T) {
	text := "[Def]\nType = bitmap\nSize = 3,6\nSpacing = 1,0\nFile = a.sff\n[Def]\nType = bitmap\nSpacing = 2,0\nFile = b.sff\n"
	doc := ReadDocumentV2([]byte(text))
	doc.Font.Size = Point{4, 6}
	doc.Font.Spacing = Point{3, 0}
	doc.Font.Colors = 8

	got := string(doc.Bytes())

	want := "[Def]\nType = bitmap\nSize = 4,6\nSpacing = 1,0\nFile = a.sff\n[Def]\nType = bitmap\nSpacing = 3,0\nFile = b.sff\nColors = 8\n"
	if got != want {
		t.Errorf("written\n%q\nwant\n%q", got, want)
	}
}

// The corpus fonts, when there is a corpus, are written back as they were.
func TestDocument_RoundTripsEveryFontOfTheCorpus(t *testing.T) {
	roots := corpusRoots(t)
	count := 0
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			if ext != ".fnt" && ext != ".def" {
				return nil
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			switch ext {
			case ".fnt":
				doc, err := ReadDocumentV1(data)
				if err != nil {
					t.Errorf("%s: %v", path, err)
					return nil
				}
				got, err := doc.Bytes()
				if err != nil || !bytes.Equal(got, data) {
					t.Errorf("%s: not written back as read (%v)", path, err)
				}
				count++
			case ".def":
				if !isFontDef(data) {
					return nil
				}
				if got := ReadDocumentV2(data).Bytes(); !bytes.Equal(got, data) {
					t.Errorf("%s: not written back as read", path)
				}
				count++
			}
			return nil
		})
	}
	t.Logf("%d fonts written back byte for byte", count)
}

// A real font edited every way at once still reads, by Ikemen GO's rules and the library's, as what was edited.
func TestDocumentV1_Bytes_WritesAnEditedRealFontThatIkemenGOReadsAsEdited(t *testing.T) {
	data, err := os.ReadFile("testdata/elecbyte/num1.fnt")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ReadDocumentV1(data)
	if err != nil {
		t.Fatal(err)
	}
	doc.Font.Spacing.X = 3
	doc.Font.Colors = 16
	g := doc.Font.Glyphs['1']
	doc.Font.Glyphs['1'] = Glyph{X: g.X, Width: g.Width - 2}
	delete(doc.Font.Glyphs, '9')
	doc.Font.Glyphs['x'] = Glyph{X: 0, Width: 5}
	doc.Font.Image.Pixels[3] ^= 0x0f

	assertReadsAs(t, mustBytes(t, doc), doc.Font)
}
