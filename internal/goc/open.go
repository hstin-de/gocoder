package goc

import (
	"bytes"
	"fmt"
	"hash/crc32"
	"math/bits"
	"os"
	"syscall"
)

// DB owns a read-only mapping. Queries may run concurrently until Close.
type DB struct {
	b     []byte
	d     image
	n     int
	langs map[string]int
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
	g.langs = g.d.validate(g.n)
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

// Validate every offset and ID used by the hot path, including references
// inside variable-length records. Do not retain decoded records on the heap.
func (d *image) validate(n int) map[string]int {
	require(n > 0, "empty database")
	for _, b := range d {
		small(len(b))
	}
	for s, w := range map[int]int{osm: 8, sorted: 4, ranks: 2, nameRef: 4, coords: 8, details: 15, kd: 4} {
		require(len(d[s]) == w*n, "column length: "+labels[s])
	}
	langs := readLanguages(d[languages])
	nr := reader(d[names])
	rr := reader(d[regions])
	regionStarts := map[uint32]bool{}
	for len(rr) > 0 {
		regionStarts[uint32(len(d[regions])-len(rr))] = true
		rr.take(len(group(rr, 2*(len(langs)+1))))
	}
	var last uint64
	for i := 0; i < n; i++ {
		id := int(u32(d[sorted][4*i:]))
		require(id < n && int(u32(d[kd][4*i:])) < n, "node index")
		key := u64(d[osm][8*id:])
		require(i == 0 || key > last, "OSM ID order")
		last = key
		m := d[details][15*i:]
		require(regionStarts[u32(m)], "region offset")
		box := int(u32(m[11:]))
		require(box == 0 || ((box-1)%16 == 0 && box-1+16 <= len(d[boxes])), "bounding box offset")
		require(int(u32(d[nameRef][4*i:])) == len(d[names])-len(nr), "name offset")
		mask := u16(nr.take(2))
		require(mask&1 == 0 && mask>>(len(langs)+1) == 0, "language mask")
		for j := 0; j <= bits.OnesCount16(mask); j++ {
			nr.str()
		}
	}
	require(len(nr) == 0, "extra name data")
	d.validatePrefix(n)
	d.validateFuzzy(n)
	return langs
}

func (d *image) validatePrefix(n int) {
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
		for k := 0; k < count; k++ {
			require(int(u32(ids.take(4))) < n, "prefix document")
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
	require(len(d[fuzzyRef]) == 4*(n+1), "fuzzy directory")
	prev = 0
	for i := 0; i <= n; i++ {
		end := int(u32(d[fuzzyRef][i*4:]))
		require(end >= prev && end <= len(d[fuzzyText]) && (i != 0 || end == 0), "fuzzy offset")
		prev = end
	}
	require(prev == len(d[fuzzyText]), "extra fuzzy data")
}
