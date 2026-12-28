package goc

import (
	"bytes"
	"iter"
	"math"
	"math/bits"
	"regexp"
	"sort"
	"strings"

	"hstin/gocoder/mapping"
	"hstin/gocoder/structures"
	"hstin/gocoder/utils"
)

func (g *DB) id(i int) int64 {
	h := g.d[osmHigh]
	j := sort.Search(len(h)/8, func(j int) bool { return int(u32(h[8*j+4:])) > i }) - 1
	return int64(uint64(u32(h[8*j:]))<<32 | uint64(u32(g.d[osm][4*i:])))
}

func (g *DB) lookup(id int64) int {
	h := g.d[osmHigh]
	high, low := uint32(uint64(id)>>32), uint32(id)
	j := sort.Search(len(h)/8, func(j int) bool { return u32(h[8*j:]) >= high })
	if j == len(h)/8 || u32(h[8*j:]) != high {
		return -1
	}
	a, b := int(u32(h[8*j+4:])), g.n
	if j+1 < len(h)/8 {
		b = int(u32(h[8*j+12:]))
	}
	i := a + sort.Search(b-a, func(k int) bool { return u32(g.d[osm][4*(a+k):]) >= low })
	if i < b && u32(g.d[osm][4*i:]) == low {
		return i
	}
	return -1
}

// Sparse columns hold only documents with a value: sorted document IDs, each
// followed by a fixed-size value.
func sparse(b []byte, width, i int) []byte {
	n := len(b) / width
	j := sort.Search(n, func(j int) bool { return int(u32(b[width*j:])) >= i })
	if j < n && int(u32(b[width*j:])) == i {
		return b[width*j+4 : width*j+width]
	}
	return nil
}

func (d *image) name(i, k int) []byte {
	r := reader(d[names][u32(d[nameRef][4*i:]):])
	m := u16(r.take(2))
	if m&(1<<k) != 0 {
		skip := bits.OnesCount16(m&((1<<k)-1)) + 1
		for j := 0; j < skip; j++ {
			r.str()
		}
	}
	return r.str()
}

// Lower-case ASCII, turn every other run of bytes into one space and trim.
// Stop once the result is longer than limit, which is already too long to
// match. The legacy index also lower-cased a few non-ASCII letters into
// ASCII. The converter stores those texts as overrides.
func normalize(out, s []byte, limit int) []byte {
	gap := false
	for i := 0; i < len(s) && len(out) <= limit; i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			gap = true
			continue
		}
		if gap && len(out) > 0 {
			out = append(out, ' ')
		}
		gap = false
		out = append(out, c)
	}
	return out
}

func point(b []byte) [2]float32 {
	return [2]float32{math.Float32frombits(u32(b)), math.Float32frombits(u32(b[4:]))}
}

func (g *DB) Lookup(id int64, lang string) (structures.Place, bool) {
	i := g.lookup(id)
	if i < 0 {
		return structures.Place{}, false
	}
	return g.Node(i, lang), true
}

func (g *DB) Node(i int, lang string) structures.Place {
	return g.node(i, g.langs[lang])
}

func (g *DB) node(i, k int) structures.Place {
	// A region record starts with timezone and country, then one region and
	// subregion per language.
	m := g.d[regions][u32(g.d[regionRef][4*i:]):]
	r := reader(m[7:])
	for j := 0; j < 2*k; j++ {
		r.take(int(u16(r.take(2))))
	}
	reg := r.take(int(u16(r.take(2))))
	sub := r.take(int(u16(r.take(2))))
	p := point(g.d[coords][8*i:])
	box := [4]float32{p[0], p[1], p[0], p[1]}
	if v := sparse(g.d[boxes], 20, i); v != nil {
		for j := range box {
			box[j] = math.Float32frombits(u32(v[4*j:]))
		}
	}
	var pop uint32
	if v := sparse(g.d[population], 8, i); v != nil {
		pop = u32(v)
	}
	zone := "Etc/UTC"
	if z := int(u16(m)); z < len(utils.TimezoneNames) {
		zone = utils.TimezoneNames[z]
	}
	return structures.Place{
		ID: g.id(i), DocumentID: int64(i),
		Name: string(g.d.name(i, k)), Region: string(reg), SubRegion: string(sub),
		Country: mapping.GetCountryCode(int(m[2])), Timezone: zone,
		Population: pop, Coordinates: p, BoundingBox: box,
		Rank: int(u16(g.d[ranks][i*2:])),
	}
}

