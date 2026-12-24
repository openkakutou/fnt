package fnt

import (
	"strings"
	"testing"
)

func TestWriteTrueTypeDef_IsReadBackByParseV2(t *testing.T) {
	def := TrueTypeDef{File: "fonts/Arial.ttf", Size: Point{X: 12, Y: 16}, Spacing: Point{X: -1, Y: 2}, Offset: Point{X: 0, Y: -3}, Colors: 8, BankType: "Sprite"}
	text, err := WriteTrueTypeDef(def)
	if err != nil {
		t.Fatal(err)
	}
	font, err := ParseV2(text, nil)
	if err != nil {
		t.Fatalf("ParseV2: %v\n%s", err, text)
	}
	if font.Type != "truetype" || font.File != "fonts/Arial.ttf" || font.Size != def.Size || font.Spacing != def.Spacing || font.Offset != def.Offset || font.Colors != 8 || font.BankType != "sprite" {
		t.Errorf("read back %+v from\n%s", font, text)
	}
	if len(font.Sheets) != 0 || len(font.Banks) != 0 {
		t.Errorf("a TrueType font has no sprites: %+v", font)
	}
}

func TestWriteTrueTypeDef_KeysThatAreLeftOutKeepTheirDefaults(t *testing.T) {
	text, err := WriteTrueTypeDef(TrueTypeDef{File: "a.OTF", Size: Point{Y: 10}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(text), "Colors") || strings.Contains(string(text), "BankType") {
		t.Errorf("unset keys are written: %s", text)
	}
	if font, _ := ParseV2(text, nil); font.BankType != "palette" || font.Colors != 1 {
		t.Errorf("defaults: %+v", font)
	}
}

func TestWriteTrueTypeDef_RefusesWhatIkemenGOWouldReadDifferently(t *testing.T) {
	cases := map[string]TrueTypeDef{
		"no file":       {},
		"not a font":    {File: "a.png"},
		"comment":       {File: "a;b.ttf"},
		"line break":    {File: "a\nb.ttf"},
		"size too big":  {File: "a.ttf", Size: Point{X: 70000}},
		"negative size": {File: "a.ttf", Size: Point{Y: -1}},
		"colours":       {File: "a.ttf", Colors: 256},
		"bank type":     {File: "a.ttf", BankType: "other"},
	}
	for name, def := range cases {
		if _, err := WriteTrueTypeDef(def); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func TestV2KeyLines_GiveTheLineOfEachKeyAndWhichOfTwoCounts(t *testing.T) {
	src := "\ufeff; font\r\n[Def]\r\nType = truetype ; ttf\r\nFile = a.ttf\r\nSize = 8,8\r\nsize = 9,9\r\n\r\n[Map]\r\nx = 1\r\n[Def]\r\nFile = b.ttf\r\n"
	got := V2KeyLines([]byte(src))
	want := []KeyLine{
		{0, "type", "truetype", 3, true}, {0, "file", "a.ttf", 4, true}, {0, "size", "8,8", 5, true}, {0, "size", "9,9", 6, false},
		{1, "file", "b.ttf", 11, true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}
