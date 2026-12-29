package generate

import (
	"context"
	"log"
	"os"
	"runtime"
	"slices"
	"strconv"

	"hstin/gocoder/config"
	"hstin/gocoder/internal/search"
	"hstin/gocoder/utils"

	"github.com/paulmach/osm"
	"github.com/paulmach/osm/osmpbf"
)

type boundaryTags struct {
	name       string
	population int64
	wikidata   string
}

// Many mappers keep population and wikidata on the municipal boundary and
// leave the place node bare.
func loadBoundaryTags() map[int64][]boundaryTags {
	f, err := os.Open(config.Planet)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()

	scanner := osmpbf.New(context.Background(), f, runtime.GOMAXPROCS(-1))
	defer scanner.Close()
	scanner.SkipNodes = true
	scanner.SkipWays = true

	boundaries := make(map[int64][]boundaryTags)
	for scanner.Scan() {
		if r, ok := scanner.Object().(*osm.Relation); ok {
			addBoundary(boundaries, r)
		}
	}
	if err := scanner.Err(); err != nil {
		log.Fatal(err)
	}
	// The largest area is the whole municipality rather than its core.
	for _, b := range boundaries {
		slices.SortStableFunc(b, func(a, b boundaryTags) int { return int(b.population - a.population) })
	}
	log.Println("[BOUNDARY] Loaded tags for", len(boundaries), "place nodes")
	return boundaries
}

func addBoundary(boundaries map[int64][]boundaryTags, r *osm.Relation) {
	if r.Tags.Find("boundary") != "administrative" {
		return
	}
	b := boundaryTags{
		name:       search.Normalize(r.Tags.Find("name")),
		population: utils.ParseStringAsNumber(r.Tags.Find("population")),
		wikidata:   r.Tags.Find("wikidata"),
	}
	if b.name == "" || b.population == 0 && b.wikidata == "" {
		return
	}
	level, _ := strconv.Atoi(r.Tags.Find("admin_level"))
	for _, m := range r.Members {
		// A province often shares its name with its capital, so an
		// admin_centre only counts for municipalities and below.
		if m.Type == osm.TypeNode && (m.Role == "label" && level >= 6 || m.Role == "admin_centre" && level >= 7) {
			boundaries[m.Ref] = append(boundaries[m.Ref], b)
		}
	}
}

func completeTags(tags map[string]string, boundaries []boundaryTags) {
	name := search.Normalize(tags["name"])
	for _, b := range boundaries {
		if b.name != name {
			continue
		}
		if tags["population"] == "" && b.population > 0 {
			tags["population"] = strconv.FormatInt(b.population, 10)
		}
		if tags["wikidata"] == "" {
			tags["wikidata"] = b.wikidata
		}
	}
}
