package fnt

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openkakutou/sff"
)

// derivedSheet is a small sff v2 of 1 x 1 raw sprites: one (group, image) of each spec, its width the
// spec's, so a glyph can be told by its sheet.
type sheetSprite struct{ group, image, width, axisX int }

func derivedSheet(t *testing.T, sprites ...sheetSprite) []byte {
	t.Helper()
	var list []sff.V2WriteSprite
	for _, s := range sprites {
		list = append(list, sff.V2WriteSprite{
			Group: s.group, Image: s.image, Width: s.width, Height: 1, AxisX: s.axisX,
			Format: sff.V2FormatRaw, ColorDepth: 8, PixelData: make([]byte, s.width),
		})
	}
	colors := make([]byte, 256*4)
	palettes := []sff.V2WritePalette{{Group: 0, Number: 0, ColorCount: 256, ColorData: colors}}
	var buf bytes.Buffer
	if err := sff.SerializeV2(&buf, [4]byte{0, 1, 0, 2}, list, palettes); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func sheetsOf(files map[string][]byte) func(string) (io.ReaderAt, error) {
	return func(name string) (io.ReaderAt, error) {
		data, ok := files[name]
		if !ok {
			return nil, os.ErrNotExist
		}
		return bytes.NewReader(data), nil
	}
}

// Ikemen GO's loadDefInfo loads the file of every [Def] section as it reads it (font.go:388-452), each load
// writing f.images[group][rune], so a glyph of a later file replaces one of the same key from an earlier one.
func TestParseV2Files_MergesTheGlyphsOfEveryFileLaterOnesWinning(t *testing.T) {
	def := "[Def]\nType = bitmap\nSize = 4,6\nFile = a.sff\n[Def]\nFile = b.sff\n"
	sheets := map[string][]byte{
		"a.sff": derivedSheet(t, sheetSprite{0, 65, 3, 0}, sheetSprite{0, 66, 3, 0}),
		"b.sff": derivedSheet(t, sheetSprite{0, 66, 7, 1}, sheetSprite{0, 67, 5, 0}),
	}

	font, err := ParseV2Files([]byte(def), sheetsOf(sheets))

	if err != nil {
		t.Fatal(err)
	}
	want := map[rune]GlyphV2{
		'A': {Group: 0, Image: 65, Width: 3, AxisX: 0, Sheet: 0},
		'B': {Group: 0, Image: 66, Width: 7, AxisX: 1, Sheet: 1}, // b.sff replaces a.sff's
		'C': {Group: 0, Image: 67, Width: 5, AxisX: 0, Sheet: 1},
	}
	for r, g := range want {
		if font.Banks[0][r] != g {
			t.Errorf("glyph %q = %+v, want %+v", r, font.Banks[0][r], g)
		}
	}
	if len(font.Banks[0]) != 3 {
		t.Errorf("%d glyphs, want 3", len(font.Banks[0]))
	}
	if len(font.Sheets) != 2 || font.Sheets[0].File != "a.sff" || font.Sheets[1].File != "b.sff" {
		t.Errorf("sheets = %+v, want a.sff then b.sff", font.Sheets)
	}
	if font.File != "b.sff" {
		t.Errorf("File = %q, want the last one, b.sff", font.File)
	}
}

// Each load uses the BankType in force in its own section: a section that leaves it out keeps the one before.
func TestParseV2Files_LoadsEachFileWithTheBankTypeOfItsOwnSection(t *testing.T) {
	sheets := map[string][]byte{
		"a.sff": derivedSheet(t, sheetSprite{0, 65, 3, 0}, sheetSprite{1, 65, 4, 0}),
		"b.sff": derivedSheet(t, sheetSprite{0, 66, 3, 0}, sheetSprite{2, 66, 4, 0}),
	}
	cases := []struct {
		name, def string
		groups    map[int]bool
	}{
		{"palette then sprite", "[Def]\nBankType = palette\nFile = a.sff\n[Def]\nBankType = sprite\nFile = b.sff\n", map[int]bool{0: true, 2: true}},
		{"sprite then palette", "[Def]\nBankType = sprite\nFile = a.sff\n[Def]\nBankType = palette\nFile = b.sff\n", map[int]bool{0: true, 1: true}},
		{"sprite kept by a section that says nothing", "[Def]\nBankType = sprite\nFile = a.sff\n[Def]\nFile = b.sff\n", map[int]bool{0: true, 1: true, 2: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			font, err := ParseV2Files([]byte(tc.def), sheetsOf(sheets))

			if err != nil {
				t.Fatal(err)
			}
			for group := 0; group <= 2; group++ {
				_, has := font.Banks[group]
				if has != tc.groups[group] {
					t.Errorf("group %d loaded = %v, want %v", group, has, tc.groups[group])
				}
			}
		})
	}
}

// A truetype section loads a TTF, not a sheet: the bitmap sections around it still load theirs, and the font's
// Type is that of the last section, as in Ikemen GO.
func TestParseV2Files_SkipsTheFileOfATrueTypeSection(t *testing.T) {
	def := "[Def]\nType = bitmap\nFile = a.sff\n[Def]\nType = truetype\nFile = face.ttf\n"
	opened := []string{}
	open := func(name string) (io.ReaderAt, error) {
		opened = append(opened, name)
		return sheetsOf(map[string][]byte{"a.sff": derivedSheet(t, sheetSprite{0, 65, 3, 0})})(name)
	}

	font, err := ParseV2Files([]byte(def), open)

	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(opened, ",") != "a.sff" {
		t.Errorf("opened %v, want only a.sff", opened)
	}
	if font.Type != "truetype" || len(font.Banks[0]) != 1 {
		t.Errorf("Type %q, %d glyphs, want truetype and the glyph of a.sff", font.Type, len(font.Banks[0]))
	}
}

func TestParseV2Files_NamesTheFileItCannotOpen(t *testing.T) {
	def := "[Def]\nFile = a.sff\n[Def]\nFile = gone.sff\n"
	sheets := map[string][]byte{"a.sff": derivedSheet(t, sheetSprite{0, 65, 3, 0})}

	_, err := ParseV2Files([]byte(def), sheetsOf(sheets))

	if err == nil || !strings.Contains(err.Error(), "gone.sff") {
		t.Errorf("error = %v, want one naming gone.sff", err)
	}
}

func TestParseV2Files_NamesTheFileItCannotRead(t *testing.T) {
	def := "[Def]\nFile = junk.sff\n"
	sheets := map[string][]byte{"junk.sff": []byte("not a sheet at all")}

	_, err := ParseV2Files([]byte(def), sheetsOf(sheets))

	if err == nil || !strings.Contains(err.Error(), "junk.sff") {
		t.Errorf("error = %v, want one naming junk.sff", err)
	}
}

func TestV2SpriteFiles_ListsTheFilesToOpenInOrder(t *testing.T) {
	def := []byte("[Def]\nFile = a.sff\n[Def]\nType = truetype\nFile = b.ttf\n[Def]\nType = bitmap\nFile = c.sff\n[Def]\nSize = 1,1\n")

	files := V2SpriteFiles(def)

	if strings.Join(files, ",") != "a.sff,c.sff" {
		t.Errorf("files = %v, want a.sff and c.sff", files)
	}
}

// ParseV2 is for one sheet: a definition that names several is not silently cut to one.
func TestParseV2_RefusesADefinitionThatNamesSeveralSheets(t *testing.T) {
	def := []byte("[Def]\nFile = a.sff\n[Def]\nFile = b.sff\n")

	_, err := ParseV2(def, bytes.NewReader(derivedSheet(t, sheetSprite{0, 65, 3, 0})))

	if err == nil || !strings.Contains(err.Error(), "ParseV2Files") {
		t.Errorf("error = %v, want one that points to ParseV2Files", err)
	}
}

// LoadV2 reads every file beside the .def.
func TestLoadV2_ReadsEveryFileOfADefinitionBesideIt(t *testing.T) {
	dir := t.TempDir()
	copyFixture := func(name string) {
		if err := os.WriteFile(filepath.Join(dir, name), readFixture(t, name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	copyFixture("f-4x6.sff")
	copyFixture("num1.sff")
	def := "[Def]\nType = bitmap\nSize = 3,6\nFile = f-4x6.sff\n[Def]\nFile = NUM1.SFF\n"
	path := filepath.Join(dir, "both.def")
	if err := os.WriteFile(path, []byte(def), 0o644); err != nil {
		t.Fatal(err)
	}

	font, err := LoadV2(path)

	if err != nil {
		t.Fatal(err)
	}
	if font.Banks[0]['A'].Sheet != 0 || font.Banks[0]['0'].Sheet != 1 {
		t.Errorf("A from sheet %d, 0 from sheet %d, want 0 and 1 (num1 replaces the digits)", font.Banks[0]['A'].Sheet, font.Banks[0]['0'].Sheet)
	}
	if got := font.Banks[0]['0']; got.Width != 9 {
		t.Errorf("digit 0 = %+v, want the 9 wide one of num1.sff", got)
	}
}

// The oracle (Ikemen GO's rules) reads the same glyphs from the same definition.
func TestParseV2Files_AgreesWithIkemenGOOnTwoSheets(t *testing.T) {
	def := []byte("[Def]\nType = bitmap\nSize = 4,6\nFile = a.sff\n[Def]\nBankType = sprite\nFile = b.sff\n")
	sheets := map[string][]byte{
		"a.sff": derivedSheet(t, sheetSprite{0, 65, 3, 0}, sheetSprite{0, 66, 3, 0}, sheetSprite{1, 65, 2, 0}),
		"b.sff": derivedSheet(t, sheetSprite{0, 66, 7, 1}, sheetSprite{2, 67, 5, 0}),
	}
	want, err := oracleLoadV2(def, func(name string) ([]byte, error) {
		data, ok := sheets[name]
		if !ok {
			return nil, errors.New("missing " + name)
		}
		return data, nil
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := ParseV2Files(def, sheetsOf(sheets))

	if err != nil {
		t.Fatal(err)
	}
	if diffs := differencesV2(got, want); len(diffs) != 0 {
		t.Errorf("differences from Ikemen GO:\n%s", strings.Join(diffs, "\n"))
	}
}
