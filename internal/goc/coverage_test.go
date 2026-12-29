package goc

import (
	"math/bits"
	"strings"
	"testing"

	"hstin/gocoder/internal/search"
)

// TestWorldNameCoverage starts with the records instead of the dictionary.
// An internally consistent dictionary can still be missing a place or name.
func TestWorldNameCoverage(t *testing.T) {
	g := world(t)
	var checked, missing, changed, repaired, unreachable, empty [2]int
	for doc := 0; doc < g.n; doc++ {
		r := reader(g.d[names][u32(g.d[nameRef][doc*4:]):])
		translations := bits.OnesCount16(u16(r.take(2)))
		contains := func(q string) bool {
			start, n := g.bound([]byte(q), false)
			for i := start; i < start+n; i++ {
				if int(u32(g.d[docs][4*i:])) == doc {
					return true
				}
			}
			return false
		}
		for j := 0; j <= translations; j++ {
			name := string(r.str())
			k := min(1, j)
			checked[k]++
			raw := strings.ToLower(name)
			q := search.Normalize(name)
			if q == "" {
				empty[k]++
				continue
			}
			rawOK := contains(raw)
			if !rawOK {
				missing[k]++
				if missing[k] <= 5 {
					t.Logf("missing raw key %q for %d", raw, g.id(doc))
				}
			}
			if raw != q {
				changed[k]++
			}
			if raw == q && rawOK || raw != q && contains(q) {
				continue
			}
			h := g.folded.Normalized(q)
			present := false
			for i := 0; i < h.Exact; i++ {
				if h.ID(i) == doc {
					present = true
					break
				}
			}
			if present {
				// Check the query path too, including deduplication and
				// merges with the original dictionary for these cases.
				_, rows := g.Search(q, "name", -1)
				occurrences := 0
				for n := range rows {
					if n.ID == g.id(doc) {
						occurrences++
					}
				}
				if occurrences != 1 {
					t.Fatalf("%q: ID %d occurs %d times", q, g.id(doc), occurrences)
				}
				repaired[k]++
				continue
			}
			unreachable[k]++
			if unreachable[k] <= 5 {
				t.Logf("missing normalized key %q from %q for %d", q, raw, g.id(doc))
			}
		}
	}
	for k, label := range []string{"local", "translation"} {
		t.Logf("%s: %d checked, %d empty, %d missing raw, %d changed, %d repaired, %d missing normalized exact posting", label, checked[k], empty[k], missing[k], changed[k], repaired[k], unreachable[k])
		if unreachable[k] != 0 {
			t.Errorf("%s: %d names lack an exact posting", label, unreachable[k])
		}
	}
}
