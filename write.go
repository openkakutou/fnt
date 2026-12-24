package fnt

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/openkakutou/sff"
)

// DocumentV1 is a v1 .fnt kept as it was read, so that writing it back changes
// nothing that was not edited: Font is the model to edit, Bytes writes it.
//
// A font nothing was changed in is written as the bytes it was read from, all
// of them (a gap between the blocks, bytes after them, the line ends). An
// edit changes its own lines or bytes only:
//   - Size, Spacing, Offset, Colors and Type rewrite the value of their key in
//     the first [Def] section, its spelling, spacing and trailing comment kept,
//     or add the line after the section's last line when the key is absent;
//   - Glyphs rewrite the line of a glyph that changed (with its comment), those
//     of the following lines that the running offset no longer gives the
//     position they had, drop the lines of a removed glyph and append the lines
//     of a new one to the first [Map] section;
//   - Image rewrites the picture block (the PCX of the strip) when the pixels
//     or the size changed, or only the 768 bytes of the palette when only that
//     changed;
//   - Ver and Ver2 rewrite the header.
//
// Comments, unknown keys and sections, and blank lines stay where they are.
// The header's offsets and lengths follow the blocks that grew or shrank.
type DocumentV1 struct {
	// Font is the font as read; edit it, then call Bytes.
	Font *Font

	raw      []byte
	base     Font
	pcx, txt span
}

// span is a block of the file as the header gives it.
type span struct{ offset, length uint64 }

func (s span) end() uint64 { return s.offset + s.length }

// ReadDocumentV1 reads a v1 .fnt as Parse does and keeps its bytes.
func ReadDocumentV1(data []byte) (*DocumentV1, error) {
	font, err := Parse(data)
	if err != nil {
		return nil, err
	}
	doc := &DocumentV1{Font: font, raw: slices.Clone(data), base: cloneFont(font)}
	doc.pcx = span{uint64(binary.LittleEndian.Uint32(data[16:20])), uint64(binary.LittleEndian.Uint32(data[20:24]))}
	doc.txt = span{uint64(binary.LittleEndian.Uint32(data[24:28])), uint64(binary.LittleEndian.Uint32(data[28:32]))}
	return doc, nil
}

func cloneFont(f *Font) Font {
	c := *f
	c.Glyphs = maps.Clone(f.Glyphs)
	c.Image.Pixels = slices.Clone(f.Image.Pixels)
	return c
}

func (d *DocumentV1) textChanged() bool {
	b, f := &d.base, d.Font
	return b.Size != f.Size || b.Spacing != f.Spacing || b.Offset != f.Offset || b.Colors != f.Colors ||
		b.Type != f.Type || !maps.Equal(b.Glyphs, f.Glyphs)
}

func (d *DocumentV1) pixelsChanged() bool {
	b, f := &d.base.Image, &d.Font.Image
	return b.Width != f.Width || b.Height != f.Height || !slices.Equal(b.Pixels, f.Pixels)
}

func (d *DocumentV1) paletteChanged() bool { return d.base.Image.Palette != d.Font.Image.Palette }

func (d *DocumentV1) headerChanged() bool {
	return d.base.Ver != d.Font.Ver || d.base.Ver2 != d.Font.Ver2
}

