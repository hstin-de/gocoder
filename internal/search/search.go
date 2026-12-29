// Package search shares query expansion and ranking between the two file readers.
package search

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

func Normalize(s string) string {
	return canonical(strings.ToLower(s))
}

// The dictionary already contains lowercase keys. Avoid allocating a slice
// of fields for every key when opening a world file.
func canonical(s string) string {
	for _, r := range s {
		if isApostrophe(r) {
			s = strings.Map(func(r rune) rune {
				if isApostrophe(r) {
					return '\''
				}
				return r
			}, s)
			break
		}
	}
	for i, r := range s {
		if r == ' ' {
			if i != 0 && i+1 < len(s) && s[i-1] != ' ' {
				continue
			}
		} else if !unicode.IsSpace(r) {
			continue
		}
		s = strings.Join(strings.Fields(s), " ")
		break
	}
	return norm.NFC.String(s)
}

// OSM and phone keyboards disagree on which apostrophe to use.
func isApostrophe(r rune) bool {
	switch r {
	case '`', '´', '‘', '’', 'ʻ', 'ʼ', '′':
		return true
	}
	return false
}

// Keep the original key first. Only try a bounded number of alternative
// spellings, never a Cartesian product of substitutions.
func spellings(q string) []string {
	keys := []string{q}
	if utf8.RuneCountInString(q) < 3 || len(q) > 128 {
		return keys
	}
	add := func(key string) {
		if len(keys) < 16 && key != "" && !slices.Contains(keys, key) {
			keys = append(keys, key)
		}
	}

	add(strings.ReplaceAll(q, " ", "-"))
	add(strings.ReplaceAll(q, "-", " "))
	first, rest, _ := strings.Cut(q, " ")
	if rest != "" && (first == "st" || first == "st." || first == "sankt" || first == "saint") {
		add("sankt " + rest)
		add("saint " + rest)
		add("st. " + rest)
	}
	for _, key := range keys {
		add(umlauts.Replace(key))
	}
	return keys
}

var umlauts = strings.NewReplacer("ae", "ä", "oe", "ö", "ue", "ü")

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// Matches contains all postings for a prefix. The exact key, if present,
// comes first in both the trie and the sorted v2 dictionary.
type Matches struct {
	Count, Exact int
	ID           func(int) int
}

type Kind int

const (
	Prefix Kind = iota
	Exact
	Correction
	Fuzzy
)

// ShortPrefix is also used to score single-letter shortlists.
func ShortPrefix(q string) Match {
	return Match{Kind: Prefix, keys: []string{q}, Weight: 330}
}

type Source struct {
	Prefix func(string) Matches
	Exact  func(string, func(int))
	Fuzzy  func(string, int, func(int, int))
}

