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

func TestLocalizedNameKeepsDisplayedLabel(t *testing.T) {
	tags := map[string]string{
		"name": "London", "name:zh": "伦敦;倫敦",
		"alt_name": "Londres;Londyn", "short_name": "London",
	}
	want := []string{"londres", "londyn", "伦敦", "伦敦;倫敦", "倫敦"}
	if got := alternateNames(tags); !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}