// Bytes writes the font. It is the bytes the font was read from when nothing
// was edited; an edit of a file whose picture and text blocks overlap, or run
// into the header, is refused.
func (d *DocumentV1) Bytes() ([]byte, error) {
	text, pcx := d.textChanged(), d.pixelsChanged() || d.paletteChanged()
	if !text && !pcx && !d.headerChanged() {
		return slices.Clone(d.raw), nil
	}
	size := uint64(len(d.raw))
	textEnd := min(d.txt.end(), size)
	if d.pcx.offset < headerSize || (d.txt.length > 0 && d.txt.offset < headerSize) ||
		(d.txt.length > 0 && d.pcx.offset < textEnd && d.txt.offset < d.pcx.end()) {
		return nil, errors.New("fnt: the picture and text blocks overlap or run into the header, an edit cannot be written")
	}
	newText := string(d.raw[min(d.txt.offset, size):textEnd])
	if text {
		var err error
		newText, err = d.editText(newText)
		if err != nil {
			return nil, err
		}
	}
	newPCX := d.raw[d.pcx.offset:d.pcx.end()]
	if pcx {
		var err error
		newPCX, err = d.editPCX(newPCX)
		if err != nil {
			return nil, err
		}
	}
	out := d.assemble(newPCX, newText, text)
	binary.LittleEndian.PutUint16(out[12:], d.Font.Ver)
	binary.LittleEndian.PutUint16(out[14:], d.Font.Ver2)
	return out, nil
}

// assemble puts the two blocks back where they were, the bytes between and
// around them untouched, and tells the header where they are and how long.
func (d *DocumentV1) assemble(pcx []byte, text string, textEdited bool) []byte {
	type block struct {
		old     span
		bytes   []byte
		edited  bool
		isPCX   bool
		address *uint32
	}
	size := uint64(len(d.raw))
	textOld := span{min(d.txt.offset, size), min(d.txt.end(), size) - min(d.txt.offset, size)}
	blocks := []block{{old: d.pcx, bytes: pcx, isPCX: true}, {old: textOld, bytes: []byte(text), edited: textEdited}}
	if blocks[1].old.offset < blocks[0].old.offset {
		blocks[0], blocks[1] = blocks[1], blocks[0]
	}
	var out []byte
	out = append(out, d.raw[:headerSize]...)
	cursor := uint64(headerSize)
	delta := int64(0)
	for _, b := range blocks {
		out = append(out, d.raw[cursor:b.old.offset]...)
		start := uint64(int64(b.old.offset) + delta)
		out = append(out, b.bytes...)
		delta += int64(len(b.bytes)) - int64(b.old.length)
		cursor = b.old.end()
		offsetField, lengthField := 16, 20
		if !b.isPCX {
			offsetField, lengthField = 24, 28
		}
		binary.LittleEndian.PutUint32(out[offsetField:], uint32(start))
		if b.isPCX || b.edited {
			binary.LittleEndian.PutUint32(out[lengthField:], uint32(len(b.bytes)))
		}
	}
	return append(out, d.raw[cursor:]...)
}

// editPCX is the picture block with the edited pixels (the strip encoded again,
// with its header) and palette.
func (d *DocumentV1) editPCX(block []byte) ([]byte, error) {
	img := &d.Font.Image
	out := slices.Clone(block)
	if d.pixelsChanged() {
		if img.Width <= 0 || img.Height <= 0 || len(img.Pixels) != img.Width*img.Height {
			return nil, fmt.Errorf("fnt: the image is %dx%d but holds %d pixels", img.Width, img.Height, len(img.Pixels))
		}
		encoded, err := sff.EncodePCX(&sff.PCXImage{Width: img.Width, Height: img.Height, BytesPerPixel: 1, Pixels: img.Pixels})
		if err != nil {
			return nil, fmt.Errorf("fnt: encoding the picture: %w", err)
		}
		out = append(encoded, out[len(out)-paletteSize:]...)
	}
	palette := out[len(out)-paletteSize:]
	for i, c := range img.Palette {
		palette[i*3], palette[i*3+1], palette[i*3+2] = c.R, c.G, c.B
	}
	return out, nil
}

// editText writes the edited [Def] values and [Map] glyphs into the text block.
func (d *DocumentV1) editText(text string) (string, error) {
	lines := strings.Split(text, "\n")
	lines = editDefLines(lines, &d.base, d.Font, false)
	var err error
	lines, err = d.editMapLines(lines)
	if err != nil {
		return "", err
	}
	return strings.Join(lines, "\n"), nil
}

