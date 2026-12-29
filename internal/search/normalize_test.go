package search

import "testing"

func TestNormalizeApostrophes(t *testing.T) {
	for _, in := range []string{"Ji’an", "Ji'an", "JIʼAN", "ji‘an", "Ji`an", " ji´an"} {
		if got := Normalize(in); got != "ji'an" {
			t.Errorf("%q: got %q", in, got)
		}
	}
}
