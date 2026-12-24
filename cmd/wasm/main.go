//go:build js && wasm

// Command wasm is the WebAssembly entry point of the fnt library: it exposes, as the global OpenKakutouFnt, the
// writer of a TrueType font definition and the reader of a v2 definition with the line of each key, for the
// editors that make or show a font .def (backlog item 004, wanted by the lifebar editor).
package main

import (
	"encoding/json"
	"fmt"
	"syscall/js"

	"github.com/openkakutou/fnt"
	guard "github.com/openkakutou/fnt/cmd/wasm/internal/guard"
)

func main() {
	js.Global().Set("OpenKakutouFnt", js.ValueOf(map[string]any{
		"writeTrueTypeDef": js.FuncOf(writeTrueTypeDef),
		"parseDef":         js.FuncOf(parseDef),
	}))
	select {}
}

func failure(err error) any {
	return map[string]any{"bytes": nil, "font": nil, "keyLines": nil, "error": err.Error()}
}

// writeTrueTypeDef is OpenKakutouFnt.writeTrueTypeDef(json): json is a string of
// { file, sizeX, sizeY, spacingX, spacingY, offsetX, offsetY, colors?, bankType? }. It returns { bytes, error }:
// bytes is a Uint8Array of the .def text, null on error.
func writeTrueTypeDef(this js.Value, args []js.Value) any {
	return guard.Recover("writeTrueTypeDef", failure, func() any {
		if len(args) != 1 || args[0].Type() != js.TypeString {
			return failure(fmt.Errorf("OpenKakutouFnt.writeTrueTypeDef: expected 1 argument (a JSON string)"))
		}
		var in struct {
			File                                               string
			SizeX, SizeY, SpacingX, SpacingY, OffsetX, OffsetY int
			Colors                                             int
			BankType                                           string
		}
		if err := json.Unmarshal([]byte(args[0].String()), &in); err != nil {
			return failure(fmt.Errorf("OpenKakutouFnt.writeTrueTypeDef: %w", err))
		}
		text, err := fnt.WriteTrueTypeDef(fnt.TrueTypeDef{
			File: in.File, Size: fnt.Point{X: in.SizeX, Y: in.SizeY}, Spacing: fnt.Point{X: in.SpacingX, Y: in.SpacingY},
			Offset: fnt.Point{X: in.OffsetX, Y: in.OffsetY}, Colors: in.Colors, BankType: in.BankType,
		})
		if err != nil {
			return failure(err)
		}
		out := js.Global().Get("Uint8Array").New(len(text))
		js.CopyBytesToJS(out, text)
		return map[string]any{"bytes": out, "error": nil}
	})
}

// parseDef is OpenKakutouFnt.parseDef(bytes): bytes is a Uint8Array holding a v2 .def. It returns
// { font, keyLines, error }: font is { type, file, sizeX, sizeY, spacingX, spacingY, offsetX, offsetY, colors,
// bankType } as Ikemen GO reads the definition, keyLines the array of { section, key, value, line, counts } of
// every key of every [Def] section (see fnt.KeyLine).
func parseDef(this js.Value, args []js.Value) any {
	return guard.Recover("parseDef", failure, func() any {
		if len(args) != 1 || args[0].Type() != js.TypeObject {
			return failure(fmt.Errorf("OpenKakutouFnt.parseDef: expected 1 argument (a Uint8Array)"))
		}
		data := make([]byte, args[0].Length())
		js.CopyBytesToGo(data, args[0])
		font := fnt.ReadDocumentV2(data).Font
		raw, err := json.Marshal(fnt.V2KeyLines(data))
		if err != nil {
			return failure(err)
		}
		var lines []any
		if err := json.Unmarshal(raw, &lines); err != nil {
			return failure(err)
		}
		if lines == nil {
			lines = []any{}
		}
		return map[string]any{
			"font": map[string]any{
				"type": font.Type, "file": font.File, "bankType": font.BankType, "colors": font.Colors,
				"sizeX": font.Size.X, "sizeY": font.Size.Y, "spacingX": font.Spacing.X, "spacingY": font.Spacing.Y,
				"offsetX": font.Offset.X, "offsetY": font.Offset.Y,
			},
			"keyLines": lines,
			"error":    nil,
		}
	})
}
