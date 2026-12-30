package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v2"
	"hstin/gocoder/config"
	"hstin/gocoder/generate"
	"hstin/gocoder/geocoder"
	"hstin/gocoder/internal/goc"
	"hstin/gocoder/structures"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Exercise the production serializer, including aliases and language-dependent ties.
func fixture(t *testing.T, suffix string) string {
	t.Helper()
	prev := config.Languages
	config.Languages = []string{"de", "en"}
	defer func() { config.Languages = prev }()
	path := filepath.Join(t.TempDir(), "test"+suffix)
	names, err := structures.NewNames()
	must(t, err)
	trie, idx := structures.NewTrie(), structures.NewIndex()
	dm := make(structures.DocumentMap)
	var nodes []structures.Node
	var points []*structures.Point
	for i := 0; i < 150; i++ {
		id := int64(10000000000 + 150 - i)
		original := fmt.Sprintf("Town %03d", i)
		german := fmt.Sprintf("Ort %03d", 149-i)
		if i == 0 {
			original = "Berlin"
			german = "Berlin"
		}
		if i == 1 {
			original = "東京"
			german = "Tokio"
		}
		no, e := names.Store([]string{original, german, original})
		must(t, e)
		ro, e := names.Store([]string{"State", "Region", "Bundesland", "Kreis", "State", "Region"})
		must(t, e)
		p := [2]float32{0, float32(i)}
		box := [4]float32{0, p[1], 0, p[1]}
		if i == 0 {
			box = [4]float32{-1, -2, 1, 2}
		}
		nodes = append(nodes, structures.Node{ID: id, NameOffset: uint64(no), RegionOffset: uint64(ro), Population: uint32(i), Country: 1, Rank: 1200, Center: p, BoundingBox: box})
		points = append(points, structures.NewPoint(int64(i), p))
		dm[id] = int32(i)
		trie.Insert(int64(i), original)
		if i == 3 {
			// The legacy index keeps the first text of a document.
			idx.AddDocument(int64(i), "Other Text")
		}
		idx.AddDocument(int64(i), original)
		if i == 2 {
			trie.Insert(int64(i), "Town Alias")
		}
	}
	must(t, generate.SaveSingleDatabase(nodes, names, dm, trie, idx, structures.New(points), path))
	return path
}

func openFixture(t *testing.T, path string) *geocoder.Geocoder {
	t.Helper()
	db, e := geocoder.NewGeocoder(path)
	must(t, e)
	t.Cleanup(func() { must(t, db.Close()) })
	return db
}

// A renamed database must still select the reader for its on-disk format.
func TestDatabaseVersionDetection(t *testing.T) {
	for _, tc := range []struct {
		version, output, renamed string
	}{
		{"v1", ".gpkg", "renamed.goc"},
		{"v3", ".goc", "renamed.gpkg"},
	} {
		t.Run(tc.version, func(t *testing.T) {
			path := fixture(t, tc.output)
			data, err := os.ReadFile(path)
			must(t, err)
			if tc.version == "v1" {
				// v1 starts with the node offset after the header and language table.
				const offset = 88 + 8 + (8 + len("de")) + (8 + len("en"))
				if binary.LittleEndian.Uint64(data) != uint64(offset) {
					t.Fatal("expected v1 header")
				}
			} else if !bytes.HasPrefix(data, []byte("GOCDB003")) {
				t.Fatal("expected v3 header")
			}
			renamed := filepath.Join(filepath.Dir(path), tc.renamed)
			must(t, os.Rename(path, renamed))
			db := openFixture(t, renamed)
			if node, ok := db.LookupNode(10000000150, "de"); !ok || node.Name != "Berlin" {
				t.Fatal("failed to read renamed database")
			}
		})
	}
}

