---
status: done
depends_on: [001, 002]
---
# WASM entrypoint with a release smoke gate

## Description
Roadmap decision `035`: `cmd/wasm` exposing parse + glyph pixel resolution to JavaScript (contract style of `sff`), with `cmd/wasm/smoke.mjs` run by the release workflow.

## Acceptance Criteria
- [ ] `lifebar-viewer-web` can render a font's text through the module
- [ ] The release workflow fails if the smoke test fails

## Blocked
2026-11-28: no consumer today. `game`'s web build reads its content through `core.wasm` (game item 060, roadmap decision `045`), and the lifebar web apps will get glyphs through `lifebar`'s WASM, which imports `fnt` as a Go module (`lifebar` 007). Back to `todo` when a web app needs `fnt` on its own.

## Closed 2026-12-24
Not done, not wanted: `lifebar` (v0.16.1) imports `fnt` v0.4.1 as a Go module and draws the fonts through its own WASM module (`lifebar/view/font.go`, `lifebar/cmd/wasm`), `game/native` imports it too, and no web app asks for `fnt` alone. A second entry point would repeat what `lifebar`'s exposes. Reopen when a consumer needs a font without a lifebar.

## Reopened and done 2026-12-24
The lifebar editor needs to write a font `.def` for a `.ttf`/`.otf` in the browser: `cmd/wasm` (`OpenKakutouFnt.writeTrueTypeDef`, `parseDef`) is there, with `smoke.mjs` on CI. Glyph pixels still go through `lifebar`'s module.
