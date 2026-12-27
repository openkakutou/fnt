# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.6.0] - 2026-12-27

### Added
- Package `ttf`: the characters of a TrueType file as pictures, drawn as Ikemen GO draws them (golang/freetype, 72 DPI, full hinting, the broken `kern` table it works around). The game's storyboards already did; the lifebar library needs the same. It brings two dependencies, only for who imports the package: `golang/freetype` (FreeType License) and `golang.org/x/image` (BSD 3-Clause).

## [0.5.0] - 2026-12-24

### Added
- `WriteTrueTypeDef` writes the `.def` of a font made from a `.ttf` or `.otf` (`Type = truetype`, `File`, `Size`, `Spacing`, `Offset`, `Colors`, `BankType`) as Ikemen GO's `loadDefInfo` reads it, and `ParseV2` reads it back; `V2KeyLines` gives every key of every `[Def]` section with its line in the source and whether it is the line Ikemen GO takes.
- A WebAssembly entry point (`cmd/wasm`, global `OpenKakutouFnt`): `writeTrueTypeDef(json)` returns `{bytes, error}`, `parseDef(bytes)` returns `{font, keyLines, error}`; `cmd/wasm/smoke.mjs` runs on CI.

## [0.4.2] - 2026-12-24

### Added
- `FuzzFontV1` and `FuzzFontV2` (the definition alone and with a real sprite sheet, and the documents); the fuzz targets run for 20 s each on CI.

### Fixed
- `FuzzParse` found a 145-byte font that takes 5 to 9 s to read, a PCX with a width of 3 and 25,604 bytes per line. It is sff's: the fix is in sff (unreleased), and `testdata/fuzz/FuzzParse` keeps the input; update sff for the CI fuzz step to pass.

## [0.4.1] - 2026-12-24

### Fixed
- The sheets of v2 fonts are read with sff v0.12.0, as Ikemen GO reads them.

## [0.4.0] - 2026-12-24

### Added
- `ParseV2Files` and `LoadV2` load the sprite file of every `[Def]` section that names one, each with the `Type` and `BankType` of its own section, a later file's glyph replacing an earlier one's as in Ikemen GO; `V2SpriteFiles` lists the files, `FontV2.Sheets` and `GlyphV2.Sheet` say which file a glyph is from (decision 002).
- `ReadDocumentV1` and `ReadDocumentV2` keep a font as read and write it back: the bytes read when nothing changed, and an edit changes its own lines or bytes only, comments and unknown keys kept; `DocumentV1.Bytes` also writes the edited glyph map, strip and palette (decision 003).
- An opt-in corpus test (`FNT_CORPUS_DIR`, `FNT_CORPUS_REPORT`, `FNT_CORPUS_PICTURES`) reads every real font with the library and with an oracle of Ikemen GO's `font.go` and `image.go`, and draws text beside the real program's pictures; it replaces the earlier corpus test (decision 001).

### Changed
- `ParseV2` refuses a definition that names several sprite files (it cut them to the last one); `ParseV2Files` reads them. `GlyphV2` has a new field `Sheet`: a positional literal of it needs field names.

## [0.3.1] - 2026-12-22

### Fixed
- The sprites of an SFF v2 sheet that reuse another sprite's image are read (sff v0.10.4).

## [0.3.0] - 2026-12-07

### Added

- `V2SpriteFile` names the sprite file a version 2 font definition refers to, and says whether it has to be read, so a caller can locate that file before parsing the font.

## [0.2.0] - 2026-11-18

### Added

- Read MUGEN 1.1 / Ikemen GO version 2 fonts: the font definition file and the sprite file holding its characters, with every character resolved to its sprite (width and drawing offset) per bank, following Ikemen GO's own rules. TrueType font definitions are read without glyphs, and a missing or unreadable sprite file is reported with a clear error naming it.

## [0.1.0] - 2026-11-18

### Added

- Read MUGEN/Ikemen GO version 1 bitmap fonts: the font settings (size, spacing, offset, colors, fixed or variable type), the image area of every character, and the decoded font image with its palette, following Ikemen GO's own rules. A damaged font file is reported with a clear error instead of crashing.

[Unreleased]: https://github.com/openkakutou/fnt/compare/v0.6.0...HEAD
[0.6.0]: https://github.com/openkakutou/fnt/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/openkakutou/fnt/compare/v0.4.2...v0.5.0
[0.4.2]: https://github.com/openkakutou/fnt/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/openkakutou/fnt/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/openkakutou/fnt/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/openkakutou/fnt/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/openkakutou/fnt/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/openkakutou/fnt/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/openkakutou/fnt/releases/tag/v0.1.0
