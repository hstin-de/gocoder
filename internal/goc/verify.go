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

// Verify reads the whole file. It checks every checksum and reference, then
// rebuilds the derived sections and compares them.
func Verify(f *os.File) error {
	b, err := mapFile(f)
	if err != nil {
		return err
	}
	defer syscall.Munmap(b)
	err = decode(func() {
		var d image
		n := d.parse(b, Magic, sections)
		checkSums(b, d[:])
		var words search.FoldedBuilder
		d.validate(n, &words)
		want := d
		want.derive(n, &words)
		for s := sectionsV2; s < sections; s++ {
			require(bytes.Equal(d[s], want[s]), labels[s])
		}
	})
	if err != nil {
		return fmt.Errorf("%s: %w", f.Name(), err)
	}
	return nil
}

func checkSums(b []byte, d [][]byte) {
	for s := range d {
		require(crc32.ChecksumIEEE(d[s]) == u32(b[28+16*s:]), labels[s]+" checksum")
	}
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
// inside variable-length records. The dictionary keys are passed to words.
func (d *image) validate(n int, words *search.FoldedBuilder) {
	for _, b := range d {
		small(len(b))
	}
	nl := len(readLanguages(d[languages])) + 1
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
	d.validatePrefix(n, words)
	d.validateFuzzy(n)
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

func (d *image) validatePrefix(n int, words *search.FoldedBuilder) {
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
		words.Add(string(last), search.Matches{Count: count, ID: func(i int) int { return int(u32(raw[i*4:])) }})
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
