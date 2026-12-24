package fnt

import (
	"os"
	"path/filepath"
	"testing"
)

// editedOutEnv names a folder this test writes two edited real fonts to, for a run in the real Ikemen GO
// (decision 003): the timer font of GMS (v1) and of Ikemen GO's own lifebar (v2), their Spacing.x 8 wider and their
// Offset.y 6 lower. Their sheets are copied beside. Without the variable the test is skipped; the corpus
// is the first folder of FNT_CORPUS_DIR, Ikemen GO's lifebar the second.
const editedOutEnv = "FNT_EDITED_OUT"

func TestWriteEditedRealFontsForTheRealProgram(t *testing.T) {
	out := os.Getenv(editedOutEnv)
	if out == "" {
		t.Skip(editedOutEnv + " is not set")
	}
	roots := corpusRoots(t)
	if len(roots) < 2 {
		t.Fatal(corpusDirEnv + " must name the corpus and Ikemen GO's own data")
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}

	v1, err := os.ReadFile(filepath.Join(roots[0], "lifebars/GMS/font/timer.fnt"))
	if err != nil {
		t.Fatal(err)
	}
	doc1, err := ReadDocumentV1(v1)
	if err != nil {
		t.Fatal(err)
	}
	doc1.Font.Spacing.X += 8
	doc1.Font.Offset.Y += 6
	written, err := doc1.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "timer.fnt"), written, 0o644); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(roots[1], "ikemen1/fonts")
	v2, err := os.ReadFile(filepath.Join(dir, "Timer.def"))
	if err != nil {
		t.Fatal(err)
	}
	doc2 := ReadDocumentV2(v2)
	doc2.Font.Spacing.X += 8
	doc2.Font.Offset.Y += 6
	if err := os.WriteFile(filepath.Join(out, "Timer.def"), doc2.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	sheet, _ := V2SpriteFile(v2)
	sheetBytes, err := os.ReadFile(filepath.Join(dir, sheet))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, sheet), sheetBytes, 0o644); err != nil {
		t.Fatal(err)
	}
}