// sectionSpan is a section of the lines: the header and the body [start, end).
type sectionSpan struct{ header, start, end int }

// sectionsNamed finds the sections of that name in raw lines, a body running to
// the next line that starts with "[" once trimmed, as readSection reads it.
func sectionsNamed(lines []string, name string) []sectionSpan {
	var out []sectionSpan
	for i := 0; i < len(lines); i++ {
		if sectionName(strings.TrimSpace(lines[i])) != name {
			continue
		}
		end := i + 1
		for end < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[end]), "[") {
			end++
		}
		out = append(out, sectionSpan{header: i, start: i + 1, end: end})
	}
	return out
}

// firstSectionIndex is the line of the first section header named name, -1 when
// there is none.
func firstSectionIndex(lines []string, name string) int {
	found := sectionsNamed(lines, name)
	if len(found) == 0 {
		return -1
	}
	return found[0].header
}

// keyLine is the line of the first occurrence of key in the body, -1 when absent.
func keyLine(lines []string, sec sectionSpan, key string) int {
	for i := sec.start; i < sec.end; i++ {
		code := strings.TrimSpace(strings.SplitN(lines[i], ";", 2)[0])
		end := strings.IndexAny(code, "= \t")
		if end > 0 && strings.ToLower(code[:end]) == key {
			return i
		}
	}
	return -1
}

// lastContent is the last line of the body that is neither blank nor a comment,
// or the header when there is none.
func lastContent(lines []string, sec sectionSpan) int {
	last := sec.header
	for i := sec.start; i < sec.end; i++ {
		code := strings.TrimSpace(strings.SplitN(lines[i], ";", 2)[0])
		if code != "" {
			last = i
		}
	}
	return last
}

// lineEnd is the "\r" a line has before its "\n", for the lines written next to it.
func lineEnd(line string) string {
	if strings.HasSuffix(line, "\r") {
		return "\r"
	}
	return ""
}

// withValue is line with the value of its key replaced: the key, the spacing
// around "=" and what follows the value (spaces, a comment, the "\r") stay.
func withValue(line, value string) string {
	commentAt := strings.Index(line, ";")
	code, tail := line, ""
	if commentAt >= 0 {
		code, tail = line[:commentAt], line[commentAt:]
	}
	equal := strings.Index(code, "=")
	if equal < 0 {
		key := strings.TrimSpace(code)
		if end := strings.IndexAny(key, " \t"); end > 0 {
			key = key[:end]
		}
		lead := code[:len(code)-len(strings.TrimLeft(code, " \t"))]
		rest := code[len(lead)+len(key):]
		trail := rest[len(strings.TrimRight(rest, " \t\r")):]
		return lead + key + " = " + value + trail + tail
	}
	head, rawValue := code[:equal+1], code[equal+1:]
	lead := rawValue[:len(rawValue)-len(strings.TrimLeft(rawValue, " \t"))]
	trail := rawValue[len(strings.TrimRight(rawValue, " \t\r")):]
	return head + lead + value + trail + tail
}

// setKey writes key = value in the section: over the line of the key when it has
// one, else after the section's last line.
func setKey(lines []string, sec sectionSpan, key, name, value string) []string {
	if at := keyLine(lines, sec, key); at >= 0 {
		lines[at] = withValue(lines[at], value)
		return lines
	}
	last := lastContent(lines, sec)
	added := name + " = " + value + lineEnd(lines[last])
	return slices.Insert(lines, last+1, added)
}

func point(p Point) string { return fmt.Sprintf("%d,%d", p.X, p.Y) }

// defKey is a [Def] value the model edits.
type defKey struct {
	key, name string
	changed   func(base, font *Font) bool
	value     func(font *Font) string
}

