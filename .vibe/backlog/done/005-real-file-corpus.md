---
status: done
depends_on: [001, 002]
---
# Validate against a real-font corpus

## Description
Roadmap decision `035`: an opt-in corpus test (environment variable pointing to real lifebars and screenpacks' fonts) like `character`'s and `sff`'s, with the results recorded.

## Acceptance Criteria
- [x] Corpus test documented and skipped without the variable
- [x] Every real font in the corpus parses; failures become backlog items

## Result (2026-12-24)
v0.4.0, decision 001: 131 fonts (43 v1, 88 v2) read as an oracle of Ikemen GO's font.go reads them, no difference; the v2 glyph pixels and palettes are sff's and are not in that comparison.
