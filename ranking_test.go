package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"

	"hstin/gocoder/config"
	"hstin/gocoder/generate"
	"hstin/gocoder/geocoder"
	"hstin/gocoder/structures"
)

// Use the legacy ranks from existing files, including the flat population
// bonus. Make the smaller namesakes win the old name / ID tiebreaker.
func rankingFixture(t *testing.T, suffix string) string {
	t.Helper()
	prev := config.Languages
	config.Languages = []string{"de", "en"}
	defer func() { config.Languages = prev }()
	names, err := structures.NewNames()
	must(t, err)
	region, err := names.Store([]string{"", "", "", "", "", ""})
	must(t, err)
	trie, idx := structures.NewTrie(), structures.NewIndex()
	dm := make(structures.DocumentMap)
	var nodes []structures.Node
	var points []*structures.Point
	add := func(name, de string, pop uint32, rank uint16, aliases ...string) {
		doc := int64(len(nodes))
		id := doc + 1
		en := name
		if len(aliases) > 0 {
			en = aliases[0]
		}
		off, err := names.Store([]string{name, de, en})
		must(t, err)
		point := [2]float32{0, float32(doc) / 10}
		nodes = append(nodes, structures.Node{ID: id, NameOffset: uint64(off), RegionOffset: uint64(region), Population: pop, Rank: rank, Center: point, BoundingBox: [4]float32{0, point[1], 0, point[1]}})
		points = append(points, structures.NewPoint(doc, point))
		dm[id] = int32(doc)
		idx.AddDocument(doc, name)
		for _, key := range append(aliases, name, de) {
			trie.Insert(doc, key)
		}
	}
	add("Berlin", "Berlin", 20000, 1650)
	add("Berlin", "Berlin", 3700000, 1650)
	add("Beirut", "Beirut", 1200000, 2150, "Berytus")
	add("Vientiane", "Vientiane", 800000, 2150, "Wieng")
	add("Wien", "Wien", 1900000, 2150, "Vienna")
	add("München", "München", 1500000, 1650, "Munich", "München Stadt")
	add("Muenchen", "Muenchen", 2000, 1600)
	add("Köln", "Köln", 1069200, 1650, "Cologne")
	add("Kolno", "Kolno", 9900, 1600)
	add("Düsseldorf", "Düsseldorf", 610000, 1650)
	add("New York", "New York", 8800000, 1650)
	add("Bad Tölz", "Bad Tölz", 20000, 1600)
	add("東京", "Tokio", 13500000, 2150, "Tokyo")
	add("Hamb", "Hamb", 0, 1550)
	add("Hamburg", "Hamburg", 1800000, 1650)
	add("Frankfurt am Main", "Frankfurt am Main", 710000, 1650, "Frankfurt")
	add("Frankfurt", "Frankfurt", 61000, 1600)
	add("Paris", "Paris", 2100000, 2150)
	add("Parissau", "Parissau", 500, 1550)
	add("New Delhi", "Neu-Delhi", 249998, 2150, "Delhi City")
	add("Delhi", "Delhi", 55900, 1650)
	add("Sankt Gallen", "Sankt Gallen", 75000, 1600)
	add("Straßburg", "Straßburg", 290000, 1650)
	add("Kolkata", "Kalkutta", 4500000, 1650)
	add("České Budějovice", "Budweis", 93000, 1650)
	add("São Paulo", "São Paulo", 11000000, 1650, "Sao Paulo")
	add("Saoula", "Saoula", 41000, 1600)
	add("Cologne", "Cologne", 7600, 1550)
	add("Toky", "Toky", 0, 1600)
	add("San José", "San José", 342000, 2150)
	add("San Jose", "San Jose", 1013000, 1650)
	add("Düren", "Düren", 88000, 1650)
	add("Durban", "Durban", 3400000, 1650)
	add("Green\u00a0Oak", "Green\u00a0Oak", 5000, 1650)
	add("   Blue  River ", "   Blue  River ", 20000, 1650)
	add("Cafe\u0301 Nord", "Cafe\u0301 Nord", 20000, 1650)
	// A translated namesake with a modest population advantage.
	add("Ružinov", "Rosenheim", 70692, 1650)
	add("Rosenheim", "Rosenheim", 61844, 1650)
	// Exercise the initial shortlist, repeated IDs and a tie at the cutoff.
	for i := 0; i < 600; i++ {
		add(fmt.Sprintf("Bird %03d", i), fmt.Sprintf("Vogel %03d", 599-i), 0, 1550, "Beak")
	}
	path := filepath.Join(t.TempDir(), "ranking"+suffix)
	must(t, generate.SaveSingleDatabase(nodes, names, dm, trie, idx, structures.New(points), path))
	return path
}

