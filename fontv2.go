package fnt

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/openkakutou/sff"
)

// GlyphV2 is one character's sprite in one of the font's .sff files: Group and
// Image identify it among the Sprites of Sheets[Sheet], Width and AxisX are
// copied from it.
type GlyphV2 struct {
	Group, Image, Width, AxisX int
	// Sheet is the index in FontV2.Sheets of the file the glyph comes from.
	Sheet int
}

// SheetV2 is one .sff a v2 font loads: the File of a [Def] section, the
// BankType in force when it was loaded, and its sprites.
type SheetV2 struct {
	File     string
	BankType string
	Sprites  []sff.SpriteGroup
}

// FontV2 is a parsed v2 font: a text .def plus the sprites of its .sff files.
type FontV2 struct {
	Size, Spacing, Offset Point
	Colors                int
	// Type and BankType are those of the last [Def] section, as in Ikemen GO.
	Type, BankType string
	// File is the File of the last [Def] section that names one, a TTF
	// included. Sprites are those of the last sheet loaded: its palettes are
	// the ones the font draws with (LoadFntSff replaces the palettes at each
	// load), whichever sheet a glyph comes from; empty without sheets.
	File string
	// Banks maps a bank (sprite group) to its glyphs, keyed by the sprite's
	// image number as a rune. A glyph of a later sheet replaces one of the
	// same bank and key from an earlier sheet, as f.images[group][rune] is
	// written by each load.
	Banks   map[int]map[rune]GlyphV2
	Sprites []sff.SpriteGroup
	// Sheets are the sprite files loaded, in the order of the [Def] sections
	// that name them.
	Sheets []SheetV2
}

// v2Load is what Ikemen GO's loadDefInfo loads while it reads a [Def]
// section: the File, with the Type and BankType in force at that moment.
type v2Load struct {
	file, kind, bankType string
}

// sheet reports whether the load reads a sprite file: a truetype section
// loads a TTF instead (LoadFntTtf), which has no sprites here.
func (l v2Load) sheet() bool { return l.kind != "truetype" }

// ParseV2 parses a v2 .def whose sprites are in sffData, the one sprite file a
// definition names; a definition that names several is refused, ParseV2Files
// reads them. Like Ikemen GO's loadFntV2 (src/font.go) it reads only the
// [Def] sections and ignores the others. Each [Def] section is applied in turn
// as loadDefInfo does: Type and Colors are rewritten by every section (absent
// gives "" and 1), while Size, Spacing, Offset and BankType keep their value
// when the key is absent.
// A truetype section has no sprites, sffData may be nil and no glyphs are
// built (Ikemen GO loads the TTF named by File instead). Otherwise a File
// needs sffData, and no File gives no glyphs, as Ikemen GO skips loading.
func ParseV2(def []byte, sffData io.ReaderAt) (*FontV2, error) {
	font, loads := parseDefV2(def)
	var sheets []v2Load
	for _, load := range loads {
		if load.sheet() {
			sheets = append(sheets, load)
		}
	}
	switch {
	case len(sheets) == 0:
		return font, nil
	case len(sheets) > 1:
		return nil, fmt.Errorf("fnt: the definition names %d sprite files, ParseV2Files reads them", len(sheets))
	case sffData == nil:
		return nil, fmt.Errorf("fnt: font %q needs the sff data of %q", font.Type, sheets[0].file)
	}
	err := font.loadSheet(sheets[0], sffData)
	if err != nil {
		return nil, fmt.Errorf("fnt: reading %q: %w", sheets[0].file, err)
	}
	return font, nil
}

// ParseV2Files parses a v2 .def and, as loadDefInfo does, loads the file of
// every [Def] section that names one, in order, each with the Type and
// BankType of its own section (open gives the bytes of a file by the name the
// section writes). A truetype section loads no sprites. A file that cannot be
// opened or read is an error naming it (Ikemen GO panics).
func ParseV2Files(def []byte, open func(file string) (io.ReaderAt, error)) (*FontV2, error) {
	font, loads := parseDefV2(def)
	for _, load := range loads {
		if !load.sheet() {
			continue
		}
		sheet, err := open(load.file)
		if err != nil {
			return nil, fmt.Errorf("fnt: opening sff %q: %w", load.file, err)
		}
		err = font.loadSheet(load, sheet)
		if err != nil {
			// A file opened from disk says its own path.
			name := load.file
			if named, ok := sheet.(interface{ Name() string }); ok {
				name = named.Name()
			}
			return nil, fmt.Errorf("fnt: reading sff %q: %w", name, err)
		}
	}
	return font, nil
}

// V2SpriteFile returns the File of the last [Def] section that names one and
// whether its sprites must be read: needed is false for a truetype font and
// when no section has a File. A definition naming several sprite files is read
// with V2SpriteFiles and ParseV2Files.
func V2SpriteFile(def []byte) (file string, needed bool) {
	_, loads := parseDefV2(def)
	if len(loads) == 0 {
		return "", false
	}
	last := loads[len(loads)-1]
	return last.file, last.sheet()
}

// V2SpriteFiles returns the sprite files a v2 .def loads, in order: the File of
// each [Def] section that names one, except those of a truetype section.
func V2SpriteFiles(def []byte) []string {
	_, loads := parseDefV2(def)
	var files []string
	for _, load := range loads {
		if load.sheet() {
			files = append(files, load.file)
		}
	}
	return files
}