// Document numbers are internal and differ between formats. Everything a
// client can see must match. Only search results have a comparable rank.
func visible(result map[string]interface{}) map[string]interface{} {
	for i := range result["results"].([]geocoder.Node) {
		result["results"].([]geocoder.Node)[i].DocumentID = 0
	}
	return result
}

func TestFormatParity(t *testing.T) {
	legacy := fixture(t, ".gpkg")
	converted := filepath.Join(t.TempDir(), "converted.bin")
	must(t, goc.Convert(legacy, converted))
	if e := goc.Convert(legacy, converted); !os.IsExist(e) {
		t.Fatalf("expected no overwrite, got %v", e)
	}
	old := openFixture(t, legacy)
	for _, path := range []string{converted, fixture(t, ".goc")} {
		db := openFixture(t, path)
		for _, q := range []string{"Berlin", "Berln", "BELRIN", "東京", "Town", "town 0", "other txt", "Othr Text", "  TOWN 1 ", "missing", ""} {
			for _, lang := range []string{"name", "de", "en", "unsupported"} {
				for _, limit := range []int{-1, 0, 1, 10, 20, 100, 101, 500} {
					want, _ := old.Search(q, limit, false, lang)
					got, _ := db.Search(q, limit, false, lang)
					if !reflect.DeepEqual(visible(got), visible(want)) {
						t.Fatalf("query %q, lang %s, limit %d: different results", q, lang, limit)
					}
				}
			}
		}
		for i := 0; i < 150; i++ {
			got, want := visible(db.Reverse(0, float64(i), "de")), visible(old.Reverse(0, float64(i), "de"))
			got["results"].([]geocoder.Node)[0].Rank, want["results"].([]geocoder.Node)[0].Rank = 0, 0
			if !reflect.DeepEqual(got, want) {
				t.Fatal("reverse", i)
			}
			id := int64(10000000000 + 150 - i)
			a, b := db.GetNode(id, "en"), old.GetNode(id, "en")
			a.DocumentID, b.DocumentID = 0, 0
			// Only search results have a comparable rank.
			a.Rank, b.Rank = 0, 0
			if a != b {
				t.Fatal("lookup", i)
			}
		}
		if _, ok := db.LookupNode(-1, "en"); ok {
			t.Fatal("missing node found")
		}
	}
}

func request(t *testing.T, app *fiber.App, path string, status int) (string, []byte) {
	t.Helper()
	r, e := app.Test(httptest.NewRequest("GET", path, nil), -1)
	must(t, e)
	defer r.Body.Close()
	b, e := io.ReadAll(r.Body)
	must(t, e)
	if r.StatusCode != status || !json.Valid(b) {
		t.Fatalf("%s: %d %q", path, r.StatusCode, b)
	}
	return r.Header.Get("X-Geocache"), b
}

func TestHTTP(t *testing.T) {
	for _, suffix := range []string{".gpkg", ".goc"} {
		db := openFixture(t, fixture(t, suffix))
		app := newApp(db)
		var last []byte
		for _, tc := range []struct {
			path, header, first string
			count               int
		}{
			{"/?q=town&lang=de&cache=false", "MISS", "Ort 000", 10},
			{"/?q=town&lang=de", "MISS", "Ort 000", 10},
			{"/?q=town&lang=de", "HIT", "Ort 000", 10},
			{"/?q=town&lang=en", "MISS", "Town 002", 10},
			{"/?q=town&lang=en&max=3", "MISS", "Town 002", 3},
			{"/?q=town&lang=en&complete=true", "MISS", "Town 002", 148},
		} {
			h, b := request(t, app, tc.path, 200)
			var got struct {
				Results []geocoder.Node
				Found   int
			}
			must(t, json.Unmarshal(b, &got))
			if h != tc.header || got.Found != 148 || len(got.Results) != tc.count || got.Results[0].Name != tc.first {
				t.Fatalf("%s: %s %s", tc.path, h, b)
			}
			if h == "HIT" && !bytes.Equal(last, b) {
				t.Fatal("cache mismatch")
			}
			last = b
		}
		request(t, app, "/node/10000000150?lang=de", 200)
		request(t, app, "/node/123", 404)
		request(t, app, "/node/bad", 400)
		request(t, app, "/reverse?lat=0&lng=0", 200)
		request(t, app, "/reverse?lat=NaN&lng=0", 400)
		request(t, app, "/reverse?lat=0&lng=181", 400)
		request(t, app, "/reverse?lat=2", 400)
	}
}

