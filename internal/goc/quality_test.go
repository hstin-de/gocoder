package goc

import (
	"encoding/csv"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"unicode"
)

// TestWorldQuality runs a reproducible diagnostic. Its inputs come only
// from the stored names and population columns, independently of rank.
// A homonym or a shared prefix may have multiple reasonable answers.
func TestWorldQuality(t *testing.T) {
	path := os.Getenv("QUALITY_CSV")
	if path == "" || os.Getenv("TEST_GOC") == "" {
		t.Skip("set TEST_GOC and a new QUALITY_CSV path")
	}
	file, err := os.Open(os.Getenv("TEST_GOC"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	g, err := Open(file)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()

	const sampleSize = 2000
	bands := []string{"unknown", "1-999", "1000-9999", "10000-99999", "100000-999999", "1000000-40000000", "DACH"}
	samples := make([][]int, len(bands))
	totals := make([]int, len(bands))
	rng := rand.New(rand.NewSource(20261229))
	// Reservoir sampling avoids a permutation of the whole database.
	pop := g.d[population]
	for i := 0; i < g.n; i++ {
		var p uint32
		if len(pop) > 0 && int(u32(pop)) == i {
			p = u32(pop[4:])
			pop = pop[8:]
		}
		band := 0
		switch {
		case p > 40_000_000:
			continue
		case p >= 1_000_000:
			band = 5
		case p >= 100_000:
			band = 4
		case p >= 10_000:
			band = 3
		case p >= 1000:
			band = 2
		case p > 0:
			band = 1
		}
		totals[band]++
		if len(samples[band]) < sampleSize {
			samples[band] = append(samples[band], i)
		} else if j := rng.Intn(totals[band]); j < sampleSize {
			samples[band][j] = i
		}
		if p >= 10_000 {
			switch g.Node(i, "de").Country {
			case "DE", "AT", "CH":
				samples[6] = append(samples[6], i)
			}
		}
	}
	type testCase struct {
		band, kind, query, lang string
		doc                     int
	}
	var cases []testCase
	for b, docs := range samples {
		for _, doc := range docs {
			push := func(kind, q, lang string) {
				q = strings.ToLower(strings.TrimSpace(q))
				if q != "" {
					cases = append(cases, testCase{bands[b], kind, q, lang, doc})
				}
			}
			for _, lang := range []string{"name", "de", "en", "fr", "es", "it", "nl", "pt", "ru", "zh"} {
				push("full", string(g.d.name(doc, g.langs[lang])), lang)
			}
			q := strings.ToLower(strings.TrimSpace(string(g.d.name(doc, g.langs["de"]))))
			r := []rune(q)
			for _, length := range []int{3, 4, 6} {
				if len(r) > length && !unicode.IsSpace(r[length-1]) {
					push(fmt.Sprintf("prefix%d", length), string(r[:length]), "de")
				}
			}
			if len(r) < 5 {
				continue
			}
			j := len(r) / 2
			if !unicode.IsLetter(r[j]) {
				continue
			}
			left, right := string(r[:j]), string(r[j+1:])
			push("delete", left+right, "de")
			push("repeat", left+string(r[j])+string(r[j:]), "de")
			if r[j] != 'x' && r[j] >= 'a' && r[j] <= 'z' {
				push("replace", left+"x"+right, "de")
			}
			if unicode.IsLetter(r[j-1]) && r[j] != r[j-1] {
				r[j-1], r[j] = r[j], r[j-1]
				push("swap", string(r), "de")
			}
		}
	}
	t.Logf("Population groups %v, samples %v, %d queries", bands, func() []int {
		var counts []int
		for _, s := range samples {
			counts = append(counts, len(s))
		}
		return counts
	}(), len(cases))
	if len(cases) == 0 {
		t.Fatal("empty diagnostic")
	}
	// Preserve case order regardless of goroutine scheduling.
	results := make([][]string, len(cases))
	var wg sync.WaitGroup
	const workers = 6
	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := worker; i < len(cases); i += workers {
				c := cases[i]
				want := g.Node(c.doc, c.lang)
				count, rows := g.Search(c.query, c.lang, 10)
				position, returned := 0, 0
				var bestID int64
				var bestName, bestCountry string
				var seen [10]int64
				for p := range rows {
					if returned == 0 {
						bestID, bestName, bestCountry = p.ID, p.Name, p.Country
					}
					if returned >= len(seen) {
						t.Errorf("limit exceeded for %q", c.query)
						return
					}
					for _, id := range seen[:returned] {
						if id == p.ID {
							t.Errorf("duplicate %d for %q", id, c.query)
							return
						}
					}
					seen[returned] = p.ID
					returned++
					if p.ID == want.ID {
						position = returned
					}
				}
				if returned != min(count, 10) {
					t.Errorf("%q: returned %d for count %d", c.query, returned, count)
					return
				}
				results[i] = []string{c.band, c.kind, c.lang, c.query, strconv.FormatInt(want.ID, 10), want.Name, want.Country, strconv.Itoa(position), strconv.Itoa(count), strconv.FormatInt(bestID, 10), bestName, bestCountry}
			}
		}()
	}
	wg.Wait()
	if t.Failed() {
		return
	}
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	w := csv.NewWriter(out)
	if err := w.Write([]string{"band", "kind", "lang", "query", "id", "name", "country", "position", "found", "top_id", "top_name", "top_country"}); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteAll(results); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}
