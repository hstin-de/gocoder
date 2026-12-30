package goc

import (
	"cmp"
	"math"
	"slices"

	"hstin/gocoder/internal/search"
)

// One or two letters can match hundreds of thousands of places. The file
// holds a small language-independent shortlist and the exact distinct count
// for each such prefix. The query checks a score bound before using it.
const (
	shortKeys  = 26 + 26*26
	shortEntry = 12 // distinct count, offset of the list, length of the list
	shortKeep  = 256
)

func shortKey(i int) string {
	last := string(rune('a' + i%26))
	if i < 26 {
		return last
	}
	return string(rune('a'+i/26-1)) + last
}

// The position of q in the table, or -1.
func shortIndex(q string) int {
	if len(q) == 0 || len(q) > 2 {
		return -1
	}
	at := -1
	for i := 0; i < len(q); i++ {
		if q[i] < 'a' || q[i] > 'z' {
			return -1
		}
		at = (at+1)*26 + int(q[i]-'a')
	}
	return at
}

func (g *DB) score(i int) int { return int(u16(g.d[scores][2*i:])) }

// The static rank and the population give one dense score per place, which
// avoids a search in the sparse population column for every hit.
func (d *image) buildScores(n int) {
	ranks, pops := d[scores], d[population]
	d[scores] = make([]byte, 0, 2*n)
	for i := 0; i < n; i++ {
		var pop uint32
		if len(pops) > 0 && int(u32(pops)) == i {
			pop = u32(pops[4:])
			pops = pops[8:]
		}
		d[scores] = le.AppendUint16(d[scores], uint16(search.Base(int(u16(ranks[2*i:])), pop)))
	}
}

// Everything derived from the other sections. Expects final scores.
func (d *image) derive(n int, words *search.FoldedBuilder) {
	f := words.Build()
	d[foldKeys], d[foldASCII], d[foldClean] = f.Keys, f.ASCII, f.Clean

	d[textLen] = make([]byte, n)
	var buf []byte
	for i := range d[textLen] {
		buf = normalize(buf[:0], d.name(i, 0), math.MaxUint8)
		d[textLen][i] = uint8(min(len(buf), math.MaxUint8))
	}
	for b := d[fuzzyRef]; len(b) > 0; b = b[8:] {
		r := reader(d[fuzzyText][u32(b[4:]):])
		d[textLen][u32(b)] = uint8(min(len(r.str()), math.MaxUint8))
	}

	g := &DB{d: *d, n: n, folded: f}
	table := make([]byte, 0, shortKeys*shortEntry)
	var lists []byte
	for i := 0; i < shortKeys; i++ {
		key := shortKey(i)
		var ids []int
		for _, h := range []search.Matches{g.prefix(key), g.folded.Normalized(key)} {
			for j := 0; j < h.Count; j++ {
				ids = append(ids, h.ID(j))
			}
		}
		slices.Sort(ids)
		ids = slices.Compact(ids)
		slices.SortFunc(ids, func(a, b int) int { return cmp.Or(cmp.Compare(g.score(b), g.score(a)), cmp.Compare(a, b)) })
		kept := ids[:min(len(ids), shortKeep)]
		table = le.AppendUint32(table, small(len(ids)))
		table = le.AppendUint32(table, small(shortKeys*shortEntry+len(lists)))
		table = le.AppendUint32(table, small(len(kept)))
		for _, id := range kept {
			lists = le.AppendUint32(lists, small(id))
		}
	}
	d[shortlists] = append(table, lists...)
}

// Exact and prefix hits have identical weights for one or two letters.
// If a skipped place can even tie the last result, use the full search.
func (g *DB) initial(q string, limit int, top *[]candidate, rank func(int, search.Match)) int {
	at := shortIndex(q)
	if at < 0 {
		return 0
	}
	entry := g.d[shortlists][at*shortEntry:]
	count, kept := int(u32(entry)), int(u32(entry[8:]))
	if kept < limit {
		return 0
	}
	list := g.d[shortlists][u32(entry[4:]):][:4*kept]
	match := search.ShortPrefix(q)
	for ; len(list) > 0; list = list[4:] {
		id := int(u32(list))
		if len(*top) == limit && g.score(id)+match.UpperBound() < (*top)[limit-1].rank {
			return count
		}
		rank(id, match)
	}
	if kept == count {
		return count
	}
	*top = (*top)[:0]
	return 0
}