// Version 2 has the same first 19 sections and no derived ones.
func TestUpgradeV2(t *testing.T) {
	b, err := os.ReadFile(fixture(t, ".goc"))
	must(t, err)
	le := binary.LittleEndian
	b = b[:le.Uint64(b[16+16*19:])]
	copy(b, goc.MagicV2)
	le.PutUint32(b[12:], 19)
	clear(b[16+16*19 : 4092])
	le.PutUint32(b[4092:], crc32.ChecksumIEEE(b[:4092]))
	old, upgraded := filepath.Join(t.TempDir(), "v2.goc"), filepath.Join(t.TempDir(), "v3.goc")
	must(t, os.WriteFile(old, b, 0600))
	if db, e := geocoder.NewGeocoder(old); e == nil {
		db.Close()
		t.Fatal("served a version 2 file")
	}
	must(t, goc.Convert(old, upgraded))
	f, err := os.Open(upgraded)
	must(t, err)
	defer f.Close()
	must(t, goc.Verify(f))
	if r, _ := openFixture(t, upgraded).Search("東京", 10, false, "de"); r["found"] == 0 || r["results"].([]geocoder.Node)[0].Name != "Tokio" {
		t.Fatal("wrong result after upgrade")
	}
}

func TestInvalidFiles(t *testing.T) {
	path := fixture(t, ".goc")
	raw, err := os.ReadFile(path)
	must(t, err)
	le := binary.LittleEndian
	for _, tc := range []string{"truncated", "checksum", "version", "offset", "badID"} {
		t.Run(tc, func(t *testing.T) {
			b := bytes.Clone(raw)
			switch tc {
			case "truncated":
				b = b[:len(b)-1]
			case "checksum":
				b[4096] ^= 1
			case "version":
				b[7] = '7'
			case "offset":
				le.PutUint64(b[16:], 1<<63)
			case "badID":
				// Section 18 holds document references for the KD order.
				col := b[16+16*18:]
				off, size := le.Uint64(col), uint64(le.Uint32(col[8:]))
				le.PutUint32(b[off:], 99999)
				le.PutUint32(col[12:], crc32.ChecksumIEEE(b[off:off+size]))
			}
			le.PutUint32(b[4092:], crc32.ChecksumIEEE(b[:4092]))
			file := filepath.Join(t.TempDir(), "invalid.goc")
			must(t, os.WriteFile(file, b, 0600))
			// Opening only reads the header. Damaged contents need Verify.
			if db, e := geocoder.NewGeocoder(file); e == nil {
				db.Close()
				if tc != "checksum" && tc != "badID" {
					t.Fatal("opened corrupt file")
				}
			}
			f, err := os.Open(file)
			must(t, err)
			defer f.Close()
			if goc.Verify(f) == nil {
				t.Fatal("verified corrupt file")
			}
			if e := goc.Convert(file, file+".new"); e == nil {
				t.Fatal("accepted invalid legacy input")
			}
		})
	}
}

func TestConcurrentSearch(t *testing.T) {
	db := openFixture(t, fixture(t, ".goc"))
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			if err := db.Unload(); err != nil {
				t.Error(err)
			}
		}
	}()
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				r, _ := db.Search("town", 10, j%2 == 0, "de")
				if r["found"] != 148 || r["results"].([]geocoder.Node)[0].Name != "Ort 000" {
					t.Error("wrong result")
					return
				}
			}
		}()
	}
	wg.Wait()
}
