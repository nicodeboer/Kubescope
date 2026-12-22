package explain

import (
	"testing"

	"kubescope/internal/i18n"
)

func TestExplanationsAreTranslated(t *testing.T) {
	i18n.SetLanguage("nl")
	defer i18n.SetLanguage("en")
	// Field names are the same in both languages, so compare sentences only.
	for kind, info := range kinds {
		if i18n.Text(info.Summary) == info.Summary {
			t.Errorf("%s: summary not translated", kind)
		}
		if got := Kind(kind).Summary; got != i18n.Text(info.Summary) {
			t.Errorf("%s: Kind returned %q", kind, got)
		}
	}
	for _, c := range Commands("Pod", "ns", "p") {
		if c.Label == "Show the object" {
			t.Error("command label not translated")
		}
	}
}
