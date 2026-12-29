package utils

import (
	"hstin/gocoder/mapping"
)

// CreateRank stores only static signals. Search scores population at read
// time so existing and newly generated databases use the same curve.
func CreateRank(tags map[string]string, _ int64) int {

	// Calculate the rank based on the place type
	calculatedRank := mapping.PlaceRank[tags["place"]]

	// Capital cities get a bonus
	if tags["capital"] == "yes" {
		calculatedRank += 500
	}

	calculatedRank += ImportanceMap[tags["wikidata"]]

	return calculatedRank
}
