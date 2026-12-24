package fnt

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/openkakutou/sff"
)

// This file is the oracle of the readers and of the writer: it loads a font by the rules of
// Ikemen GO's font.go (~/.cache/ikemen-go-ref/src/font.go: loadFnt, loadFntV1,
// loadFntV2, loadDefInfo, LoadFntSff, CharWidth, TextWidth, DrawText) and
// image.go (readPcxHeader, RlePcxDecode), line by line. It is test code: the
// product code never calls it, and it shares none of its parsing with it.
// What a v2 font needs of its .sff (the sprites' sizes, axes and pixels, and
// the palettes they resolve to) is the sff library's: that is the one thing
// this oracle does not re-read (see decision 001 of this repository).

type oracleChar struct {
	ofs, w uint16
	// v2: the sprite the glyph is
	group, image, axisX, axisY int
}

type oracleFnt struct {
	ver, ver2 uint16
	Type      string
	BankType  string
	Size      [2]uint16
	Spacing   [2]int32
	colors    int32
	offset    [2]int32
	images    map[int32]map[rune]*oracleChar

	// v1: the strip as Ikemen GO decodes it, and the palettes of its banks (0xAABBGGRR as Ikemen GO builds them)
	strip          []byte
	stripW, stripH int
	palettes       [][256]uint32
	rawPalette     []uint32

	// v2: where the glyphs are
	sffData []byte
}

func oracleSectionName(sec string) string {
	if len(sec) == 0 || sec[0] != '[' {
		return ""
	}
	sec = strings.TrimSpace(strings.SplitN(sec, ";", 2)[0])
	if sec[len(sec)-1] != ']' {
		return ""
	}
	sec = sec[1:strings.Index(sec, "]")]
	name := sec
	if i := strings.Index(sec, " "); i >= 0 {
		name = sec[:i+1]
	}
	return strings.ToLower(name)
}

func oracleSplitAndTrim(str, sep string) []string {
	ss := strings.Split(str, sep)
	for i, s := range ss {
		ss[i] = strings.TrimSpace(s)
	}
	return ss
}

func oracleAtoi(str string) int32 {
	// Ikemen GO's Atoi, see common.go
	str = strings.TrimSpace(str)
	if len(str) == 0 {
		return 0
	}
	var n int64
	negative := str[0] == '-'
	i := 0
	if str[0] == '-' || str[0] == '+' {
		i = 1
	}
	for ; i < len(str); i++ {
		if str[i] < '0' || str[i] > '9' {
			break
		}
		n = n*10 + int64(str[i]-'0')
		if n > math.MaxInt32+1 {
			n = math.MaxInt32 + 1
		}
	}
	if negative {
		n = -n
		return int32(max(n, math.MinInt32))
	}
	return int32(min(n, math.MaxInt32))
}

func oracleU16(n int32) uint16 {
	if n < 0 {
		return 0
	}
	if n > math.MaxUint16 {
		return math.MaxUint16
	}
	return uint16(n)
}

// oracleParseSection is IniSection.Parse.
func oracleParseSection(lines []string, i *int) map[string]string {
	is := map[string]string{}
	for ; *i < len(lines); *i++ {
		if len(lines[*i]) > 0 && lines[*i][0] == '[' {
			break
		}
		line := strings.TrimSpace(strings.SplitN(lines[*i], ";", 2)[0])
		ia := strings.IndexAny(line, "= \t")
		if ia > 0 {
			name := strings.ToLower(line[:ia])
			var data string
			ia = strings.Index(line, "=")
			if ia >= 0 {
				data = strings.TrimSpace(line[ia+1:])
			}
			if _, ok := is[name]; !ok {
				is[name] = data
			}
		}
	}
	return is
}