var defKeys = []defKey{
	{"size", "Size", func(b, f *Font) bool { return b.Size != f.Size }, func(f *Font) string { return point(f.Size) }},
	{"spacing", "Spacing", func(b, f *Font) bool { return b.Spacing != f.Spacing }, func(f *Font) string { return point(f.Spacing) }},
	{"offset", "Offset", func(b, f *Font) bool { return b.Offset != f.Offset }, func(f *Font) string { return point(f.Offset) }},
	{"colors", "Colors", func(b, f *Font) bool { return b.Colors != f.Colors }, func(f *Font) string { return fmt.Sprint(f.Colors) }},
	{"type", "Type", func(b, f *Font) bool { return b.Type != f.Type }, func(f *Font) string { return f.Type }},
}

// editDefLines writes the [Def] values that changed. A v1 font has the first
// [Def] section; a v2 definition applies every one in turn, so the value of a
// key that carries over (Size, Spacing, Offset) is written where it is last
// given, and Type and Colors, which every section rewrites, in the last one.
func editDefLines(lines []string, base, font *Font, v2 bool) []string {
	for _, k := range defKeys {
		if !k.changed(base, font) {
			continue
		}
		secs := sectionsNamed(lines, "def")
		if len(secs) == 0 {
			lines = appendSection(lines, "Def")
			secs = sectionsNamed(lines, "def")
		}
		target := secs[0]
		if v2 {
			target = secs[len(secs)-1]
			if k.key != "type" && k.key != "colors" {
				for _, sec := range secs {
					if keyLine(lines, sec, k.key) >= 0 {
						target = sec
					}
				}
			}
		}
		lines = setKey(lines, target, k.key, k.name, k.value(font))
	}
	return lines
}

// appendSection adds a section header at the end of the lines, after the last non-blank one.
func appendSection(lines []string, name string) []string {
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	ending := ""
	if end > 0 {
		ending = lineEnd(lines[end-1])
	}
	return slices.Insert(lines, end, "["+name+"]"+ending)
}

// editMapLines writes the glyphs that changed into the first [Map] section.
func (d *DocumentV1) editMapLines(lines []string) ([]string, error) {
	base, font := &d.base, d.Font
	// A new Size.x changes every line that gives no width of its own.
	if maps.Equal(base.Glyphs, font.Glyphs) && base.Size.X == font.Size.X {
		return lines, nil
	}
	for r, g := range font.Glyphs {
		if g.X < 0 || g.Width < 0 || g.X > maxUint16Value || g.Width > maxUint16Value {
			return nil, fmt.Errorf("fnt: glyph %q at x %d with width %d does not fit a [Map] line", r, g.X, g.Width)
		}
	}
	secs := sectionsNamed(lines, "map")
	if len(secs) == 0 {
		lines = appendSection(lines, "Map")
		secs = sectionsNamed(lines, "map")
	}
	sec := secs[0]
	// Ikemen GO reads the [Map] with the Size.x it has so far: the first [Def] before it gives it.
	sizeW := uint16(0)
	if def := firstSectionIndex(lines, "def"); def >= 0 && def < sec.header {
		sizeW = uint16(font.Size.X)
	}
	live := map[rune]int{}
	for i := sec.start; i < sec.end; i++ {
		if char, _, _, ok := mapLine(strings.TrimSpace(lines[i]), 0, 0); ok {
			live[char] = i
		}
	}
	var body []string
	ofs := uint16(0)
	for i := sec.start; i < sec.end; i++ {
		line := lines[i]
		char, glyph, next, ok := mapLine(strings.TrimSpace(line), ofs, sizeW)
		if !ok {
			body = append(body, line)
			continue
		}
		want, kept := font.Glyphs[char]
		switch {
		case !kept:
			continue
		case live[char] != i || want == glyph:
			body = append(body, line)
			ofs = next
		default:
			explicit := explicitMapLine(line, want)
			_, _, next, _ = mapLine(strings.TrimSpace(explicit), ofs, sizeW)
			body = append(body, explicit)
			ofs = next
		}
	}
	var added []rune
	for r := range font.Glyphs {
		if _, was := base.Glyphs[r]; !was {
			added = append(added, r)
		}
	}
	slices.Sort(added)
	end := lineEnd(lines[sec.header])
	for _, r := range added {
		g := font.Glyphs[r]
		at := lastContentOf(body)
		body = slices.Insert(body, at+1, fmt.Sprintf("0x%X %d %d%s", r, g.X, g.Width, end))
	}
	out := slices.Clone(lines[:sec.start])
	out = append(out, body...)
	return append(out, lines[sec.end:]...), nil
}

