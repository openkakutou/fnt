# fnt

OpenKakutou `fnt` is a read/write Go library for MUGEN/Ikemen GO `.fnt` bitmap font files, v1 (embedded PCX image + character map) and v2 (text definition referencing an `.sff`), decided in roadmap decision `035`. Consumers: `game` (HUD and lifebar text), `lifebar-viewer-web`, `lifebar-editor`. It compiles to WASM and has no rendering dependency, like `sff` and `snd`.

## Use

- Read: `Parse` (v1 `.fnt`), `LoadV2` / `ParseV2Files` (v2 `.def` and the `.sff` files it names).
- Write: `ReadDocumentV1(bytes)` / `ReadDocumentV2(def)`, edit `doc.Font`, then `doc.Bytes()`: a font nothing was changed in is written as the bytes it was read from, and an edit changes its own lines or bytes only (`.vibe/decisions/003`).
- Make a TrueType font: `WriteTrueTypeDef(TrueTypeDef{File, Size, Spacing, Offset, Colors, BankType})` writes the `.def`; `V2KeyLines(def)` gives each key of each `[Def]` section with its line. In a browser: `cmd/wasm` (`OpenKakutouFnt.writeTrueTypeDef(json)`, `OpenKakutouFnt.parseDef(bytes)`), built with `GOOS=js GOARCH=wasm go build -o fnt.wasm ./cmd/wasm` and checked by `node cmd/wasm/smoke.mjs fnt.wasm`.
- Draw a TrueType font: `ttf.Parse(bytes)` then `Glyph(size, rune)`, the pictures Ikemen GO makes of it (package `ttf`).
- Corpus: `FNT_CORPUS_DIR=<folders> go test -run Corpus .` reads every font of the folders with the library and with an oracle of Ikemen GO's rules (`.vibe/decisions/001`); nothing of a corpus is in the repository.

Part of [OpenKakutou](https://github.com/openkakutou). Early stage: see `.vibe/backlog/` for the planned work.

## License

MIT, see [LICENSE](LICENSE).
