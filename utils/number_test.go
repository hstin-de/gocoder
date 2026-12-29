package utils

import "testing"

func TestParseStringAsNumber(t *testing.T) {
	for in, want := range map[string]int64{
		"": 0, "unknown": 0, "seven": 7, "73125": 73125, "29,113 to 30,000 residents": 29113,
		"1.234.567": 1234567, "12,34,567": 1234567, "10 220": 10220, "4600;5374": 4600,
		"3000-4000": 3000, "5550 (2019)": 5550, "ca. 800": 800, "90,123CR": 90123, "~7": 7,
		"99999999999999999999999": 0,
	} {
		if got := ParseStringAsNumber(in); got != want {
			t.Errorf("%q: got %d, want %d", in, got, want)
		}
	}
}
