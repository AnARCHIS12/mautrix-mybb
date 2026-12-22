package i18n

import (
	"strings"
	"testing"
)

func TestLanguagesHaveTheSameKeys(t *testing.T) {
	for lang, table := range messages {
		if len(table) != len(messages["eo"]) {
			t.Errorf("%s has %d keys, eo has %d", lang, len(table), len(messages["eo"]))
		}
		for key, reference := range messages["eo"] {
			if table[key] == "" || strings.Count(table[key], "%") != strings.Count(reference, "%") {
				t.Errorf("%s: bad or missing %q", lang, key)
			}
		}
	}
}
