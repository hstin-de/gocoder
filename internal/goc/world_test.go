package goc

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func world(t testing.TB) *DB {
	t.Helper()
	path := os.Getenv("TEST_GOC")
	if path == "" {
		t.Skip("set TEST_GOC to a v3 world database")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := Open(f)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.Close() })
	return g
}

// This is a repeatable comparison across revisions, not a curated relevance
// judgment. Homonyms and shared prefixes cannot all be first.
func TestWorldRanking(t *testing.T) {
	g := world(t)
	for _, mode := range []string{"name", "de", "en", "prefix", "swap"} {
		lang := mode
		if mode == "swap" || mode == "prefix" {
			lang = "de"
		}
		correct, total := 0, 0
		for b := g.d[population]; len(b) > 0; b = b[8:] {
			p := u32(b[4:])
			if p < 1_000_000 || p > 40_000_000 {
				continue
			}
			doc := int(u32(b))
			q := strings.ToLower(strings.TrimSpace(string(g.d.name(doc, g.langs[lang]))))
			if mode == "swap" || mode == "prefix" {
				r := []rune(q)
				if len(r) < 5 {
					continue
				}
				if mode == "prefix" {
					q = strings.TrimSpace(string(r[:4]))
				} else {
					i := len(r) / 2
					if r[i-1] == r[i] {
						continue
					}
					r[i-1], r[i] = r[i], r[i-1]
					q = string(r)
				}
			}
			total++
			_, rows := g.Search(q, lang, 10)
			for place := range rows {
				if place.ID == g.id(doc) {
					correct++
				}
				break
			}
		}
		t.Logf("%s: %d/%d first", mode, correct, total)
	}
}

func TestWorldInitials(t *testing.T) {
	g := world(t)
	full := *g
	full.d[shortlists] = make([]byte, shortKeys*shortEntry)
	for i := 0; i < shortKeys; i++ {
		c := shortKey(i)
		for _, lang := range []string{"name", "de", "en", "zh"} {
			for _, limit := range []int{1, 10, 100} {
				n, rows := g.Search(c, lang, limit)
				count, want := full.Search(c, lang, limit)
				if n != count || !slices.Equal(slices.Collect(rows), slices.Collect(want)) {
					t.Fatalf("shortlist mismatch for %s/%s, limit %d", c, lang, limit)
				}
			}
		}
	}
}

func BenchmarkWorldInitials(b *testing.B) {
	g := world(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, rows := g.Search(string(rune('a'+i%26)), "de", 10)
		for range rows {
		}
	}
}

// Compare random access with an independent sequential walk of the entire
// dictionary, including keys compressed against the previous record.
func TestWorldPrefixIndex(t *testing.T) {
	g := world(t)
	r := reader(g.d[lex])
	var key []byte
	offset, keys := 0, 0
	for len(r) > 0 {
		shared := r.variable()
		key = append(key[:shared], r.str()...)
		count := r.variable()
		start, n := g.bound(key, false)
		if start != offset || n != count {
			t.Fatalf("key %q at %d: got (%d,%d), want (%d,%d)", key, keys, start, n, offset, count)
		}
		offset += count
		keys++
	}
	if offset*4 != len(g.d[docs]) {
		t.Fatal("posting count mismatch")
	}
	t.Logf("verified %d keys and %d postings", keys, offset)
}

// Compare the bounded selection to a complete sort for representative
// broad prefixes, names with accents, translated aliases and misspellings.
func TestWorldOrdering(t *testing.T) {
	g := world(t)
	for _, q := range []string{"san", "ber", "köl", "mün", "sao", "saint-etienne", "toky", "mosc", "ceske budejovice", "miunich", "cologe", "kln", "beriln", "san jose", "東京"} {
		for _, lang := range []string{"name", "de", "en"} {
			count, rows := g.Search(q, lang, -1)
			all := slices.Collect(rows)
			seen := make(map[int64]bool)
			for i, n := range all {
				if seen[n.ID] {
					t.Fatalf("duplicate %d for %q", n.ID, q)
				}
				seen[n.ID] = true
				if i == 0 {
					continue
				}
				prev := all[i-1]
				if n.Rank > prev.Rank || n.Rank == prev.Rank && (n.Name < prev.Name || n.Name == prev.Name && n.ID < prev.ID) {
					t.Fatalf("incorrect order for %q/%s at %d", q, lang, i)
				}
			}
			if len(all) != count {
				t.Fatalf("incorrect total for %q", q)
			}
			for _, limit := range []int{1, 10, 100, 101} {
				n, page := g.Search(q, lang, limit)
				if n != count || !slices.Equal(slices.Collect(page), all[:min(limit, len(all))]) {
					t.Fatalf("incorrect page for %q/%s limit %d", q, lang, limit)
				}
			}
		}
	}
}
