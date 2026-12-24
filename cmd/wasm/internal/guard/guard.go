// Package guard turns a panic inside an exported WASM call into that call's documented error result. It lives
// outside the js-tagged glue so that `go test` can exercise it.
package guard

import "fmt"

// Recover runs call and returns its result; a panic is recovered and failure builds the call's result from an
// error naming the call (OpenKakutouFnt.<name>) and the panic value.
func Recover(name string, failure func(error) any, call func() any) (result any) {
	defer func() {
		if r := recover(); r != nil {
			result = failure(fmt.Errorf("OpenKakutouFnt.%s: internal panic: %v", name, r))
		}
	}()
	return call()
}
