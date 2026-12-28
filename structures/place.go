package structures

type Place struct {
	ID          int64      `json:"id"`
	DocumentID  int64      `json:"-"`
	Name        string     `json:"name"`
	Country     string     `json:"country"`
	Region      string     `json:"region"`
	SubRegion   string     `json:"subregion"`
	Coordinates [2]float32 `json:"coordinates"`
	BoundingBox [4]float32 `json:"boundingBox"`
	Population  uint32     `json:"population"`
	Timezone    string     `json:"timezone"`
	Rank        int        `json:"-"`
}
