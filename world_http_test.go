package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"slices"
	"testing"

	"hstin/gocoder/geocoder"
)

// Exercise the actual HTTP handlers, including the streaming path, without
// a network listener. The expected cities refer to the current world file.
func TestWorldHTTP(t *testing.T) {
	path := os.Getenv("TEST_GOC")
	if path == "" {
		t.Skip("set TEST_GOC to a v2 world database")
	}
	app := newApp(openFixture(t, path))
	type response struct {
		Found   int
		Results []geocoder.Node
	}
	type check struct {
		path, header string
		want         response
	}
	var checks []check
	for _, tc := range []struct{ q, lang, first, country string }{
		{"Beriln", "de", "Berlin", "DE"},
		{"Wien", "de", "Wien", "AT"},
		{"Muenchen", "de", "München", "DE"},
		{"Mu\u0308nchen", "en", "Munich", "DE"},
		{"  São\u00a0  Paulo ", "de", "São Paulo", "BR"},
		{"Green Oak", "name", "Green\u00a0Oak", "US"},
		{"Koeln", "de", "Köln", "DE"},
		{"東京", "de", "Tokio", "JP"},
		{"Rosenheim", "de", "Rosenheim", "DE"},
		{"Neustadt an der Donau", "de", "Neustadt an der Donau", "DE"},
	} {
		base := "/?q=" + url.QueryEscape(tc.q) + "&lang=" + tc.lang
		header, b := request(t, app, base+"&complete=true", 200)
		var all response
		must(t, json.Unmarshal(b, &all))
		if header != "MISS" || all.Found == 0 || all.Found != len(all.Results) || all.Results[0].Name != tc.first || all.Results[0].Country != tc.country {
			t.Fatalf("%s: unexpected full response %s %.450s", base, header, b)
		}
		for _, limit := range []int{1, 10, 100, 101} {
			path := fmt.Sprintf("%s&max=%d", base, limit)
			want := response{all.Found, all.Results[:min(all.Found, limit)]}
			hit := "HIT"
			if limit > 100 {
				hit = "MISS"
			}
			checks = append(checks, check{path + "&cache=false", "MISS", want}, check{path, "MISS", want}, check{path, hit, want})
		}
	}
	verify := func(t *testing.T, c check) {
		t.Helper()
		header, b := request(t, app, c.path, 200)
		var got response
		must(t, json.Unmarshal(b, &got))
		if header != c.header || got.Found != c.want.Found || !slices.Equal(got.Results, c.want.Results) {
			t.Fatalf("%s: expected %s and first %d of %d in order, got %s %.450s", c.path, c.header, len(c.want.Results), c.want.Found, header, b)
		}
	}
	for _, c := range checks {
		verify(t, c)
	}
	for worker := 0; worker < 8; worker++ {
		t.Run(fmt.Sprintf("worker%d", worker), func(t *testing.T) {
			t.Parallel()
			for i := 0; i < 200; i++ {
				// Reuse cached top results while other requests bypass the cache.
				idx := 3 * ((i + worker) % (len(checks) / 3))
				if i%2 == 0 {
					idx += 2
				}
				verify(t, checks[idx])
			}
		})
	}
}