// Search the first full key of each 64-key block, then decode one block.
func (g *DB) bound(q []byte, upper bool) int {
	dir := g.d[lexRef]
	table := g.d[lex]
	pass := func(v []byte) bool {
		if upper && len(v) >= len(q) {
			return bytes.Compare(v[:len(q)], q) > 0
		}
		return bytes.Compare(v, q) >= 0
	}
	block := sort.Search(len(dir)/8, func(j int) bool {
		r := reader(table[u32(dir[8*j:]):])
		r.variable()
		return pass(r.str())
	}) - 1
	if block < 0 {
		return 0
	}
	r := reader(table[u32(dir[8*block:]):])
	pos := int(u32(dir[8*block+4:]))
	var buf [128]byte
	v := buf[:0]
	for j := 0; j < blockSize && len(r) > 0; j++ {
		shared := r.variable()
		v = append(v[:shared], r.str()...)
		if pass(v) {
			break
		}
		pos += r.variable()
	}
	return pos
}

func (g *DB) prefix(q string) []byte {
	v := []byte(q)
	return g.d[docs][4*g.bound(v, false) : 4*g.bound(v, true)]
}

var nonAlphanumeric = regexp.MustCompile("[^a-z0-9]+")

type postingStream struct {
	id   int
	tail reader
}

func sink(s []postingStream, j int) {
	for {
		k := 2*j + 1
		if k >= len(s) {
			return
		}
		if k+1 < len(s) && s[k+1].id < s[k].id {
			k++
		}
		if s[j].id <= s[k].id {
			return
		}
		s[j], s[k] = s[k], s[j]
		j = k
	}
}

func (g *DB) fuzzy(q string, distance int, emit func(int)) {
	v := strings.TrimSpace(nonAlphanumeric.ReplaceAllString(q, " "))
	if len(v) < 3 {
		return
	}
	streams := make([]postingStream, 0, len(v)-2)
	dir := g.d[grams]
	n := len(dir) / 7
	for i := 0; i <= len(v)-3; i++ {
		gram := v[i : i+3]
		j := sort.Search(n, func(j int) bool { return string(dir[7*j:7*j+3]) >= gram })
		if j == n || string(dir[7*j:7*j+3]) != gram {
			continue
		}
		end := len(g.d[postings])
		if j+1 < n {
			end = int(u32(dir[7*j+10:]))
		}
		r := reader(g.d[postings][u32(dir[7*j+3:]):end])
		if len(r) > 0 {
			first := r.variable()
			streams = append(streams, postingStream{first, r})
		}
	}
	var buf [64]byte
	over := g.d[fuzzyRef]
	// Merge sorted posting lists. Repeated query trigrams count repeatedly.
	for j := len(streams)/2 - 1; j >= 0; j-- {
		sink(streams, j)
	}
	for len(streams) > 0 {
		id := streams[0].id
		c := 0
		for len(streams) > 0 && streams[0].id == id {
			c++
			if len(streams[0].tail) == 0 {
				streams[0] = streams[len(streams)-1]
				streams = streams[:len(streams)-1]
			} else {
				streams[0].id += streams[0].tail.variable()
			}
			sink(streams, 0)
		}
		if c < (len(v)-2)/2 {
			continue
		}
		// The comparison text is the normalized default name. Only documents
		// whose legacy index stored something else carry an explicit text.
		// Candidates arrive in ascending order, so the overrides are walked once.
		for len(over) > 0 && int(u32(over)) < id {
			over = over[8:]
		}
		var t []byte
		if len(over) > 0 && int(u32(over)) == id {
			r := reader(g.d[fuzzyText][u32(over[4:]):])
			t = r.str()
		} else {
			t = normalize(buf[:0], g.d.name(id, 0), len(v)+distance)
		}
		if len(t) > 0 && within(v, t, distance) {
			emit(int(id))
		}
	}
}

