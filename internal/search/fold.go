package search

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"math"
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
// All tables are plain bytes, so a database file can supply them directly.
type Folded struct {
	// Keys holds each key after its 16-bit length.
	Keys []byte
	// ASCII and Clean are sorted by key. An entry holds the 32-bit key
	// offset followed by the 32-bit place number.
	ASCII, Clean []byte
}

const foldedEntry = 8

type FoldedBuilder struct {
	keys         []byte
	ascii, clean []foldedPlace
}

type foldedPlace struct{ key, doc uint32 }

func (b *FoldedBuilder) Add(key string, ids Matches) {
	add := func(list *[]foldedPlace, key string) {
		at := uint32(len(b.keys))
		b.keys = binary.LittleEndian.AppendUint16(b.keys, uint16(len(key)))
		b.keys = append(b.keys, key...)
		for j := 0; j < ids.Count; j++ {
			*list = append(*list, foldedPlace{at, uint32(ids.ID(j))})
		}
	}
	if clean := canonical(key); clean != key && clean != "" && len(clean) <= math.MaxUint16 {
		key = clean
		add(&b.clean, key)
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
	add(&b.ascii, plain[:min(len(plain), 129)])
}

// Build sorts by key and place, so equal input always gives equal bytes.
func (b *FoldedBuilder) Build() Folded {
	table := func(list []foldedPlace) []byte {
		slices.SortFunc(list, func(x, y foldedPlace) int {
			return cmp.Or(bytes.Compare(foldedKey(b.keys, x.key), foldedKey(b.keys, y.key)), cmp.Compare(x.doc, y.doc))
		})
		out := make([]byte, 0, len(list)*foldedEntry)
		for _, e := range list {
			out = binary.LittleEndian.AppendUint32(out, e.key)
			out = binary.LittleEndian.AppendUint32(out, e.doc)
		}
		return out
	}
	return Folded{Keys: b.keys, ASCII: table(b.ascii), Clean: table(b.clean)}
}

func foldedKey(keys []byte, at uint32) []byte {
	b := keys[at:]
	return b[2 : 2+int(binary.LittleEndian.Uint16(b))]
}

func (f *Folded) key(table []byte, i int) []byte {
	return foldedKey(f.Keys, binary.LittleEndian.Uint32(table[i*foldedEntry:]))
}

func foldedDoc(table []byte, i int) int {
	return int(binary.LittleEndian.Uint32(table[i*foldedEntry+4:]))
}

func (f *Folded) lower(table []byte, q string) int {
	return sort.Search(len(table)/foldedEntry, func(i int) bool { return string(f.key(table, i)) >= q })
}

func (f *Folded) matches(table []byte, q string) Matches {
	tail := table[f.lower(table, q)*foldedEntry:]
	n := sort.Search(len(tail)/foldedEntry, func(i int) bool { return !bytes.HasPrefix(f.key(tail, i), []byte(q)) })
	exact := sort.Search(n, func(i int) bool { return len(f.key(tail, i)) > len(q) })
	return Matches{Count: n, Exact: exact, ID: func(i int) int { return foldedDoc(tail, i) }}
}

func (f *Folded) Normalized(q string) Matches { return f.matches(f.Clean, q) }

func (f *Folded) Lookup(q string) Matches {
	if !foldable(q) {
		return Matches{}
	}
	return f.matches(f.ASCII, q)
}

func foldable(q string) bool { return len(q) >= 3 && len(q) <= 128 && isASCII(q) }

func (f *Folded) exact(key string, emit func(int)) {
	each := func(table []byte) {
		for i := f.lower(table, key); i < len(table)/foldedEntry && string(f.key(table, i)) == key; i++ {
			emit(foldedDoc(table, i))
		}
	}
	each(f.Clean)
	if foldable(key) {
		each(f.ASCII)
	}
}
