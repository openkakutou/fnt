package fnt

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// corpusDirEnv names a folder of real content (Ikemen GO's, lifebars', screenpacks' and characters'): every
// font in it is read by this library and by the oracle (Ikemen GO's rules, ikemen_oracle_test.go) and the two
// are compared. Nothing of the corpus is copied into the repository; without the variable the test is skipped.
// A list of folders separated as a PATH is, the first being the one the pictures' fonts are named from.
const corpusDirEnv = "FNT_CORPUS_DIR"

// corpusReportEnv names a file the table is also written to.
const corpusReportEnv = "FNT_CORPUS_REPORT"

type corpusRow struct {
	kind, path string
	// status: "same" (the library reads what Ikemen GO reads), "both refuse", "library refuses", "Ikemen GO refuses",
	// "differs"
	status string
	detail []string
	note   string
}

// isFontDef tells a v2 font definition from the other .def files: a [Def] section with a File or a Type key.
func corpusRoots(t *testing.T) []string {
	t.Helper()
	list := os.Getenv(corpusDirEnv)
	if list == "" {
		t.Skip(corpusDirEnv + " is not set")
	}
	return filepath.SplitList(list)
}

func isFontDef(def []byte) bool {
	font, _ := parseDefV2(def)
	_, hasFile := V2SpriteFile(def)
	return hasFile || font.Type != ""
}

func countDefSectionsWithFile(def []byte) int {
	text := strings.TrimPrefix(string(def), "\xef\xbb\xbf")
	lines := splitAndTrim(text, "\n")
	count := 0
	for i := 0; i < len(lines); i++ {
		if sectionName(lines[i]) != "def" {
			continue
		}
		i++
		section, next := readSection(lines, i)
		i = next - 1
		if section["file"] != "" {
			count++
		}
	}
	return count
}

func TestCorpus_EveryRealFontIsReadAsIkemenGOReadsIt(t *testing.T) {
	roots := corpusRoots(t)
	var rows []corpusRow
	several := map[string]int{}
	var err error
	for _, root := range roots {
		err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return nil
			}
			switch strings.ToLower(filepath.Ext(path)) {
			case ".fnt":
				rows = append(rows, checkV1(path))
			case ".def":
				def, err := os.ReadFile(path)
				if err != nil || !isFontDef(def) {
					return nil
				}
				if n := countDefSectionsWithFile(def); n > 1 {
					several[path] = n
				}
				rows = append(rows, checkV2(path, def))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	report := corpusTable(roots, rows, several)
	t.Log("\n" + report)
	if out := os.Getenv(corpusReportEnv); out != "" {
		if err := os.WriteFile(out, []byte(report), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range rows {
		if row.status == "library refuses" || row.status == "differs" {
			t.Errorf("%s: %s: %s", row.path, row.status, strings.Join(row.detail, "; "))
		}
	}
}

func checkV1(path string) corpusRow {
	row := corpusRow{kind: "v1", path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		row.status, row.detail = "Ikemen GO refuses", []string{err.Error()}
		return row
	}
	got, gotErr := Parse(data)
	want, wantErr := oracleLoadV1(data)
	switch {
	case gotErr != nil && wantErr != nil:
		row.status, row.detail = "both refuse", []string{gotErr.Error()}
	case gotErr != nil:
		row.status, row.detail = "library refuses", []string{gotErr.Error()}
	case wantErr != nil:
		row.status, row.detail = "Ikemen GO refuses", []string{wantErr.Error()}
	default:
		row.status = "same"
		if diffs := differencesV1(got, want); len(diffs) != 0 {
			row.status, row.detail = "differs", diffs
		}
		row.note = fmt.Sprintf("ver %d.%d, %d glyphs", got.Ver, got.Ver2, len(got.Glyphs))
	}
	return row
}

func checkV2(path string, def []byte) corpusRow {
	row := corpusRow{kind: "v2", path: path}
	got, gotErr := LoadV2(path)
	want, wantErr := oracleLoadV2(def, oracleSheetsBeside(path))
	switch {
	case gotErr != nil && wantErr != nil:
		row.status, row.detail = "both refuse", []string{gotErr.Error()}
	case gotErr != nil:
		row.status, row.detail = "library refuses", []string{gotErr.Error()}
	case wantErr != nil:
		row.status, row.detail = "Ikemen GO refuses", []string{wantErr.Error()}
	default:
		row.status = "same"
		if diffs := differencesV2(got, want); len(diffs) != 0 {
			row.status, row.detail = "differs", diffs
		}
		glyphs := 0
		for _, bank := range got.Banks {
			glyphs += len(bank)
		}
		row.note = fmt.Sprintf("%s %s, %d banks, %d glyphs", got.Type, got.BankType, len(got.Banks), glyphs)
	}
	return row
}

func corpusTable(roots []string, rows []corpusRow, several map[string]int) string {
	root := strings.Join(roots, ", ")
	relative := func(path string) string {
		for _, r := range roots {
			rel, err := filepath.Rel(r, path)
			if err == nil && !strings.HasPrefix(rel, "..") {
				return rel
			}
		}
		return path
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].path < rows[j].path })
	counts := map[string]map[string]int{"v1": {}, "v2": {}}
	for _, row := range rows {
		counts[row.kind][row.status]++
	}
	var b strings.Builder
	fmt.Fprintf(&b, "fonts of %s\n\n| Kind | Fonts | Same as Ikemen GO | Both refuse | Library refuses | Ikemen GO refuses | Differ |\n|---|---|---|---|---|---|---|\n", root)
	for _, kind := range []string{"v1", "v2"} {
		c := counts[kind]
		total := c["same"] + c["both refuse"] + c["library refuses"] + c["Ikemen GO refuses"] + c["differs"]
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | %d | %d |\n", kind, total, c["same"], c["both refuse"], c["library refuses"], c["Ikemen GO refuses"], c["differs"])
	}
	fmt.Fprintf(&b, "\nv2 definitions with several [Def] sections naming a file: %d\n", len(several))
	for path, n := range several {
		fmt.Fprintf(&b, "- %s (%d)\n", relative(path), n)
	}
	b.WriteString("\n| Font | Status | Note |\n|---|---|---|\n")
	for _, row := range rows {
		rel := relative(row.path)
		note := row.note
		if len(row.detail) > 0 {
			note = strings.Join(row.detail, "; ")
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", rel, row.status, note)
	}
	return b.String()
}