// oracleDefInfo is loadDefInfo without the file loading, which the callers do.
func (f *oracleFnt) defInfo(is map[string]string) {
	f.Type = strings.ToLower(is["type"])
	if _, ok := is["banktype"]; ok {
		f.BankType = strings.ToLower(is["banktype"])
	}
	ary := oracleSplitAndTrim(is["size"], ",")
	if len(ary[0]) > 0 {
		f.Size[0] = oracleU16(oracleAtoi(ary[0]))
	}
	if len(ary) > 1 && len(ary[1]) > 0 {
		f.Size[1] = oracleU16(oracleAtoi(ary[1]))
	}
	ary = oracleSplitAndTrim(is["spacing"], ",")
	if len(ary[0]) > 0 {
		f.Spacing[0] = oracleAtoi(ary[0])
	}
	if len(ary) > 1 && len(ary[1]) > 0 {
		f.Spacing[1] = oracleAtoi(ary[1])
	}
	f.colors = min(max(oracleAtoi(is["colors"]), 1), 255)
	ary = oracleSplitAndTrim(is["offset"], ",")
	if len(ary[0]) > 0 {
		f.offset[0] = oracleAtoi(ary[0])
	}
	if len(ary) > 1 && len(ary[1]) > 0 {
		f.offset[1] = oracleAtoi(ary[1])
	}
}

// oraclePcxHeader is Sprite.readPcxHeader; rle is the bytes per line when the PCX is encoded.
func oraclePcxHeader(data []byte, offset int64) (w, h, rle int, err error) {
	if offset < 0 || offset+68 > int64(len(data)) {
		return 0, 0, 0, io.ErrUnexpectedEOF
	}
	b := data[offset:]
	encoding, bpp := b[2], b[3]
	if bpp != 8 {
		return 0, 0, 0, fmt.Errorf("Invalid PCX color depth: expected 8-bit, got %v", bpp)
	}
	var rect [4]uint16
	for i := range rect {
		rect[i] = binary.LittleEndian.Uint16(b[4+2*i:])
	}
	bpl := binary.LittleEndian.Uint16(b[66:])
	w = int(rect[2] - rect[0] + 1)
	h = int(rect[3] - rect[1] + 1)
	if encoding == 1 {
		rle = int(bpl)
	}
	return w, h, rle, nil
}

// oracleRleDecode is Sprite.RlePcxDecode.
func oracleRleDecode(rle []byte, w, h, rleBpl int) []byte {
	if len(rle) == 0 || rleBpl <= 0 {
		return rle
	}
	p := make([]byte, w*h)
	i, j, k := 0, 0, 0
	for j < len(p) {
		n, d := 1, rle[i]
		if i < len(rle)-1 {
			i++
		}
		if d >= 0xc0 {
			n = int(d & 0x3f)
			d = rle[i]
			if i < len(rle)-1 {
				i++
			}
		}
		for ; n > 0; n-- {
			if k < w && j < len(p) {
				p[j] = d
				j++
			}
			k++
			if k == rleBpl {
				k = 0
				n = 1
			}
		}
	}
	return p
}

func newOracleFnt() *oracleFnt {
	return &oracleFnt{images: map[int32]map[rune]*oracleChar{}, BankType: "palette"}
}

