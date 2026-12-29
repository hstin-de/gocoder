package goc

import (
	"os"
	"slices"
	"testing"
	"time"
)

// Run separately from quality tests to keep CPU contention low. Measure
// sequential warm lookups with full result consumption and no HTTP/cache.
func TestWorldLatency(t *testing.T) {
	path := os.Getenv("TEST_GOC")
	if path == "" || os.Getenv("TEST_LATENCY") == "" {
		t.Skip("set TEST_GOC and TEST_LATENCY")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := Open(f)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	var initials []string
	for c := 'a'; c <= 'z'; c++ {
		initials = append(initials, string(c))
	}
	for _, test := range []struct {
		name    string
		queries []string
	}{
		{"initials", initials},
		{"full", []string{"berlin", "hamburg", "münchen", "wien", "köln", "düsseldorf", "stuttgart", "paris", "london", "new york", "tokio", "são paulo", "zürich"}},
		{"swap", []string{"beriln", "hamubrg", "müncehn", "wein", "könl", "düsesldorf", "stutgtart", "pairs", "lodnon", "new yrok", "tokoi", "são paluo", "züirch"}},
	} {
		var times []time.Duration
		for _, q := range test.queries {
			_, rows := g.Search(q, "de", 10)
			for range rows {
			}
		}
		for i := 0; i < 520; i++ {
			q := test.queries[i%len(test.queries)]
			start := time.Now()
			_, rows := g.Search(q, "de", 10)
			for range rows {
			}
			times = append(times, time.Since(start))
		}
		slices.Sort(times)
		t.Logf("%s n=%d p50=%v p95=%v", test.name, len(times), times[len(times)/2-1], times[len(times)*95/100-1])
	}
}
