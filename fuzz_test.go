package fnt

import (
	"bytes"
	"os"
	"testing"
)

// FuzzFontV2 reads arbitrary bytes as a v2 definition, alone and with the sprite sheet of a real
// font, and as the text of a v2 document. None may panic or hang.
func FuzzFontV2(f *testing.F) {
	sheet, err := os.ReadFile("testdata/elecbyte/f-4x6.sff")
	if err != nil {
		f.Fatal(err)
	}
	def, err := os.ReadFile("testdata/elecbyte/f-4x6.def")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(def)
	f.Add([]byte("[Def]\nType = bitmap\nSize = 3,6\nFile = x.sff\n[Def]\nType = truetype\n"))
	f.Add([]byte("[Def]\nSize = 999999999,999999999\nColors = 99999999\nOffset = -99999999,99999999\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = ParseV2(data, nil)
		_, _ = ParseV2(data, bytes.NewReader(sheet))
		_ = ReadDocumentV2(data)
	})
}

// FuzzFontV1 reads arbitrary bytes as a v1 font, with Parse and as a document.
func FuzzFontV1(f *testing.F) {
	for _, name := range []string{"f-4x6.fnt", "name1.fnt"} {
		data, err := os.ReadFile("testdata/elecbyte/" + name)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = Parse(data)
		_, _ = ReadDocumentV1(data)
	})
}
