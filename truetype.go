package fnt

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

// TrueTypeDef is a font definition for a TrueType or OpenType file, the keys of a [Def] section that
// Ikemen GO's loadDefInfo reads for "Type = truetype" (src/font.go:402-452).
type TrueTypeDef struct {
	// File is the .ttf or .otf, a path as the .def writes it.
	File string
	// Size is the height in pixels (Y) that LoadFntTtf draws the font at, and the width (X) of a cell.
	Size Point
	// Spacing and Offset move each glyph; either may be negative.
	Spacing, Offset Point
	// Colors is the number of colours of the font's palette, 1 to 255; 0 leaves the key out.
	Colors int
	// BankType is "palette" or "sprite"; empty leaves the key out.
	BankType string
}

// WriteTrueTypeDef writes the .def text of a TrueType font: a [Def] section with Type, File, Size,
// Spacing, Offset and, when set, Colors and BankType, one key a line. ParseV2 reads it back to the
// same values (with a nil sprite file: a TrueType section has none). It refuses what Ikemen GO would
// read differently: a File that is not a .ttf or .otf name, or has a line break or a ";", which starts a
// comment; a Size over 65535 (Ikemen GO clamps it); a negative Size or Colors outside 1 to 255.
func WriteTrueTypeDef(def TrueTypeDef) ([]byte, error) {
	file := strings.TrimSpace(def.File)
	lower := strings.ToLower(file)
	switch {
	case file == "":
		return nil, errors.New("fnt: a TrueType font needs a File")
	case strings.ContainsAny(file, "\r\n;"):
		return nil, fmt.Errorf("fnt: File %q has a line break or a \";\", which Ikemen GO reads as the end of the line or a comment", file)
	case !strings.HasSuffix(lower, ".ttf") && !strings.HasSuffix(lower, ".otf"):
		return nil, fmt.Errorf("fnt: File %q is not a .ttf or .otf", file)
	case def.Size.X < 0 || def.Size.Y < 0 || def.Size.X > math.MaxUint16 || def.Size.Y > math.MaxUint16:
		return nil, fmt.Errorf("fnt: Size %d,%d is outside 0 to %d", def.Size.X, def.Size.Y, math.MaxUint16)
	case def.Colors < 0 || def.Colors > 255:
		return nil, fmt.Errorf("fnt: Colors %d is outside 1 to 255", def.Colors)
	}
	bank := strings.ToLower(strings.TrimSpace(def.BankType))
	if bank != "" && bank != "palette" && bank != "sprite" {
		return nil, fmt.Errorf("fnt: BankType %q is not palette or sprite", def.BankType)
	}
	var b strings.Builder
	b.WriteString("[Def]\nType = truetype\n")
	fmt.Fprintf(&b, "File = %s\n", file)
	fmt.Fprintf(&b, "Size = %d,%d\n", def.Size.X, def.Size.Y)
	fmt.Fprintf(&b, "Spacing = %d,%d\n", def.Spacing.X, def.Spacing.Y)
	fmt.Fprintf(&b, "Offset = %d,%d\n", def.Offset.X, def.Offset.Y)
	if def.Colors > 0 {
		fmt.Fprintf(&b, "Colors = %d\n", def.Colors)
	}
	if bank != "" {
		fmt.Fprintf(&b, "BankType = %s\n", bank)
	}
	return []byte(b.String()), nil
}

// KeyLine is one "key = value" line of a [Def] section of a v2 .def.
type KeyLine struct {
	// Section is the place of the [Def] section among the [Def] sections of the file.
	Section int `json:"section"`
	// Key is the key in lower case, Value its text without the comment.
	Key   string `json:"key"`
	Value string `json:"value"`
	// Line is the 1-based line in the source; a byte order mark is not a line.
	Line int `json:"line"`
	// Counts is true for the line Ikemen GO takes the key from: the first of a key in its section.
	Counts bool `json:"counts"`
}

// V2KeyLines lists, in file order, every key line of every [Def] section of a v2 .def with its line, so that an
// editor can say where a value was read from and which of two lines of the same key is read.
func V2KeyLines(def []byte) []KeyLine {
	text := strings.TrimPrefix(string(def), "\ufeff")
	lines := splitAndTrim(text, "\n")
	var out []KeyLine
	section := -1
	seen := map[string]bool{}
	inDef := false
	for i, line := range lines {
		if len(line) > 0 && line[0] == '[' {
			inDef = sectionName(line) == "def"
			if inDef {
				section++
				seen = map[string]bool{}
			}
			continue
		}
		if !inDef {
			continue
		}
		body := strings.TrimSpace(strings.SplitN(line, ";", 2)[0])
		end := strings.IndexAny(body, "= \t")
		if end <= 0 {
			continue
		}
		key := strings.ToLower(body[:end])
		value := ""
		if equal := strings.Index(body, "="); equal >= 0 {
			value = strings.TrimSpace(body[equal+1:])
		}
		out = append(out, KeyLine{Section: section, Key: key, Value: value, Line: i + 1, Counts: !seen[key]})
		seen[key] = true
	}
	return out
}
