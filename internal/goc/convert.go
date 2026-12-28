package goc

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"syscall"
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

// Convert publishes a new immutable database without replacing an existing file.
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
	if err := decode(func() { n = d.build(b); d.validate(n) }); err != nil {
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
	d.buildPlaces(raw, stringsData, n, nl)
	d.buildPrefix(b[h[6]:h[8]], n)
	d.buildFuzzy(b[h[8]:h[8]+h[9]], n)
	d.buildKD(b[h[8]+h[9]:], n)
	return n
}

func (d *image) buildPlaces(raw, stringsData []byte, n, nl int) {
	sets := map[string]uint32{}
	ids := make([]uint32, n)
	for i := range ids {
		x := raw[i*64:]
		ids[i] = uint32(i)
		d[osm] = append(d[osm], x[:8]...)
		d[ranks] = append(d[ranks], x[28:30]...)
		d.ref(nameRef, len(d[names]))
		require(u64(x[8:]) < uint64(len(stringsData)) && u64(x[16:]) < uint64(len(stringsData)), "string offset")
		d[names] = putName(d[names], stringsData[u64(x[8:]):], nl)
		region := group(stringsData[u64(x[16:]):], 2*nl)
		off, ok := sets[string(region)]
		if !ok {
			off = small(len(d[regions]))
			sets[string(region)] = off
			d[regions] = append(d[regions], region...)
		}
		d[details] = le.AppendUint32(d[details], off)
		d[details] = append(d[details], x[24:28]...)
		d[details] = append(d[details], x[30:33]...)
		d[coords] = append(d[coords], x[36:44]...)
		box := 0
		if !bytes.Equal(x[36:44], x[44:52]) || !bytes.Equal(x[36:44], x[52:60]) {
			box = len(d[boxes]) + 1
			d[boxes] = append(d[boxes], x[44:60]...)
		}
		d.ref(details, box)
	}
	sort.Slice(ids, func(i, j int) bool { return u64(d[osm][int(ids[i])*8:]) < u64(d[osm][int(ids[j])*8:]) })
	for i, id := range ids {
		if i > 0 {
			require(u64(d[osm][int(id)*8:]) != u64(d[osm][int(ids[i-1])*8:]), "duplicate OSM ID")
		}
		d.ref(sorted, int(id))
	}
}

func (d *image) buildPrefix(data []byte, n int) {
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
				require(doc >= 0 && doc < n, "prefix id")
				d.ref(docs, doc)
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

func (d *image) buildFuzzy(data []byte, n int) {
	idx := reader(data)
	gc := idx.num()
	for j := 0; j < gc; j++ {
		key := idx.take(idx.num())
		require(len(key) == 3, "ngram")
		d[grams] = append(d[grams], key...)
		d.ref(grams, len(d[postings]))
		lastID := 0
		cnt := idx.num()
		for k := 0; k < cnt; k++ {
			id := idx.num()
			require(id < n && id >= lastID, "posting order")
			d[postings] = put(d[postings], id-lastID)
			lastID = id
		}
	}
	require(idx.num() == n, "fuzzy count")
	for j := 0; j < n; j++ {
		require(idx.num() == j, "fuzzy id")
		d.ref(fuzzyRef, len(d[fuzzyText]))
		d[fuzzyText] = append(d[fuzzyText], idx.take(idx.num())...)
	}
	d.ref(fuzzyRef, len(d[fuzzyText]))
	require(len(idx) == 0, "index tail")
}

func (d *image) buildKD(data []byte, n int) {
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
		id := tree.num()
		require(id >= 0 && id < n && bytes.Equal(tree.take(8), d[coords][id*8:id*8+8]) && int(u32(tree.take(4))) == axis, "KD mismatch")
		le.PutUint32(d[kd][mid*4:], small(id))
		place(a, mid, 1-axis)
		place(mid+1, z, 1-axis)
	}
	place(0, n, 0)
	require(len(tree) == 0, "kd tail")
}
