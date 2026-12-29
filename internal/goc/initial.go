package goc

import (
	"slices"

	"hstin/gocoder/internal/search"
)

// A single initial can match hundreds of thousands of places. Keep a small
// language-independent shortlist and the exact distinct count for each
// Latin letter. The query checks a score bound before using the shortlist.
type initial struct {
	count int
	docs  []int
}

func (g *DB) indexInitials() {
	const keep = 256
	var seen []uint64
	for c := 'a'; c <= 'z'; c++ {
		raw, normalized := g.prefix(string(c)), g.folded.Normalized(string(c))
		if raw.Count+normalized.Count <= keep {
			continue
		}
		if seen == nil {
			seen = make([]uint64, (g.n+63)/64)
		} else {
			clear(seen)
		}
		v := &g.initials[c-'a']
		// Periodically trim a batch to bound temporary memory even on a world file.
		trim := func() {
			slices.SortFunc(v.docs, func(a, b int) int { return int(g.baseRank[b]) - int(g.baseRank[a]) })
			v.docs = v.docs[:min(len(v.docs), keep)]
		}
		for _, h := range []search.Matches{raw, normalized} {
			for j := 0; j < h.Count; j++ {
				id := h.ID(j)
				bit := uint64(1) << (id & 63)
				if seen[id>>6]&bit != 0 {
					continue
				}
				seen[id>>6] |= bit
				v.count++
				if len(v.docs) >= keep && g.baseRank[id] <= g.baseRank[v.docs[keep-1]] {
					continue
				}
				v.docs = append(v.docs, id)
				if len(v.docs) == keep || len(v.docs) == 2*keep {
					trim()
				}
			}
		}
		trim()
	}
}

// Exact and prefix hits have identical weights for a single letter.
// If a skipped place can even tie the last result, use the full search.
func (g *DB) initial(q string, limit int, top *[]candidate, rank func(int, search.Match)) int {
	if len(q) != 1 || q[0] < 'a' || q[0] > 'z' {
		return 0
	}
	v := g.initials[q[0]-'a']
	if len(v.docs) < limit {
		return 0
	}
	match := search.ShortPrefix(q)
	for _, id := range v.docs {
		if len(*top) == limit && int(g.baseRank[id])+match.UpperBound() < (*top)[limit-1].rank {
			return v.count
		}
		rank(id, match)
	}
	if len(v.docs) == v.count {
		return v.count
	}
	*top = (*top)[:0]
	return 0
}
