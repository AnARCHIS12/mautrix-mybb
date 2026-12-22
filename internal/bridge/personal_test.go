package bridge

import (
	"encoding/json"
	"strings"
	"testing"

	"mautrix-mybb/internal/forum"
)

func TestWebContentBoundsTheEncodedSize(t *testing.T) {
	long := strings.Repeat("<\x01", maxContent)
	for _, title := range []string{"", long} {
		msg := webContent(forum.WebPost{Text: long, HTML: long}, title)
		encoded, err := json.Marshal(msg)
		if err != nil || len(encoded) > maxContent {
			t.Errorf("encoded %d bytes, err %v", len(encoded), err)
		}
	}
}
