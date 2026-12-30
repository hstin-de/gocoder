// Package goc reads and converts the immutable GOCDB003 geocoder format.
package goc

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"math"
	"os"
	"syscall"
)

const Magic = "GOCDB003"

// MagicV2 marks files without the derived sections. Convert upgrades them.
const MagicV2 = "GOCDB002"

const (
	languages = iota
	osmHigh
	osm
	scores // version 2 stores the static rank here
	nameRef
	names
	regionRef
	regions
	population
	coords
	boxes
	lexRef
	lex
	docs
	grams
	postings
	fuzzyRef
	fuzzyText
	kd
	sectionsV2
)

// Derived sections spare the server from building these tables in memory.
const (
	foldKeys = sectionsV2 + iota
	foldASCII
	foldClean
	textLen
	shortlists
	sections
)

var labels = []string{"languages", "OSM ID directory", "OSM IDs", "scores", "name offsets", "names", "region offsets", "regions", "population", "coordinates", "bounding boxes", "prefix directory", "prefix strings", "prefix IDs", "trigrams", "delta postings", "fuzzy overrides", "fuzzy texts", "KD order", "normalized keys", "ASCII spellings", "clean spellings", "comparison lengths", "shortlists"}

const blockSize = 64

var le = binary.LittleEndian
var u16 = le.Uint16
var u32 = le.Uint32
var u64 = le.Uint64

// Decode errors unwind only while reading an untrusted file. Unexpected
// programming errors are never hidden by the binary decoder.
type invalid string

func decode(fn func()) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if why, ok := v.(invalid); ok {
				err = fmt.Errorf("invalid geocoder database: %s", why)
			} else {
				panic(v)
			}
		}
	}()
	fn()
	return nil
}

func require(ok bool, reason string) {
	if !ok {
		panic(invalid(reason))
	}
}

func small(i int) uint32 {
	require(i >= 0 && i <= math.MaxUint32, "section overflow")
	return uint32(i)
}

func mapFile(f *os.File) ([]byte, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() < 96 || int64(int(st.Size())) != st.Size() {
		return nil, fmt.Errorf("invalid database file size %d", st.Size())
	}
	return syscall.Mmap(int(f.Fd()), 0, int(st.Size()), syscall.PROT_READ, syscall.MAP_PRIVATE)
}

type image [sections][]byte

func (d *image) ref(s int, v int) { d[s] = le.AppendUint32(d[s], small(v)) }

func (d *image) save(f *os.File, n int) error {
	h := make([]byte, 4096)
	copy(h, Magic)
	le.PutUint32(h[8:], small(n))
	le.PutUint32(h[12:], sections)
	off := len(h)
	for s, b := range d {
		pos := h[16+16*s:]
		le.PutUint64(pos, uint64(off))
		le.PutUint32(pos[8:], small(len(b)))
		le.PutUint32(pos[12:], crc32.ChecksumIEEE(b))

		off = (off + len(b) + 4095) &^ 4095
	}
	le.PutUint32(h[4092:], crc32.ChecksumIEEE(h[:4092]))
	if err := f.Truncate(int64(off)); err != nil {
		return err
	}
	for s, b := range d {
		if _, err := f.WriteAt(b, int64(u64(h[16+16*s:]))); err != nil {
			return err
		}
	}
	if _, err := f.WriteAt(h, 0); err != nil {
		return err
	}
	return f.Sync()
}

type reader []byte

func (r *reader) take(n int) []byte {
	require(n >= 0 && n <= len(*r), "truncated record")
	b := (*r)[:n]
	*r = (*r)[n:]
	return b
}

func (r *reader) num() int {
	v := u64(r.take(8))
	require(v <= math.MaxInt, "integer overflow")
	return int(v)
}

func (r *reader) variable() int {
	v, n := binary.Uvarint(*r)
	require(n > 0 && v <= math.MaxInt, "invalid varint")
	r.take(n)
	return int(v)
}
