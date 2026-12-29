package generate

import (
	"testing"

	"github.com/paulmach/osm"
)

func TestBoundaryTagsCompletePlace(t *testing.T) {
	relation := func(level, name, population, wikidata, role string) *osm.Relation {
		return &osm.Relation{
			Tags: osm.Tags{
				{Key: "boundary", Value: "administrative"}, {Key: "admin_level", Value: level},
				{Key: "name", Value: name}, {Key: "population", Value: population}, {Key: "wikidata", Value: wikidata},
			},
			Members: osm.Members{{Type: osm.TypeNode, Ref: 1, Role: role}},
		}
	}
	boundaries := make(map[int64][]boundaryTags)
	addBoundary(boundaries, relation("6", "Alsfeld", "99999", "Q1", "admin_centre"))
	addBoundary(boundaries, relation("8", "Vogelsberg", "88888", "Q2", "admin_centre"))
	addBoundary(boundaries, relation("8", "Alsfeld", "15500", "Q488314", "admin_centre"))

	tags := map[string]string{"name": "Alsfeld"}
	completeTags(tags, boundaries[1])
	if tags["population"] != "15500" || tags["wikidata"] != "Q488314" {
		t.Fatalf("got %v", tags)
	}

	tags = map[string]string{"name": "Alsfeld", "population": "42", "wikidata": "Q3"}
	completeTags(tags, boundaries[1])
	if tags["population"] != "42" || tags["wikidata"] != "Q3" {
		t.Fatalf("overwrote node tags: %v", tags)
	}
}
