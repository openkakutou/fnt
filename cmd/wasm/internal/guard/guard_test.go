package guard

import (
	"strings"
	"testing"
)

func TestRecover_PanicBecomesFailureNamingCallAndValue(t *testing.T) {
	got := Recover("parseDef", func(err error) any { return err.Error() }, func() any { panic("boom") })
	if msg, _ := got.(string); !strings.Contains(msg, "OpenKakutouFnt.parseDef") || !strings.Contains(msg, "boom") {
		t.Errorf("got %v", got)
	}
}