// lastContentOf is the index of the last line that is neither blank nor a comment, -1 when none.
func lastContentOf(body []string) int {
	last := -1
	for i, line := range body {
		if strings.TrimSpace(strings.SplitN(line, ";", 2)[0]) != "" {
			last = i
		}
	}
	return last
}

// explicitMapLine is a [Map] line with its own x and width: the token as it was
// written, the comment and line end after it as they were.
func explicitMapLine(line string, g Glyph) string {
	commentAt := strings.Index(line, ";")
	code := line
	if commentAt >= 0 {
		code = line[:commentAt]
	}
	trimmed := strings.TrimRight(code, " \t\r")
	lead := trimmed[:len(trimmed)-len(strings.TrimLeft(trimmed, " \t"))]
	token := mapLineRe.FindStringSubmatch(code)[1]
	return fmt.Sprintf("%s%s %d %d%s", lead, token, g.X, g.Width, line[len(trimmed):])
}

// DocumentV2 is a v2 font definition kept as it was read. Its glyphs are the
// sprites of the .sff files the definition names, which the sff package
// writes: here Font holds what the text says (Size, Spacing, Offset, Colors,
// Type, BankType), and Bytes writes it back changing only the lines of the
// values that were edited, as DocumentV1 does for its [Def].
type DocumentV2 struct {
	// Font is the definition as read, without sheets or glyphs.
	Font *FontV2

	raw  []byte
	base FontV2
}

// ReadDocumentV2 reads a v2 .def as ParseV2 reads its text and keeps its bytes.
func ReadDocumentV2(def []byte) *DocumentV2 {
	font, _ := parseDefV2(def)
	return &DocumentV2{Font: font, raw: slices.Clone(def), base: *font}
}

// Bytes writes the definition: the bytes it was read from when nothing was
// edited. An edited value goes where Ikemen GO takes it from: the last [Def]
// section that gives it (Type and Colors: the last section), the line added
// after the last one of the section when the key is absent.
func (d *DocumentV2) Bytes() []byte {
	base := Font{Size: d.base.Size, Spacing: d.base.Spacing, Offset: d.base.Offset, Colors: d.base.Colors, Type: d.base.Type}
	font := Font{Size: d.Font.Size, Spacing: d.Font.Spacing, Offset: d.Font.Offset, Colors: d.Font.Colors, Type: d.Font.Type}
	bankChanged := d.base.BankType != d.Font.BankType
	changed := bankChanged
	for _, k := range defKeys {
		changed = changed || k.changed(&base, &font)
	}
	if !changed {
		return slices.Clone(d.raw)
	}
	text := string(d.raw)
	bom := ""
	if strings.HasPrefix(text, "\ufeff") {
		bom, text = "\ufeff", text[len("\ufeff"):]
	}
	lines := strings.Split(text, "\n")
	lines = editDefLines(lines, &base, &font, true)
	if bankChanged {
		secs := sectionsNamed(lines, "def")
		if len(secs) == 0 {
			lines = appendSection(lines, "Def")
			secs = sectionsNamed(lines, "def")
		}
		target := secs[len(secs)-1]
		for _, sec := range secs {
			if keyLine(lines, sec, "banktype") >= 0 {
				target = sec
			}
		}
		lines = setKey(lines, target, "banktype", "BankType", d.Font.BankType)
	}
	return []byte(bom + strings.Join(lines, "\n"))
}
