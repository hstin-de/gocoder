package generate

import (
	"slices"
	"testing"
)

func TestAlternateNames(t *testing.T) {
	tags := map[string]string{
		"name": "München", "name:de": "MU\u0308NCHEN", "name:en": "Munich",
		"alt_name": " Munchen; Munich; ;", "short_name": "MUC",
		"alt_name:de": "Muenchen;  Stadt   München", "old_name": "Munichen",
	}
	want := []string{"muc", "muenchen", "munchen", "munich", "stadt münchen"}
	if got := alternateNames(tags); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
