---
date: 2026-12-24
status: accepted
---
# A v2 definition loads the sprite file of every [Def] section that names one

**Context:** Backlog item `007`. Ikemen GO's `loadFntV2` applies each `[Def]` section in turn through `loadDefInfo` (`font.go:388-452`), which loads the section's `File` at once with the `Type` and `BankType` in force (`LoadFntSff`, `font.go:454-514`, or `LoadFntTtf` for a truetype section). `fnt` 0.3.1 read the last file only.

**Decision:** `ParseV2Files(def, open)` loads every file, in order, each with the `BankType` and `Type` of its own section; `LoadV2` reads them beside the `.def`. `V2SpriteFiles` lists the files to open. What Ikemen GO does, and so what is done:
- a glyph is `f.images[group][rune]` of the sprite's image number, written by each load: **a glyph of a later file replaces one of the same bank and key from an earlier file**; inside one file the first sprite of a repeated key wins (`loadSff`, kept from 002). `GlyphV2.Sheet` says which file a glyph is from (`FontV2.Sheets`);
- `BankType` and the other keys that carry over are those in force at the section; a truetype section loads no sheet, the bitmap sections around it still load theirs, and the font's `Type` is the last section's;
- `f.palettes` is made again by each load: **the font draws with the palettes of the last sheet loaded**, whichever sheet a glyph comes from (`drawChar` reads `f.palettes[bank]`); `FontV2.Sprites` and `File` stay those of the last sheet and `Sheets` has them all;
- a missing or unreadable file is an error naming it (Ikemen GO panics).

`ParseV2(def, sffData)` stays for one sheet and refuses a definition that names several (it no longer cuts them to the last one); `V2SpriteFile` is the last section's file as before. `GlyphV2` has a new field `Sheet`, so positional literals of it need field names.

**Verification:** no file of the corpus has several such sections (decision `001`, 131 fonts), so the cases are derived: sheets of one-pixel-high sprites built with the sff writer in `fontv2_files_test.go`, with the overlap, the `BankType` per section (palette then sprite, sprite then palette, a section that says nothing), the truetype section among bitmap ones, the missing and unreadable files, and the same definition read by the oracle (Ikemen GO's rules re-read, `TestParseV2Files_AgreesWithIkemenGOOnTwoSheets`), plus a `LoadV2` of two real Elecbyte sheets. It was **not run in the real program**: there is no real font to run.
