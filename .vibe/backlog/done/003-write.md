---
status: done
depends_on: [001, 002]
---
# Write `.fnt` v1 and v2

## Description
Roadmap decision `035`: serialize the model back, byte-exact for unmodified files, for `lifebar-editor`.

## Acceptance Criteria
- [x] Round trip of real v1 and v2 fonts is byte-identical
- [x] An edited glyph map re-parses to the edited model

## Result (2026-12-24)
v0.4.0, decision 003: `ReadDocumentV1` and `ReadDocumentV2`. 131 real fonts written back byte for byte; one edited v1 and one edited v2 seen in the real program. The WASM calls for the lifebar editor belong in the lifebar module, which already holds fnt.
