---
date: 2026-12-24
status: accepted
---
# Every real font is read by the library and by an oracle of Ikemen GO's rules, and drawn beside the real program

**Context:** Backlog item `005` (roadmap decision `035`): the fonts of real lifebars, screenpacks and characters must parse, and the library must read them as Ikemen GO does. The library's own reader proves too little by itself: it cannot be its own reference.

**Decision:** `ikemen_oracle_test.go` is a second reader of fonts, test code only, written line by line from Ikemen GO's source (`~/.cache/ikemen-go-ref/src/font.go`: `loadFnt`, `loadFntV1`, `loadFntV2`, `loadDefInfo`, `LoadFntSff`, `CharWidth`, `TextWidth`, `DrawText`; `image.go`: `readPcxHeader`, `RlePcxDecode`; `common.go`: `SectionName`, `IniSection.Parse`, `Atoi`, `LoadText`). It shares no parsing with the library, and it draws a text (`render`, at scale 1: the glyph positions and the bank palettes of `DrawText`). `oracle_compare_test.go` compares the two on the committed Elecbyte fonts, always; `corpus_test.go` compares them on every `.fnt` and every font `.def` of the folders named by `FNT_CORPUS_DIR` (a list as `PATH` is), and `corpus_pictures_test.go` draws text with the oracle and searches it in the real program's pictures (`FNT_CORPUS_PICTURES`, a JSON list of cases). Each skips without its variable. Nothing of the corpus is copied into the repository.

**What the oracle does not re-read: the sff library.** A v2 font's glyphs are sprites of an `.sff`, and its pixels and palettes are resolved by `../sff`. The oracle reads the sprite directory with `sff.Load` and resolves pixels with `sff.ResolveSpritePixels` and the palettes `0,n` with `sff.ParseV2` and `ResolveV2Palette`: the rules for where a sprite's bytes and palette come from are checked by `sff`'s own oracle, not here. What `fnt` itself depends on in `sff`, as of v0.10.4 (kept: another agent is correcting `sff` while this was written, nothing in `../sff` was touched):
- `sff.Load` giving, for each sprite, `Group`, `Image`, `Width` and `AxisX` (the glyph's key, width and offset) and its duplicates in file order (the first of a repeated `Group, Image` wins, as `loadSff` ignores the later one): a v1 sprite that links to another one (a zero-length sprite that takes the data of the previous one) must give the width and axis Ikemen GO gives it, or the glyph's width is wrong;
- `sff.DecodePCX` for the strip of a v1 font, and `sff.EncodePCX` to write an edited strip;
- for a v2 font drawn with palette banks, the palettes `0,n` of the sheet, which callers resolve (the library keeps `Sprites`).

**The corpus** (`~/workspace/ikemen-quick-versus`, with Ikemen GO's own `data/` of the working folder `lb013/ikdef` for the fonts of its lifebar; 131 fonts):

| Kind | Fonts | Same as Ikemen GO | Both refuse | Library refuses | Ikemen GO refuses | Differ |
|---|---|---|---|---|---|---|
| v1 (`.fnt`) | 43 | 43 | 0 | 0 | 0 | 0 |
| v2 (`.def`) | 88 | 88 | 0 | 0 | 0 | 0 |

"Same" compares the version words, `Size`, `Spacing`, `Offset`, `Colors`, `Type`, `BankType`, the strip's size, pixels and palette, and every glyph (x and width for v1; bank, key, width, axis and sprite for v2). The v1 fonts are from Ikemen GO (7), GMS (5), MFJ2 (8), SFZ3 (13), Under Night In Birth (5), Z-S Green (4) and a character (1); the v2 ones are from the lifebars XIVI, PROJECT_M, Citrix, VHD, SF EX4, DBFZ, SF6 and others, characters and Ikemen GO (its TrueType definitions among them). The v1 header words are `ver 256.0` (the bytes `00 01 00 00`) in every real file read, as in the fixtures. **No file of the corpus has several `[Def]` sections naming a file** (item `007`, decision `002`).

**Drawn beside the real program.** Ten fonts used by lifebars, text drawn by the oracle at the scale the picture shows (the lifebars' layout scale times the screen's: 0.75, 1.5) and searched in the capture of the same fight (the kfm hit replay at tick 516, `lb013/pics2/real-*-0516.png`): the share of the glyphs' pixels whose colour is within 24/255 of the picture's, at the best place:

| Font | Lifebar | Text | Scale | Share |
|---|---|---|---|---|
| `font/14x14.fnt` (v1) | MFJ2 | name "Kung Fu Man" | 1.5 | 100.0% |
| `font/font2.fnt` (v1) | GMS | name | 1.5 | 97.9% |
| `font/timer.fnt` (v1) | GMS | timer "94" | 1.5 | 97.9% |
| `fonts/Timer.def` (v2) | Ikemen GO | timer | 0.75 | 92.6% |
| `font/Z3combo.fnt` (v1) | SFZ3 | combo "3" | 0.75 | 96.9% |
| `font/Z3name.fnt` (v1) | SFZ3 | name | 0.75 | 93.8% |
| `fonts/Menu2Small.def` (v2) | Ikemen GO | name | 0.75 | 86.1% |
| `font/timer.fnt` (v1) | MFJ2 | timer | 1.5 | 82.9% |
| `fonts/ComboCounter.def` (v2) | Ikemen GO | combo "3" | 0.75 | 79.8% |
| `font/Z3time.fnt` (v1) | SFZ3 | timer | 0.75 | 74.3% |

What is left is the picture's own: the lifebar's palette effects and font colours (`palfx`, `font = n,bank,align,r,g,b`) and the resampling at a scale that is not whole, which the oracle does not apply; a share under 100% is not a difference of the font (the library and the oracle agree on all 131). The pictures were looked at, side by side, in `lb-action/pics/fnt-*.png` of the working folder.

**Not in the corpus:** TrueType fonts draw through the renderer (`DrawTtf`), which no pixel here is checked against; a `.fnt` with `ver` other than 256.0 was not met.
