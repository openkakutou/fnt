---
date: 2026-12-24
status: accepted
---
# A font is written back as it was read, and an edit changes its own lines or bytes only

**Context:** Backlog item `003` (roadmap decision `035`), for `lifebar-editor`: a v1 or v2 font read, edited and written, byte for byte when nothing changed.

**Decision:** `ReadDocumentV1(bytes)` and `ReadDocumentV2(def)` keep the bytes and give the model to edit (`Font`); `Bytes()` writes it.

```mermaid
flowchart LR
  file["font file"] --> read["ReadDocumentV1 / V2<br/>(Parse + the bytes kept)"]
  read --> model["Font: the model the editor edits"]
  model --> bytes["Bytes()"]
  bytes --> same{"anything changed?"}
  same -->|"no"| asRead["the bytes read, all of them"]
  same -->|"yes"| lines["the lines and blocks of what changed;<br/>the rest as it was"]
```

- **Nothing changed:** the bytes read, whatever they hold (gaps, trailers, CRLF, a BOM, no final line end): 131 corpus fonts and the fixtures are written back identical (`TestDocument_RoundTripsEveryFontOfTheCorpus`).
- **`Size`, `Spacing`, `Offset`, `Colors`, `Type` (and `BankType` for v2):** the value of the key's line is replaced, the key's spelling, the spaces around `=` and the comment after it kept; a key the font did not write is added after the section's last line, in the line ending of its neighbour. A v1 font edits its first `[Def]`; a v2 definition applies every `[Def]` in turn, so a carried-over key is changed where it is last given and `Type` and `Colors`, which every section rewrites, in the last section.
- **Glyphs (v1 `[Map]`):** the line of a glyph that changed gets its own `x` and width (token, comment and line end kept); a following line is rewritten only when the running offset no longer gives it the position it had (an unchanged glyph keeps its line when the line still reads as it did), the lines of a removed glyph go, a new glyph is appended as `0xCODE x width`. A new `Size.x` is the default width of every line that gives none: the lines that no longer give their glyph its width get an explicit one, so that **editing the size does not move the glyphs the model holds**.
- **Image (v1):** pixels or size changed: the strip is encoded again (`sff.EncodePCX`) with the palette; only the palette changed: only the 768 bytes of the changed colour change.
- **Header:** the offsets and lengths follow the blocks that grew or shrank; a file whose blocks overlap each other or the header is written back as it is when unedited and refused when edited.
- **Not written:** v2 glyphs and sheets (the sprites of the `.sff`, which `sff` writes); v2's `File` names.

**Verified by Ikemen GO's rules:** the oracle (decision `001`) reads every written font, and `assertReadsAs` requires it and the library to read the edited model back (def fields, glyphs, strip, palette): the edited glyph map, the shifted implicit lines, the removed and added glyphs, an edited pixel (a value that must be escaped in a run, `0xC1`), a palette colour, a strip of another size, and an edited real font (`num1.fnt`).

**In the real program:** the timer font of GMS (v1, `timer.fnt`) and of Ikemen GO's lifebar (v2, `Timer.def`) were edited (`Spacing.x` +8, `Offset.y` +6, `FNT_EDITED_OUT`, `edited_real_test.go`), put in a copy of each lifebar and run in the nightly in `ikemen-record` (kfm hit replay, tick 516). The edited fonts as the real program drew them match the oracle's drawing of the edited font (96.0% and 94.1% of the glyph pixels) where the unedited font does not (72.0% and 65.2%) — the unedited fonts matched at 97.9% and 92.6% on their own pictures (decision `001`). The v2 `.def` differs from the original in two lines.

**What `lifebar-editor` will need.** The calls, in Go:
- `doc, err := fnt.ReadDocumentV1(bytes)` / `doc := fnt.ReadDocumentV2(defBytes)`; edit `doc.Font` (a `*Font` or `*FontV2`: `Size`, `Spacing`, `Offset`, `Colors`, `Type`, `BankType`; v1 also `Glyphs` (a map of rune to `Glyph{X, Width}`), `Image.Pixels` (palette indices of the strip, `Width*Height`), `Image.Palette`, `Ver`, `Ver2`); `out, err := doc.Bytes()` (v1) or `out := doc.Bytes()` (v2).
- To show what is edited, the editor keeps drawing with `Parse` / `ParseV2Files` and `lifebar`'s `view` (glyphs); a font's `.def` and its `.sff` are two files, and only the `.def` is written here.

**Through WASM (item `004`, still blocked).** Its reason was "no consumer of `fnt` on its own": `game` reads through `core.wasm` and the lifebar web apps get glyphs through `lifebar`'s WASM, which imports `fnt`. The editor is a consumer now, but it already loads `lifebar.wasm`, which contains `fnt`: a second module would carry a second Go runtime (about 4 MB) for the few calls above. Recommended path: `lifebar`'s `cmd/wasm` exports the three calls in its stateless style (lifebar decision `004`: state as JSON, bytes in and out): `fontRead(kind, bytes)` giving the model as JSON, and `fontWrite(kind, bytes, editsJSON)` giving the bytes, with the edit as the fields above (`glyphs` as a list of `{char, x, width}` and the removed characters, `pixels` and `palette` as bytes); `fnt` then needs a `DocumentV1.Apply(editsJSON)` or the glue builds the model from the JSON, a change of the lifebar library and not of this one. Item `004` stays blocked: nothing needs a module of `fnt` alone.
