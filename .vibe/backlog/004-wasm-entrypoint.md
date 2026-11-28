---
status: blocked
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
