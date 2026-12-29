package search

import (
	"bytes"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Fold Latin diacritics only. In particular, removing all Unicode marks
// would also collapse distinct names written in other scripts.
func fold(s string) string {
	if isASCII(s) {
		return s
	}
	var out strings.Builder
	latin := false
	for _, c := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn, c) {
			if latin {
				continue
			}
		} else {
			latin = unicode.Is(unicode.Latin, c)
		}
		switch c {
		case 'ł':
			c = 'l'
		case 'ø':
			c = 'o'
		case 'đ', 'ð':
			c = 'd'
		case 'ß':
			out.WriteString("ss")
			continue
		case 'æ':
			out.WriteString("ae")
			continue
		case 'œ':
			out.WriteString("oe")
			continue
		}
		out.WriteRune(c)
	}
	return norm.NFC.String(out.String())
}

// Folded supplements the on-disk dictionary with normalized spellings
// and ASCII alternatives. Unchanged keys stay in the original index.
type Folded struct {
	data       []byte
	entries    []entry
	normalized []normalizedName
}
type normalizedName struct {
	key string
	doc int
}
type entry struct{ offset, doc int }

func (f *Folded) Add(key string, ids Matches) {
	if clean := canonical(key); clean != key && clean != "" {
		key = clean
		for j := 0; j < ids.Count; j++ {
			f.normalized = append(f.normalized, normalizedName{key, ids.ID(j)})
		}
	}
	if len(key) < 3 || isASCII(key) {
		return
	}
	// Skip scripts which cannot produce an ASCII key.
	for _, r := range key {
		if r >= utf8.RuneSelf && !unicode.Is(unicode.Latin, r) && !unicode.Is(unicode.Mn, r) {
			return
		}
	}
	plain := fold(key)
	if len(plain) < 3 || !isASCII(plain) {
		return
	}
	// Folded queries are bounded to 128 bytes. Keep one more byte to
	// distinguish a prefix from a complete key.
	plain = plain[:min(len(plain), 129)]
	off := len(f.data)
	f.data = append(f.data, byte(len(plain)))
	f.data = append(f.data, plain...)
	for j := 0; j < ids.Count; j++ {
		f.entries = append(f.entries, entry{off, ids.ID(j)})
	}
}

func (f *Folded) key(e entry) []byte {
	b := f.data[e.offset:]
	return b[1 : 1+int(b[0])]
}

func (f *Folded) Sort() {
	slices.SortFunc(f.normalized, func(a, b normalizedName) int { return strings.Compare(a.key, b.key) })
	slices.SortFunc(f.entries, func(a, b entry) int { return bytes.Compare(f.key(a), f.key(b)) })
}

func (f *Folded) lower(q string) int {
	return sort.Search(len(f.entries), func(i int) bool { return string(f.key(f.entries[i])) >= q })
}

func (f *Folded) normalizedFrom(q string) []normalizedName {
	lo := sort.Search(len(f.normalized), func(i int) bool { return f.normalized[i].key >= q })
	return f.normalized[lo:]
}

func (f *Folded) Normalized(q string) Matches {
	tail := f.normalizedFrom(q)
	if len(tail) == 0 || !strings.HasPrefix(tail[0].key, q) {
		return Matches{}
	}
	hi := sort.Search(len(tail), func(i int) bool { return !strings.HasPrefix(tail[i].key, q) })
	n := sort.Search(hi, func(i int) bool { return len(tail[i].key) > len(q) })
	return Matches{Count: hi, Exact: n, ID: func(i int) int { return tail[i].doc }}
}

func (f *Folded) exact(key string, emit func(int)) {
	for _, e := range f.normalizedFrom(key) {
		if e.key != key {
			break
		}
		emit(e.doc)
	}
	if len(key) < 3 || len(key) > 128 || !isASCII(key) {
		return
	}
	for _, e := range f.entries[f.lower(key):] {
		if string(f.key(e)) != key {
			break
		}
		emit(e.doc)
	}
}

func (f *Folded) Lookup(q string) Matches {
	if len(q) < 3 || len(q) > 128 || !isASCII(q) {
		return Matches{}
	}
	lo := f.lower(q)
	tail := f.entries[lo:]
	hi := sort.Search(len(tail), func(i int) bool { return !bytes.HasPrefix(f.key(tail[i]), []byte(q)) })
	exact := sort.Search(hi, func(i int) bool { return len(f.key(tail[i])) > len(q) })
	return Matches{Count: hi, Exact: exact, ID: func(i int) int { return tail[i].doc }}
}