// oracleLoadV1 is loadFntV1 on the bytes of the file.
func oracleLoadV1(data []byte) (*oracleFnt, error) {
	f := newOracleFnt()
	f.images[0] = map[rune]*oracleChar{}
	if len(data) < 32 {
		return nil, fmt.Errorf("header: %w", io.ErrUnexpectedEOF)
	}
	if string(data[:12]) != "ElecbyteFnt\x00" {
		return nil, fmt.Errorf("Unrecognized FNT file: %s", data[:12])
	}
	f.ver = binary.LittleEndian.Uint16(data[12:])
	f.ver2 = binary.LittleEndian.Uint16(data[14:])
	pcxOffset := binary.LittleEndian.Uint32(data[16:])
	pcxLength := binary.LittleEndian.Uint32(data[20:])
	txtOffset := binary.LittleEndian.Uint32(data[24:])
	txtLength := binary.LittleEndian.Uint32(data[28:])

	w, h, rle, err := oraclePcxHeader(data, int64(pcxOffset))
	if err != nil {
		return nil, err
	}
	// px := make([]byte, pcxDataLength-128-768), read from pcxDataOffset+128
	if pcxLength < 128+768 {
		return nil, fmt.Errorf("pcx block of %d bytes", pcxLength)
	}
	pxEnd := int64(pcxOffset) + int64(pcxLength) - 768
	if int64(pcxOffset)+128 > int64(len(data)) || pxEnd+768 > int64(len(data)) {
		return nil, io.ErrUnexpectedEOF
	}
	px := data[int64(pcxOffset)+128 : pxEnd]
	pal := make([]uint32, 256)
	for i := range pal {
		rgb := data[pxEnd+int64(i)*3:]
		var alpha byte = 255
		if i == 0 {
			alpha = 0
		}
		pal[i] = uint32(alpha)<<24 | uint32(rgb[2])<<16 | uint32(rgb[1])<<8 | uint32(rgb[0])
	}
	f.rawPalette = pal
	f.strip = oracleRleDecode(px, w, h, rle)
	f.stripW, f.stripH = w, h

	// the text: io.ReadFull of txtDataLength bytes at txtDataOffset, short read allowed
	var text []byte
	if int64(txtOffset) <= int64(len(data)) {
		end := min(int64(txtOffset)+int64(txtLength), int64(len(data)))
		text = data[txtOffset:end]
	} else if txtLength > 0 {
		return nil, io.EOF
	}
	lines := oracleSplitAndTrim(string(text), "\n")
	i := 0
	mapflg, defflg := true, true
	for {
		var name string
		for ; i < len(lines); i++ {
			name = oracleSectionName(lines[i])
			if len(name) > 0 {
				i++
				break
			}
		}
		if len(name) == 0 {
			break
		}
		switch name {
		case "map":
			if mapflg {
				mapflg = false
				re := regexp.MustCompile(`(\S+)(?:\s+(\S+)(?:\s+(\S+))?)?`)
				ofs := uint16(0)
				var wd int32
				for ; i < len(lines); i++ {
					if len(lines[i]) > 0 && lines[i][0] == '[' {
						break
					}
					cap := re.FindStringSubmatch(strings.SplitN(lines[i], ";", 2)[0])
					if len(cap) > 0 {
						var c rune
						if len(cap[1]) >= 2 && cap[1][0] == '0' && (cap[1][1] == 'X' || cap[1][1] == 'x') {
							for _, r := range strings.ToLower(cap[1][2:]) {
								if '0' <= r && r <= '9' {
									c = c<<4 | (r - '0')
								} else if 'a' <= r && r <= 'f' {
									c = c<<4 | (r - 'a' + 10)
								} else {
									break
								}
							}
						} else {
							c = rune(cap[1][0])
						}
						if len(cap[2]) > 0 {
							ofs = oracleU16(oracleAtoi(cap[2]))
						}
						fci := &oracleChar{ofs: ofs}
						f.images[0][c] = fci
						if len(cap[3]) > 0 {
							wd = oracleAtoi(cap[3])
							if wd < 0 {
								ofs += oracleU16(int32(ofs) - wd)
								wd = 0 - wd
							}
							fci.w = oracleU16(wd)
							ofs += fci.w - f.Size[0]
						} else {
							fci.w = f.Size[0]
						}
						ofs += f.Size[0]
					}
				}
			}
		case "def":
			if defflg {
				defflg = false
				f.defInfo(oracleParseSection(lines, &i))
			}
		}
	}
	c := min(255, int32(math.Ceil(float64(f.colors)/16))*16)
	f.palettes = make([][256]uint32, 255/c)
	for i := int32(0); int(i) < len(f.palettes); i++ {
		copy(f.palettes[i][:256-c], pal[:256-c])
		copy(f.palettes[i][256-c:], pal[256-c*(i+1):256-c*i])
	}
	return f, nil
}

// oracleLoadV2Def is loadFntV2 on the text of the .def: it returns the font and, for each [Def] section with a
// File, what loadDefInfo then loads (the file name, with the Type and BankType in force).
type oracleLoad struct {
	file, kind, bankType string
}

func oracleLoadV2Def(def []byte) (*oracleFnt, []oracleLoad) {
	f := newOracleFnt()
	text := string(def)
	if len(text) >= 3 && text[0] == 0xef && text[1] == 0xbb && text[2] == 0xbf {
		text = text[3:]
	}
	lines := oracleSplitAndTrim(text, "\n")
	var loads []oracleLoad
	for i := 0; i < len(lines); i++ {
		name := oracleSectionName(lines[i])
		if len(name) > 0 {
			i++
			is := oracleParseSection(lines, &i)
			i--
			if name == "def" {
				f.defInfo(is)
				if len(is["file"]) > 0 {
					loads = append(loads, oracleLoad{file: is["file"], kind: f.Type, bankType: f.BankType})
				}
			}
		}
	}
	return f, loads
}

