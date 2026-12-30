package geocoder

import (
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"
)

// Optional comparison against a complete legacy database. Do not run this
// inside a memory-limited server container: both readers are open at once.
// Document numbers are internal and differ between formats. Everything a
// client can see must match.
func visible(result map[string]interface{}) map[string]interface{} {
	for i := range result["results"].([]Node) {
		result["results"].([]Node)[i].DocumentID = 0
	}
	return result
}

func TestWorldParity(t *testing.T) {
	legacy, compact := os.Getenv("TEST_GPKG"), os.Getenv("TEST_GOC")
	if legacy == "" || compact == "" {
		t.Skip("set TEST_GPKG and TEST_GOC to matching databases")
	}
	old, err := NewGeocoder(legacy)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	db, err := NewGeocoder(compact)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if old.nSearch == nil || db.compact == nil {
		t.Fatal("expected legacy and compact formats")
	}
	rng := rand.New(rand.NewSource(42))
	langs := []string{"name", "de", "en", "fr", "es", "it", "nl", "pt", "ru", "zh", "unknown"}
	for j := 0; j < 10000; j++ {
		i := rng.Intn(len(old.nSearch.Nodes))
		lang := langs[j%len(langs)]
		id := old.nSearch.Nodes[i].ID
		a, ok := db.LookupNode(id, lang)
		b := old.GetNode(id, lang)
		a.DocumentID, b.DocumentID = 0, 0
		// Only search results have a comparable rank.
		a.Rank, b.Rank = 0, 0
		if !ok || a != b {
			t.Fatalf("node %d, language %s", id, lang)
		}
		lat, lng := float64(rng.Float32()*180-90), float64(rng.Float32()*360-180)
		want, got := visible(old.Reverse(lat, lng, lang)), visible(db.Reverse(lat, lng, lang))
		want["results"].([]Node)[0].Rank, got["results"].([]Node)[0].Rank = 0, 0
		if !reflect.DeepEqual(want, got) {
			t.Fatalf("reverse %f, %f, language %s", lat, lng, lang)
		}
	}
	for j := 0; j < 450; j++ {
		i := rng.Intn(len(old.nSearch.Nodes))
		q := []rune(old.nSearch.GetNode(int64(i), "name").Name)
		if j%3 == 0 {
			q = q[:min(4, len(q))]
		}
		if j%3 == 1 && len(q) > 4 {
			q[2] = 'x'
		}
		query := string(q)
		if len([]rune(strings.TrimSpace(query))) < 3 {
			query = "Köln"
		}
		limit := []int{1, 10, 20, 10, 10, -1, 10}[j%7]
		lang := langs[j%len(langs)]
		want, _ := old.Search(query, limit, false, lang)
		got, _ := db.Search(query, limit, false, lang)
		if !reflect.DeepEqual(visible(got), visible(want)) {
			t.Fatalf("search %q, limit %d, language %s", query, limit, lang)
		}
	}
}
