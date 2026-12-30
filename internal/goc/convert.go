package goc

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"syscall"

	"hstin/gocoder/internal/search"
)

func put(b []byte, n int) []byte { return binary.AppendUvarint(b, uint64(n)) }

func text(b, t []byte) []byte { return append(put(b, len(t)), t...) }

func (r *reader) str() []byte { return r.take(r.variable()) }

func group(b []byte, n int) []byte {
	require(len(b) >= 4 && int(u32(b)) == n, "language group size")
	i := 4
	for j := 0; j < n; j++ {
		require(i+2 <= len(b), "region length")
		i += 2 + int(u16(b[i:]))
	}
	require(i <= len(b), "truncated region")
	return b[:i]
}

func putName(out, b []byte, n int) []byte {
	require(len(b) >= 4 && int(u32(b)) == n, "language count")
	r := reader(b[4:])
	base := r.take(int(u16(r.take(2))))
	p := len(out)
	out = le.AppendUint16(out, 0)
	out = text(out, base)
	var mask uint16
	for j := 1; j < n; j++ {
		v := r.take(int(u16(r.take(2))))
		if !bytes.Equal(v, base) {
			mask |= 1 << j
			out = text(out, v)
		}
	}
	le.PutUint16(out[p:], mask)
	return out
}

// Convert reads a version 1 or 2 database and publishes a new immutable
// version 3 file without replacing an existing one.
// The temporary file is on the same filesystem so a reader can never see a partial write.
func Convert(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	b, err := mapFile(in)
	if err != nil {
		return err
	}
	defer syscall.Munmap(b)
	var d image
	var n int
	if err := decode(func() {
		if string(b[:8]) == MagicV2 {
			n = d.parse(b, MagicV2, sectionsV2)
			checkSums(b, d[:sectionsV2])
		} else {
			n = d.build(b)
		}
		var words search.FoldedBuilder
		d.validate(n, &words)
		d.buildScores(n)
		d.derive(n, &words)
	}); err != nil {
		return fmt.Errorf("convert %q: %w", src, err)
	}
	out, err := os.CreateTemp(filepath.Dir(dst), ".gocoder-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	err = d.save(out, n)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Link(out.Name(), dst)
}

func (d *image) build(b []byte) int {
	require(len(b) >= 96, "truncated legacy header")
	var h [11]uint64
	for i := range h {
		h[i] = u64(b[8*i:])
	}
	require(h[0] >= 96 && h[0] <= uint64(len(b)), "invalid language offset")
	for i := 0; i < 8; i += 2 {
		require(h[i+1] <= uint64(len(b))-h[i] && h[i]+h[i+1] == h[i+2], "legacy section bounds")
	}
	require(h[9] <= uint64(len(b))-h[8] && h[10] == uint64(len(b))-h[8]-h[9], "legacy index bounds")
	require(h[1] > 0 && h[1]%64 == 0, "invalid node column")
	n := int(h[1] / 64)
	small(n)
	d[languages] = b[88:h[0]]
	nl := len(readLanguages(d[languages])) + 1
	raw := b[h[0]:h[2]]
	stringsData := b[h[2]:h[4]]
	moved := d.buildPlaces(raw, stringsData, n, nl)
	d.buildPrefix(b[h[6]:h[8]], moved)
	d.buildFuzzy(b[h[8]:h[8]+h[9]], moved)
	d.buildKD(b[h[8]+h[9]:], moved)
	return n
}

// Identical records are stored once and shared by offset.
func (d *image) shared(s int, seen map[string]uint32, rec []byte) int {
	off, ok := seen[string(rec)]
	if !ok {
		off = small(len(d[s]))
		seen[string(rec)] = off
		d[s] = append(d[s], rec...)
	}
	return int(off)
}

// Documents are renumbered in OSM ID order so an ID lookup needs no separate
// index. The result maps each legacy document to its new number.
func (d *image) buildPlaces(raw, stringsData []byte, n, nl int) []uint32 {
	id := func(doc uint32) uint64 { return u64(raw[int(doc)*64:]) }
	order := make([]uint32, n)
	for i := range order {
		order[i] = uint32(i)
	}
	sort.Slice(order, func(i, j int) bool { return id(order[i]) < id(order[j]) })
	moved := make([]uint32, n)
	nameAt, regionAt := map[string]uint32{}, map[string]uint32{}
	var rec []byte
	for i, doc := range order {
		x := raw[int(doc)*64:]
		moved[doc] = uint32(i)
		key := id(doc)
		if i == 0 || key>>32 != id(order[i-1])>>32 {
			d[osmHigh] = le.AppendUint32(d[osmHigh], uint32(key>>32))
			d.ref(osmHigh, i)
		} else {
			require(key != id(order[i-1]), "duplicate OSM ID")
		}
		d[osm] = le.AppendUint32(d[osm], uint32(key))
		d[scores] = append(d[scores], x[28:30]...)
		require(u64(x[8:]) < uint64(len(stringsData)) && u64(x[16:]) < uint64(len(stringsData)), "string offset")
		rec = putName(rec[:0], stringsData[u64(x[8:]):], nl)
		d.ref(nameRef, d.shared(names, nameAt, rec))
		rec = append(rec[:0], x[30:33]...)
		rec = append(rec, group(stringsData[u64(x[16:]):], 2*nl)...)
		d.ref(regionRef, d.shared(regions, regionAt, rec))
		if u32(x[24:]) != 0 {
			d.ref(population, i)
			d[population] = append(d[population], x[24:28]...)
		}
		d[coords] = append(d[coords], x[36:44]...)
		if !bytes.Equal(x[36:44], x[44:52]) || !bytes.Equal(x[36:44], x[52:60]) {
			d.ref(boxes, i)
			d[boxes] = append(d[boxes], x[44:60]...)
		}
	}
	return moved
}

func (d *image) buildPrefix(data []byte, moved []uint32) {
	trie := reader(data)
	words := 0
	var last []byte
	var walk func(string, int)
	walk = func(path string, depth int) {
		require(depth <= 65535, "prefix too deep")
		c := rune(u32(trie.take(4)))
		end := trie.take(1)[0]
		cnt := trie.num()
		if depth != 0 {
			path += string(c)
		}
		require((cnt > 0) == (end == 1), "trie endpoint")
		if cnt > 0 {
			v := []byte(path)
			common := 0
			if words > 0 {
				require(bytes.Compare(last, v) < 0, "word order")
			}
			if words%blockSize == 0 {
				d.ref(lexRef, len(d[lex]))
				d.ref(lexRef, len(d[docs])/4)
			} else {
				for common < len(last) && common < len(v) && v[common] == last[common] {
					common++
				}
			}
			d[lex] = put(d[lex], common)
			d[lex] = text(d[lex], v[common:])
			d[lex] = put(d[lex], cnt)
			for i := 0; i < cnt; i++ {
				doc := trie.num()
				require(doc >= 0 && doc < len(moved), "prefix id")
				d.ref(docs, int(moved[doc]))
			}
			last = v
			words++
		}
		count := trie.num()
		for i := 0; i < count; i++ {
			walk(path, depth+1)
		}
	}
	walk("", 0)
	require(len(trie) == 0, "trie tail")
}

func (d *image) buildFuzzy(data []byte, moved []uint32) {
	n := len(moved)
	idx := reader(data)
	gc := idx.num()
	var list []uint32
	for j := 0; j < gc; j++ {
		key := idx.take(idx.num())
		require(len(key) == 3, "ngram")
		d[grams] = append(d[grams], key...)
		d.ref(grams, len(d[postings]))
		list = list[:0]
		for k := idx.num(); k > 0; k-- {
			id := idx.num()
			require(id < n, "posting id")
			list = append(list, moved[id])
		}
		slices.Sort(list)
		last := uint32(0)
		for _, id := range list {
			d[postings] = put(d[postings], int(id-last))
			last = id
		}
	}
	require(idx.num() == n, "fuzzy count")
	type override struct {
		doc  uint32
		text []byte
	}
	var differing []override
	var buf []byte
	for j := 0; j < n; j++ {
		require(idx.num() == j, "fuzzy id")
		t := idx.take(idx.num())
		buf = normalize(buf[:0], d.name(int(moved[j]), 0), math.MaxInt)
		if !bytes.Equal(t, buf) {
			differing = append(differing, override{moved[j], t})
		}
	}
	slices.SortFunc(differing, func(a, b override) int { return cmp.Compare(a.doc, b.doc) })
	for _, o := range differing {
		d.ref(fuzzyRef, int(o.doc))
		d.ref(fuzzyRef, len(d[fuzzyText]))
		d[fuzzyText] = text(d[fuzzyText], o.text)
	}
	require(len(idx) == 0, "index tail")
}

func (d *image) buildKD(data []byte, moved []uint32) {
	n := len(moved)
	tree := reader(data)
	d[kd] = make([]byte, n*4)
	var place func(int, int, int)
	place = func(a, z, axis int) {
		present := tree.take(1)[0]
		require(present <= 1 && (present == 1) == (z > a), "kd shape")
		if z == a {
			return
		}
		mid := (a + z) / 2
		legacy := tree.num()
		require(legacy < n, "KD document")
		id := int(moved[legacy])
		require(bytes.Equal(tree.take(8), d[coords][id*8:id*8+8]) && int(u32(tree.take(4))) == axis, "KD mismatch")
		le.PutUint32(d[kd][mid*4:], small(id))
		place(a, mid, 1-axis)
		place(mid+1, z, 1-axis)
	}
	place(0, n, 0)
	require(len(tree) == 0, "kd tail")
}
