package goc

import (
	"errors"
	"fmt"
	"hash/crc32"
	"os"
	"syscall"

	"golang.org/x/sys/unix"

	"hstin/gocoder/internal/search"
)

// DB owns a read-only mapping. Queries may run concurrently until Close.
// It keeps no copy of any data, so the kernel loads only what queries read.
type DB struct {
	b      []byte
	fd     int
	d      image
	n      int
	langs  map[string]int
	folded search.Folded
}

// Open checks the header and the size of every section, but does not read
// their contents. Use Verify once after creating or downloading a file.
// The caller retains ownership of f.
func Open(f *os.File) (*DB, error) {
	b, err := mapFile(f)
	if err != nil {
		return nil, err
	}
	g := &DB{b: b}
	if err = decode(g.load); err == nil {
		g.fd, err = syscall.Dup(int(f.Fd()))
	}
	if err != nil {
		syscall.Munmap(b)
		return nil, fmt.Errorf("%s: %w", f.Name(), err)
	}
	return g, nil
}

func (g *DB) Close() error {
	if g.b == nil {
		return nil
	}
	err := errors.Join(syscall.Munmap(g.b), syscall.Close(g.fd))
	*g = DB{}
	return err
}

// Unload drops the pages nobody has read since the previous call. The kernel
// only evicts pages that no process has mapped, so evict first and unmap
// afterwards. A page still in use is mapped again on its next read and
// survives the next call. Safe while queries run.
func (g *DB) Unload() error {
	if err := unix.Fadvise(g.fd, 0, 0, unix.FADV_DONTNEED); err != nil {
		return err
	}
	return unix.Madvise(g.b, unix.MADV_DONTNEED)
}

func (g *DB) load() {
	g.n = g.d.parse(g.b, Magic, sections)
	require(len(g.d[textLen]) == g.n && len(g.d[shortlists]) >= shortKeys*shortEntry, "derived column length")
	g.langs = readLanguages(g.d[languages])
	g.folded = search.Folded{Keys: g.d[foldKeys], ASCII: g.d[foldASCII], Clean: g.d[foldClean]}
}

// Locate the sections and check all lengths. This only reads the header.
func (d *image) parse(b []byte, magic string, count int) int {
	require(len(b) >= 4096 && string(b[:8]) == magic && int(u32(b[12:])) == count && u32(b[4092:]) == crc32.ChecksumIEEE(b[:4092]), "invalid "+magic+" header")
	n := int(u32(b[8:]))
	require(n > 0, "empty database")
	end := 4096
	for s := 0; s < count; s++ {
		p := b[16+s*16:]
		a, size := int(u64(p)), int(u32(p[8:]))
		require(a == end && size <= len(b)-a, "section bounds")
		end = (a + size + 4095) &^ 4095
		d[s] = b[a : a+size]
	}
	require(end == len(b), "file length")
	for s, w := range map[int]int{osm: 4, scores: 2, nameRef: 4, regionRef: 4, coords: 8, kd: 4} {
		require(len(d[s]) == w*n, "column length: "+labels[s])
	}
	return n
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