func TestRanking(t *testing.T) {
	for _, suffix := range []string{".gpkg", ".goc"} {
		t.Run(suffix, func(t *testing.T) {
			db := openFixture(t, rankingFixture(t, suffix))
			for _, tc := range []struct {
				q  string
				id int64
			}{
				{"Rosenheim", 38}, {"Rosneheim", 38}, {"green oak", 34}, {"green o", 34}, {"blue river", 35}, {"Café Nord", 36}, {"cafe nord", 36},
				{"ber", 2}, {"BERLIN", 2}, {"beriln", 2}, {"belrin", 2}, {"berln", 2},
				{"Wien", 5}, {"vienna", 5}, {"munich", 6}, {"Munchen", 6}, {"Muenchen", 6}, {"Mu\u0308nchen", 6},
				{"koeln", 8}, {"koln", 8}, {"Cologne", 8}, {"Duesseldorf", 10},
				{" new   york ", 11}, {"New York City", 11}, {"Bad-Tölz", 12}, {"Bad Toelz", 12},
				{"東京", 13}, {"tokyo", 13}, {"Tokoi", 13}, {"hamb", 15}, {"frankfurt", 16}, {"pariss", 18},
				{"delhi", 20}, {"St. Gallen", 22}, {"strassburg", 23},
				{"Köl", 8}, {"Kln", 8}, {"cologe", 8}, {"colognee", 8}, {"miunich", 6},
				{"toky", 13}, {"tokyoo", 13}, {"Bad-Toelz", 12}, {"Ceske Budejovice", 25},
				{"sao", 26}, {"sao p", 26}, {"San José", 30}, {"San Jose", 31}, {"Dür", 32},
			} {
				r, _ := db.Search(tc.q, 1, true, "de")
				got := r["results"].([]geocoder.Node)
				if len(got) != 1 || got[0].ID != tc.id {
					t.Errorf("%q: want id %d, got %v", tc.q, tc.id, got)
				}
				cached, hit := db.Search(tc.q, 1, true, "de")
				if !hit || cached["found"] != r["found"] || !slices.Equal(cached["results"].([]geocoder.Node), got) {
					t.Errorf("cache mismatch for %q", tc.q)
				}
			}
			for _, q := range []string{"b", "ber", "muenchen", "beriln", "pariss", "cologe", "sao", "Köl", "san jose"} {
				for _, lang := range []string{"name", "de"} {
					found, rows := db.StreamSearch(q, lang, -1)
					all := slices.Collect(rows)
					ids := map[int64]bool{}
					for _, n := range all {
						ids[n.ID] = true
					}
					if len(ids) != found || len(all) != found {
						t.Fatalf("%q: %d distinct, %d rows, found %d", q, len(ids), len(all), found)
					}
					for _, limit := range []int{1, 10, 100, 101} {
						r, _ := db.Search(q, limit, false, lang)
						if r["found"] != found || !slices.Equal(r["results"].([]geocoder.Node), all[:min(limit, len(all))]) {
							t.Errorf("%q/%s: wrong page at limit %d", q, lang, limit)
						}
					}
				}
			}
		})
	}
}