// Visit stronger matches first so deduplication retains the best match.
// The reader manages storage and returns its distinct candidate count.
func (f *Folded) Visit(q string, src Source, prepare func(int), add func(int, Match) int) {
	n := utf8.RuneCountInString(q)
	keys := spellings(q)
	hits := make([]Matches, 0, len(keys)*2)
	total, exact := 0, 0
	addHits := func(h Matches) {
		if h.Count == 0 {
			return
		}
		hits = append(hits, h)
		total += h.Count
		exact += h.Exact
	}
	for _, key := range keys {
		addHits(src.Prefix(key))
		addHits(f.Normalized(key))
		addHits(f.Lookup(key))
	}
	// An explicitly accented prefix is strong evidence. Do not mix in
	// unrelated unaccented names when the user already typed a match.
	if total == 0 && !isASCII(q) && n >= 3 {
		if plain := fold(q); plain != q {
			keys = append(keys, plain)
			addHits(src.Prefix(plain))
			addHits(f.Normalized(plain))
			addHits(f.Lookup(plain))
		}
	}
	if prepare != nil {
		prepare(total)
	}
	found := 0
	// When several full spellings compete and most postings are exact,
	// a local name gets a small edge over a translated namesake. Avoid
	// boosting tiny exact matches in a short, broad autocomplete query.
	exactMatch := Match{Kind: Exact, keys: keys, Weight: 500, preferLocal: exact > 1 && (n >= 6 || exact >= total-exact)}
	prefixMatch := Match{Kind: Prefix, keys: keys, Weight: 430}
	// Short names often collide with the beginning of a much larger city.
	if n <= 4 {
		exactMatch.Weight = 435
		prefixMatch.Weight = 380
	}
	if n <= 2 && isASCII(q) {
		prefixMatch = ShortPrefix(q)
		exactMatch = prefixMatch
	}
	for _, h := range hits {
		for i := 0; i < h.Exact; i++ {
			found = add(h.ID(i), exactMatch)
		}
	}
	for _, h := range hits {
		for i := h.Exact; i < h.Count; i++ {
			found = add(h.ID(i), prefixMatch)
		}
	}
	if exact > 0 || found >= 10 || n < 3 || n > 64 {
		return
	}
	// Some databases only index the bare name (e.g. New York).
	if base, ok := strings.CutSuffix(q, " city"); ok && found == 0 && len(base) >= 3 {
		matched := false
		for _, h := range []Matches{src.Prefix(base), f.Normalized(base)} {
			matched = matched || h.Exact > 0
			for i := 0; i < h.Exact; i++ {
				add(h.ID(i), Match{Kind: Exact, keys: []string{base}, Weight: 500})
			}
		}
		if matched {
			return
		}
	}
	// Posting lists in legacy files can contain trigrams from every
	// language, but only one comparison string per place. Probe the full
	// dictionary for likely typos before falling back to that lossy index.
	if f.corrections(q, n, src.Exact, add) {
		return
	}
	distance := 1
	if n > 5 {
		distance = 2
	}
	src.Fuzzy(q, distance, func(i, edits int) {
		// Allow a close correction to outrank an obscure prefix, but give
		// two-edit guesses much less weight.
		bonus := 200
		if edits > 1 {
			bonus = 65
		}
		add(i, Match{Kind: Fuzzy, Weight: bonus})
	})
}

// A place may match multiple corrected keys. Keep the keys for each
// class together so their order cannot change a place's score.
func (f *Folded) corrections(q string, n int, exact func(string, func(int)), add func(int, Match) int) bool {
	var ids []int
	var keys []string
	emit := func(id int) { ids = append(ids, id) }
	probe := func(key string) {
		before := len(ids)
		exact(key, emit)
		f.exact(key, emit)
		if len(ids) > before {
			keys = append(keys, key)
		}
	}
	flush := func(bonus int) {
		m := Match{Kind: Correction, keys: keys, Weight: bonus, preferLocal: true}
		for _, id := range ids {
			add(id, m)
		}
	}
	if n >= 4 && n <= 32 {
		chars := []rune(q)
		for i := 1; i < n; i++ {
			if chars[i-1] == chars[i] {
				continue
			}
			chars[i-1], chars[i] = chars[i], chars[i-1]
			probe(string(chars))
			chars[i-1], chars[i] = chars[i], chars[i-1]
		}
	}
	swapped := len(ids) > 0
	if swapped {
		flush(275)
		ids, keys = nil, nil
	}
	if n <= 16 && isASCII(q) {
		singleEdits(q, probe)
		flush(200)
	}
	return swapped || len(ids) > 0
}

// Generate only a single change. Repeated letters can yield the same
// key from multiple positions, so probe only the first such position.
func singleEdits(q string, probe func(string)) {
	const alphabet = "abcdefghijklmnopqrstuvwxyz -"
	for i := 0; i <= len(q); i++ {
		if i < len(q) && (i == 0 || q[i] != q[i-1]) {
			probe(q[:i] + q[i+1:])
		}
		for j := 0; j < len(alphabet); j++ {
			c := alphabet[j : j+1]
			if i == 0 || q[i-1] != c[0] {
				probe(q[:i] + c + q[i:])
			}
			if i < len(q) && q[i] != c[0] {
				probe(q[:i] + c + q[i+1:])
			}
		}
	}
}
