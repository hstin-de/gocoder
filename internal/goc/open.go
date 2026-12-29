package goc

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"math/bits"
	"os"
	"syscall"

	"hstin/gocoder/internal/search"
)

// DB owns a read-only mapping. Queries may run concurrently until Close.
type DB struct {
	b        []byte
	d        image
	n        int
	langs    map[string]int
	baseRank []uint16
	initials [26]initial
	folded   search.Folded
}

// Open verifies the file before serving requests. The sequential CRC scan
// also preloads the mapping. The caller retains ownership of f.
func Open(f *os.File) (*DB, error) {
	b, err := mapFile(f)
	if err != nil {
		return nil, err
	}
	g := &DB{b: b}
	if err = decode(g.load); err != nil {
		syscall.Munmap(b)
		return nil, fmt.Errorf("%s: %w", f.Name(), err)
	}
	return g, nil
}

func (g *DB) Close() error {
	if g.b == nil {
		return nil
	}
	err := syscall.Munmap(g.b)
	*g = DB{}
	return err
}

func (g *DB) load() {
	b := g.b
	require(len(b) >= 4096 && string(b[:8]) == Magic && u32(b[12:]) == sections && u32(b[4092:]) == crc32.ChecksumIEEE(b[:4092]), "invalid GOCDB002 header")
	g.n = int(u32(b[8:]))
	end := 4096
	for s := range g.d {
		p := b[16+s*16:]
		a, size := int(u64(p)), int(u32(p[8:]))
		require(a == end && size <= len(b)-a, "section bounds")
		end = (a + size + 4095) &^ 4095
		g.d[s] = b[a : a+size]
		require(crc32.ChecksumIEEE(g.d[s]) == u32(p[12:]), labels[s]+" checksum")
	}
	require(end == len(b), "file length")
	g.langs = g.d.validate(g.n, &g.folded)
	g.folded.Sort()
	// One dense score per place avoids a binary search in the sparse
	// population column for every autocomplete hit.
	g.baseRank = make([]uint16, g.n)
	pops := g.d[population]
	for i := range g.baseRank {
		var pop uint32
		if len(pops) > 0 && int(u32(pops)) == i {
			pop = u32(pops[4:])
			pops = pops[8:]
		}
		g.baseRank[i] = uint16(search.Base(int(u16(g.d[ranks][i*2:])), pop))
	}
	g.indexInitials()
}

func readLanguages(data []byte) map[string]int {
	r := reader(data)
	n := r.num()
	require(n < 16, "at most 15 additional languages supported")
	langs := make(map[string]int, n)
	for i := 1; i <= n; i++ {
		lang := string(r.take(r.num()))
		require(lang != "" && langs[lang] == 0, "empty or duplicate language")
		langs[lang] = i
	}
	require(len(r) == 0, "extra language data")
	return langs
}

// One bit per section byte marks where a record begins. Shared records are
// referenced by many documents, so a map of offsets would cost far more.
func starts(b []byte, record func(*reader)) []uint64 {
	marks := make([]uint64, len(b)/64+1)
	r := reader(b)
	for len(r) > 0 {
		at := len(b) - len(r)
		marks[at>>6] |= 1 << (at & 63)
		record(&r)
	}
	return marks
}

func marked(marks []uint64, at uint32) bool {
	return int(at>>6) < len(marks) && marks[at>>6]>>(at&63)&1 != 0
}

// Validate every offset and ID used by the hot path, including references
// inside variable-length records. Do not retain decoded records on the heap.
func (d *image) validate(n int, folded *search.Folded) map[string]int {
	require(n > 0, "empty database")
	for _, b := range d {
		small(len(b))
	}
	for s, w := range map[int]int{osm: 4, ranks: 2, nameRef: 4, regionRef: 4, coords: 8, kd: 4} {
		require(len(d[s]) == w*n, "column length: "+labels[s])
	}
	langs := readLanguages(d[languages])
	nl := len(langs) + 1
	nameStarts := starts(d[names], func(r *reader) {
		mask := u16(r.take(2))
		require(mask&1 == 0 && mask>>nl == 0, "language mask")
		for j := 0; j <= bits.OnesCount16(mask); j++ {
			r.str()
		}
	})
	regionStarts := starts(d[regions], func(r *reader) {
		r.take(3)
		r.take(len(group(*r, 2*nl)))
	})
	for i := 0; i < n; i++ {
		require(int(u32(d[kd][4*i:])) < n, "node index")
		require(marked(nameStarts, u32(d[nameRef][4*i:])), "name offset")
		require(marked(regionStarts, u32(d[regionRef][4*i:])), "region offset")
	}
	d.validateIDs(n)
	d.validateSparse(population, 8, n)
	d.validateSparse(boxes, 20, n)
	d.validatePrefix(n, folded)
	d.validateFuzzy(n)
	return langs
}