// Levenshtein with a band as wide as the requested edit distance (1 or 2).
func within(a string, b []byte, k int) bool {
	if len(a) > len(b)+k || len(b) > len(a)+k {
		return false
	}
	var prev, next [7]int
	for j := range prev {
		prev[j] = k + 1
	}
	for j := 0; j <= k; j++ {
		prev[j+k+1] = j
	}
	for i := 1; i <= len(a); i++ {
		for z := range next {
			next[z] = k + 1
		}
		best := k + 1
		for j := max(0, i-k); j <= min(len(b), i+k); j++ {
			p := j - i + k + 1
			if j == 0 {
				next[p] = i
			} else {
				cost := 0
				if a[i-1] != b[j-1] {
					cost = 1
				}
				next[p] = min(prev[p]+cost, prev[p+1]+1, next[p-1]+1)
			}
			best = min(best, next[p])
		}
		if best > k {
			return false
		}
		prev = next
	}
	return prev[len(b)-len(a)+k+1] <= k
}

type candidate struct {
	idx, rank int
	name      []byte
}

// Search expects a lower-case, trimmed query. Count all distinct matches,
// but materialize only the requested results.
func (g *DB) Search(q, lang string, limit int) (int, iter.Seq[structures.Place]) {
	k := g.langs[lang]
	raw := g.prefix(q)
	var mask []uint64
	smallSet := map[int]bool{}
	// For broad prefixes use one bit per document instead of a large map.
	if len(raw)/4 > 20000 {
		mask = make([]uint64, (g.n+63)/64)
	}
	found := 0
	// Insertion sort keeps the common autocomplete limits bounded.
	bounded := limit > 0 && limit <= 100
	top := make([]candidate, 0, 10)
	less := func(c, o candidate) bool {
		if c.rank != o.rank {
			return c.rank > o.rank
		}
		if cmp := bytes.Compare(c.name, o.name); cmp != 0 {
			return cmp < 0
		}
		return g.id(c.idx) < g.id(o.idx)
	}
	add := func(i, bonus int) {
		if mask != nil {
			word := &mask[i>>6]
			bit := uint64(1) << (i & 63)
			if *word&bit != 0 {
				return
			}
			*word |= bit
		} else {
			if smallSet[i] {
				return
			}
			// Fuzzy streams emit unique IDs. Only prefix hits need to be recorded.
			if bonus > 0 {
				smallSet[i] = true
			}
		}
		found++
		rank := int(u16(g.d[ranks][i*2:])) + bonus
		if bounded && len(top) == limit && rank < top[limit-1].rank {
			return
		}
		c := candidate{i, rank, g.d.name(i, k)}
		if !bounded {
			top = append(top, c)
			return
		}
		pos := sort.Search(len(top), func(j int) bool { return less(c, top[j]) })
		if pos == limit {
			return
		}
		if len(top) < limit {
			top = append(top, c)
		}
		copy(top[pos+1:], top[pos:])
		top[pos] = c
	}
	for len(raw) > 0 {
		add(int(u32(raw)), 500)
		raw = raw[4:]
	}
	if found < 10 && len(q) > 2 {
		d := 1
		if len(q) > 4 {
			d = 2
		}
		g.fuzzy(q, d, func(i int) { add(i, -100) })
	}
	if !bounded {
		sort.Slice(top, func(i, j int) bool { return less(top[i], top[j]) })
		if limit > 0 && limit < len(top) {
			top = top[:limit]
		}
	}
	// Keep only IDs, ranks and mapped slices until the consumer asks for each row.
	return found, func(yield func(structures.Place) bool) {
		for _, c := range top {
			node := g.node(c.idx, k)
			node.Rank = c.rank
			if !yield(node) {
				return
			}
		}
	}
}

// The median of each interval is the node that splits the current axis.
func (g *DB) Reverse(p [2]float32, lang string) structures.Place {
	best := -1
	dist := float32(math.Inf(1))
	var walk func(int, int, int)
	walk = func(a, b, axis int) {
		if a >= b {
			return
		}
		m := (a + b) / 2
		i := int(u32(g.d[kd][4*m:]))
		v := point(g.d[coords][8*i:])
		x, y := p[0]-v[0], p[1]-v[1]
		r := x*x + y*y
		if best < 0 || r < dist {
			best = i
			dist = r
		}
		left, right, lo, hi := a, m, m+1, b
		if p[axis] >= v[axis] {
			left, right, lo, hi = lo, hi, left, right
		}
		walk(left, right, 1-axis)
		delta := p[axis] - v[axis]
		if delta*delta < dist {
			walk(lo, hi, 1-axis)
		}
	}
	walk(0, g.n, 0)
	return g.Node(best, lang)
}