// oracleLoadV2 is loadFntV2 followed by LoadFntSff for the file of every [Def] section
// that has one, the sheets being read from the given function.
func oracleLoadV2(def []byte, sheets func(name string) ([]byte, error)) (*oracleFnt, error) {
	// loadDefInfo loads the file while it reads each section: replay it with the fields as they stood then.
	f2 := newOracleFnt()
	text := strings.TrimPrefix(string(def), "\xef\xbb\xbf")
	lines := oracleSplitAndTrim(text, "\n")
	for i := 0; i < len(lines); i++ {
		name := oracleSectionName(lines[i])
		if len(name) == 0 {
			continue
		}
		i++
		is := oracleParseSection(lines, &i)
		i--
		if name != "def" {
			continue
		}
		f2.defInfo(is)
		if len(is["file"]) > 0 && f2.Type != "truetype" {
			data, err := sheets(is["file"])
			if err != nil {
				return nil, err
			}
			if err := f2.loadSff(data); err != nil {
				return nil, fmt.Errorf("%s: %w", is["file"], err)
			}
		}
	}
	return f2, nil
}

// loadSff is LoadFntSff: glyphs of group 0, or of every group with BankType sprite, keyed by the sprite's
// image number (a later file replaces what an earlier one wrote, f.images[group][rune]), the width the
// sprite's, the offset its axis.
func (f *oracleFnt) loadSff(data []byte) error {
	groups, err := sff.Load(bytes.NewReader(data))
	if err != nil {
		return err
	}
	f.sffData = data
	seen := map[[2]int]bool{}
	for _, g := range groups {
		for _, s := range g.Sprites {
			key := [2]int{s.Group, s.Image}
			if seen[key] {
				continue // loadSff: "Duplicate sprite key", the later one is ignored
			}
			seen[key] = true
			if s.Group == 0 || f.BankType == "sprite" {
				if f.images[int32(s.Group)] == nil {
					f.images[int32(s.Group)] = map[rune]*oracleChar{}
				}
				f.images[int32(s.Group)][rune(s.Image)] = &oracleChar{
					ofs: uint16(s.AxisX), w: uint16(s.Width),
					group: s.Group, image: s.Image, axisX: s.AxisX, axisY: s.AxisY,
				}
			}
		}
	}
	return nil
}

func (f *oracleFnt) charWidth(c rune, bt int32) int32 {
	if c == ' ' {
		return int32(f.Size[0])
	}
	fci := f.images[bt][c]
	if fci == nil {
		return 0
	}
	return int32(fci.w)
}

// textWidth is Fnt.TextWidth for a sprite font.
func (f *oracleFnt) textWidth(txt string, bank int32, spacingXAdd int32) (w int32) {
	if len(txt) == 0 {
		return 0
	}
	if f.BankType != "sprite" {
		bank = 0
	}
	runeCount := utf8.RuneCountInString(txt)
	ri := 0
	for _, c := range txt {
		cw := f.charWidth(c, bank)
		if cw+f.Spacing[0]+spacingXAdd > 0 {
			w += cw
			if ri < runeCount-1 {
				w += f.Spacing[0] + spacingXAdd
			}
		}
		ri++
	}
	return
}

// oracleLoadV1File and the like read from disk.
func oracleReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