// Documents are sorted by OSM ID. The directory lists each distinct upper
// half with its first document, the column holds the lower halves.
func (d *image) validateIDs(n int) {
	h := d[osmHigh]
	require(len(h) > 0 && len(h)%8 == 0 && u32(h[4:]) == 0, "OSM ID directory")
	for j := 8; j < len(h); j += 8 {
		require(u32(h[j:]) > u32(h[j-8:]) && u32(h[j+4:]) > u32(h[j-4:]) && int(u32(h[j+4:])) < n, "OSM ID directory order")
	}
	next := 8
	for i := 1; i < n; i++ {
		if next < len(h) && int(u32(h[next+4:])) == i {
			next += 8
			continue
		}
		require(u32(d[osm][4*i:]) > u32(d[osm][4*i-4:]), "OSM ID order")
	}
}

func (d *image) validateSparse(s, width, n int) {
	b := d[s]
	require(len(b)%width == 0, "column length: "+labels[s])
	for j := 0; j < len(b); j += width {
		require(int(u32(b[j:])) < n && (j == 0 || u32(b[j:]) > u32(b[j-width:])), "document order: "+labels[s])
	}
}

func (d *image) validatePrefix(n int, folded *search.Folded) {
	dir := reader(d[lexRef])
	keys := reader(d[lex])
	ids := reader(d[docs])
	var last, current []byte
	for j := 0; len(keys) > 0; j++ {
		start := len(d[lex]) - len(keys)
		shared := keys.variable()
		if j%blockSize == 0 {
			p := dir.take(8)
			require(shared == 0 && int(u32(p)) == start && int(u32(p[4:]))*4 == len(d[docs])-len(ids), "prefix directory")
		}
		require(shared <= len(last), "prefix length")
		current = append(current[:0], last[:shared]...)
		current = append(current, keys.str()...)
		require(j == 0 || bytes.Compare(current, last) > 0, "prefix order")
		last, current = current, last
		count := keys.variable()
		require(count > 0 && count <= len(ids)/4, "prefix count")
		raw := ids.take(count * 4)
		for k := 0; k < len(raw); k += 4 {
			require(int(u32(raw[k:])) < n, "prefix document")
		}
		if folded != nil {
			folded.Add(string(last), search.Matches{Count: count, ID: func(i int) int { return int(u32(raw[i*4:])) }})
		}
	}
	require(len(dir) == 0 && len(ids) == 0, "extra prefix data")
}

func (d *image) validateFuzzy(n int) {
	dir := d[grams]
	require(len(dir)%7 == 0, "trigram directory")
	prev := 0
	for i := 0; i <= len(dir); i += 7 {
		end := len(d[postings])
		if i < len(dir) {
			end = int(u32(dir[i+3:]))
			require(i == 0 || bytes.Compare(dir[i-7:i-4], dir[i:i+3]) < 0, "trigram order")
		}
		require(prev <= end && end <= len(d[postings]) && (i != 0 || end == 0), "posting offsets")
		r := reader(d[postings][prev:end])
		id := 0
		for len(r) > 0 {
			delta := r.variable()
			require(delta < n-id, "posting ID")
			id += delta
		}
		prev = end
	}
	d.validateSparse(fuzzyRef, 8, n)
	r := reader(d[fuzzyText])
	for j := 0; j < len(d[fuzzyRef]); j += 8 {
		require(int(u32(d[fuzzyRef][j+4:])) == len(d[fuzzyText])-len(r), "fuzzy offset")
		r.str()
	}
	require(len(r) == 0, "extra fuzzy data")
}