// parseDefV2 reads the [Def] sections of a v2 .def (loadFntV2, loadDefInfo).
// BankType defaults to "palette" as in Ikemen GO's newFnt. loads has one entry
// per section with a File, in file order.
func parseDefV2(def []byte) (font *FontV2, loads []v2Load) {
	text := strings.TrimPrefix(string(def), "\ufeff")
	lines := splitAndTrim(text, "\n")
	shared := Font{}
	font = &FontV2{BankType: "palette", Banks: map[int]map[rune]GlyphV2{}}
	i := 0
	for i < len(lines) {
		name := sectionName(lines[i])
		i++
		if name != "def" {
			continue
		}
		var section map[string]string
		section, i = readSection(lines, i)
		applyDef(section, &shared)
		bankType, hasBankType := section["banktype"]
		if hasBankType {
			font.BankType = strings.ToLower(bankType)
		}
		file := section["file"]
		if file != "" {
			font.File = file
			loads = append(loads, v2Load{file: file, kind: shared.Type, bankType: font.BankType})
		}
	}
	font.Size, font.Spacing, font.Offset = shared.Size, shared.Spacing, shared.Offset
	font.Colors, font.Type = shared.Colors, shared.Type
	return font, loads
}

// loadSheet mirrors LoadFntSff for one file: a sprite becomes a glyph, keyed by
// its image number, when its group is 0 or the load's BankType is "sprite". For
// a repeated group and image inside the file the first sprite wins: Ikemen GO's
// loadSff (src/image.go) logs "Duplicate sprite key" and ignores the later
// one. A glyph of an earlier file with the same bank and key is replaced.
//
// Palettes are not resolved here: with BankType "palette", bank n uses the
// palette (0, n) of the last sheet (palette 0 when absent), which Sprites lets
// callers look up through the sff package.
func (f *FontV2) loadSheet(load v2Load, sffData io.ReaderAt) error {
	groups, err := sff.Load(sffData)
	if err != nil {
		return err
	}
	index := len(f.Sheets)
	f.Sheets = append(f.Sheets, SheetV2{File: load.file, BankType: load.bankType, Sprites: groups})
	f.Sprites = groups
	seen := map[[2]int]bool{}
	for _, group := range groups {
		for _, sprite := range group.Sprites {
			key := [2]int{sprite.Group, sprite.Image}
			if seen[key] {
				continue
			}
			seen[key] = true
			if sprite.Group != 0 && load.bankType != "sprite" {
				continue
			}
			bank := f.Banks[sprite.Group]
			if bank == nil {
				bank = map[rune]GlyphV2{}
				f.Banks[sprite.Group] = bank
			}
			bank[rune(sprite.Image)] = GlyphV2{
				Group: sprite.Group, Image: sprite.Image,
				Width: sprite.Width, AxisX: sprite.AxisX, Sheet: index,
			}
		}
	}
	return nil
}

// LoadV2 reads a v2 .def file and the .sff named by the File key of each of
// its [Def] sections (ParseV2Files).
//
// Ikemen GO resolves File with SearchFile over the .def directory, the
// motif directory, the working directory and "data/", under "font/". This
// resolves it beside the .def only: "\" is a separator, each component
// matches exactly or else case-insensitively, and a path that is absolute,
// contains "..", or crosses a symlink is refused. A missing or unreadable
// file is an error naming the path (Ikemen GO panics).
func LoadV2(defPath string) (*FontV2, error) {
	def, err := os.ReadFile(defPath)
	if err != nil {
		return nil, fmt.Errorf("fnt: reading %q: %w", defPath, err)
	}
	dir := filepath.Dir(defPath)
	var opened []*os.File
	defer func() {
		for _, file := range opened {
			file.Close()
		}
	}()
	open := func(name string) (io.ReaderAt, error) {
		path, err := resolveBeside(dir, name)
		if err != nil {
			return nil, err
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		opened = append(opened, file)
		return file, nil
	}
	return ParseV2Files(def, open)
}

// resolveBeside finds the file named by a .def File value under dir.
func resolveBeside(dir, name string) (string, error) {
	normalized := strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(normalized, "/") || filepath.IsAbs(normalized) {
		return "", fmt.Errorf("fnt: sff %q lies outside the font directory", name)
	}
	parts := strings.Split(normalized, "/")
	for _, part := range parts {
		if part == ".." {
			return "", fmt.Errorf("fnt: sff %q lies outside the font directory", name)
		}
	}
	current := dir
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		next, err := matchEntry(current, part)
		if err != nil {
			return "", fmt.Errorf("fnt: sff %q not found in %q: %w", name, dir, err)
		}
		info, err := os.Lstat(next)
		if err != nil {
			return "", fmt.Errorf("fnt: sff %q not found in %q: %w", name, dir, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("fnt: sff %q goes through the symlink %q", name, next)
		}
		current = next
	}
	return current, nil
}

// matchEntry returns dir/name when it exists, else the entry of dir whose
// name equals name ignoring case.
func matchEntry(dir, name string) (string, error) {
	exact := filepath.Join(dir, name)
	_, err := os.Lstat(exact)
	if err == nil {
		return exact, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), name) {
			return filepath.Join(dir, entry.Name()), nil
		}
	}
	return "", fs.ErrNotExist
}