// render draws txt as DrawText does at scale 1 on a transparent picture: align -1 (left), x = 0 at the line's
// start and y = 0 at the baseline, so a glyph's top is at offset.y - size.y + 1 - its own offset.y.
// The picture's origin is returned with it. bank is the palette bank, or the sprite group with BankType sprite.
func (f *oracleFnt) render(txt string, bank int32) (img *image.RGBA, originX, originY int) {
	bt := int32(0)
	if f.BankType == "sprite" {
		bt = bank
		bank = 0
	} else if bank < 0 || len(f.palettes) <= int(bank) {
		bank = 0
	}
	type placed struct {
		x, y int
		w, h int
		px   []color.RGBA
	}
	var glyphs []placed
	x := 0
	top := int(f.offset[1]) - int(f.Size[1]) + 1
	minX, minY, maxX, maxY := 0, 0, 0, 0
	first := true
	for _, c := range txt {
		if c != ' ' && f.images[bt][c] == nil {
			c = ' '
		}
		if c == ' ' {
			x += int(f.Size[0]) + int(f.Spacing[0])
			continue
		}
		fci := f.images[bt][c]
		gx := x + int(f.offset[0])
		var px []color.RGBA
		var gw, gh, gy int
		if f.sffData != nil {
			px, gw, gh = f.v2Pixels(fci, int(bank))
			gx -= fci.axisX
			gy = top - fci.axisY
		} else {
			gw, gh = int(fci.w), f.stripH
			px = f.v1Pixels(fci, int(bank))
			gy = top
		}
		glyphs = append(glyphs, placed{gx, gy, gw, gh, px})
		if first {
			minX, minY, maxX, maxY = gx, gy, gx+gw, gy+gh
			first = false
		}
		minX, minY = min(minX, gx), min(minY, gy)
		maxX, maxY = max(maxX, gx+gw), max(maxY, gy+gh)
		x += gw + int(f.Spacing[0])
	}
	if first {
		return image.NewRGBA(image.Rect(0, 0, 0, 0)), 0, 0
	}
	img = image.NewRGBA(image.Rect(0, 0, maxX-minX, maxY-minY))
	for _, g := range glyphs {
		for row := 0; row < g.h; row++ {
			for col := 0; col < g.w; col++ {
				img.SetRGBA(g.x-minX+col, g.y-minY+row, g.px[row*g.w+col])
			}
		}
	}
	return img, -minX, -minY
}

// v1Pixels cuts a glyph from the strip: copyCharRect, the palette of the bank, index 0 transparent.
func (f *oracleFnt) v1Pixels(fci *oracleChar, bank int) []color.RGBA {
	w, h := int(fci.w), f.stripH
	idx := make([]byte, w*h)
	dw2 := w
	if int(fci.ofs)+w > f.stripW {
		dw2 = f.stripW - int(fci.ofs)
	}
	if dw2 > 0 {
		for i := 0; i < h; i++ {
			copy(idx[w*i:w*i+dw2], f.strip[f.stripW*i+int(fci.ofs):f.stripW*i+int(fci.ofs)+dw2])
		}
	}
	pal := f.palettes[bank]
	out := make([]color.RGBA, w*h)
	for i, v := range idx {
		p := pal[v]
		out[i] = color.RGBA{R: byte(p), G: byte(p >> 8), B: byte(p >> 16), A: byte(p >> 24)}
	}
	return out
}

// v2Pixels resolves a glyph's sprite with the palette 0,bank of the sheet when it has one (the sff library's).
func (f *oracleFnt) v2Pixels(fci *oracleChar, bank int) ([]color.RGBA, int, int) {
	r := bytes.NewReader(f.sffData)
	var override *sff.Palette
	if f.BankType != "sprite" {
		override = v2BankPalette(f.sffData, bank)
	}
	px, w, h, err := sff.ResolveSpritePixels(r, fci.group, fci.image, override)
	if err != nil {
		return nil, 0, 0
	}
	return px, w, h
}

func v2BankPalette(data []byte, bank int) *sff.Palette {
	r := bytes.NewReader(data)
	table, err := sff.ParseV2(r)
	if err != nil {
		return nil
	}
	for i, p := range table.Palettes {
		if p.Group == 0 && p.Number == bank {
			pal, err := sff.ResolveV2Palette(table, r, i, nil)
			if err != nil {
				return nil
			}
			return &pal
		}
	}
	return nil
}

// oracleDir reads the sheets a .def names from beside it (the corpus keeps them there).
func oracleSheetsBeside(defPath string) func(string) ([]byte, error) {
	return func(name string) ([]byte, error) {
		path, err := resolveBeside(filepath.Dir(defPath), name)
		if err != nil {
			return nil, err
		}
		return os.ReadFile(path)
	}
}
