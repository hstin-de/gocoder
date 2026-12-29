package generate

import (
	"testing"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geojson"

	"hstin/gocoder/structures"
)

func TestSmallestAreaWins(t *testing.T) {
	var tree AdminTree
	tree.countryGrid = structures.LoadCountriesWithGrid(geojson.NewFeatureCollection(), 2)
	add := func(placetype, name, country string, x0, y0, x1, y1 float64) {
		tree.adminTree.Insert([2]float64{x0, y0}, [2]float64{x1, y1}, DataAdminArea{
			Placetype: placetype,
			Names:     map[string]string{"name": name, "country": country},
			Geometry:  orb.Polygon{{{x0, y0}, {x1, y0}, {x1, y1}, {x0, y1}, {x0, y0}}},
		})
	}
	add("region", "Guangdong", "CN", 0, 0, 100, 100)
	add("county", "Zhuhai", "CN", 40, 40, 60, 60)
	add("region", "Macau", "MO", 50, 50, 52, 52)
	add("region", "Disputed", "XX", 80, 80, 90, 90)
	add("region", "Crimea", "UA", 200, 0, 210, 10)
	add("county", "Yevpatoriiska", "RU", 202, 2, 204, 4)

	for _, c := range []struct {
		lat, lng                float64
		country, region, county string
	}{
		{51, 51, "MO", "Macau", ""},
		{45, 45, "CN", "Guangdong", "Zhuhai"},
		{85, 85, "", "Disputed", ""},
		{3, 203, "UA", "Crimea", "Yevpatoriiska"},
	} {
		got := tree.GetCounty(c.lat, c.lng)
		r := got.Regions["name"]
		if got.Country != c.country || r.Region != c.region || r.SubRegion != c.county {
			t.Errorf("%v,%v: got %q %q %q", c.lat, c.lng, got.Country, r.Region, r.SubRegion)
		}
	}
}
