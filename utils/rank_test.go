package utils

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"hstin/gocoder/config"
)

func TestImportanceEntersStaticRank(t *testing.T) {
	oldMap, oldPath, oldScale := ImportanceMap, config.WikimediaImportance, config.WikimediaMaxImportance
	defer func() {
		ImportanceMap, config.WikimediaImportance, config.WikimediaMaxImportance = oldMap, oldPath, oldScale
	}()
	config.WikimediaImportance = filepath.Join(t.TempDir(), "importance.tsv.gz")
	config.WikimediaMaxImportance = 500
	f, err := os.Create(config.WikimediaImportance)
	if err != nil {
		t.Fatal(err)
	}
	w := gzip.NewWriter(f)
	if _, err := w.Write([]byte("en\t1\tBerlin\t0.5\tQ64\n")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	LoadImportanceMap()
	tags := map[string]string{"place": "city"}
	base := CreateRank(tags, 0)
	tags["wikidata"] = "Q64"
	if got := CreateRank(tags, 3700000) - base; got != 250 {
		t.Fatalf("expected 250 importance points, got %d", got)
	}
}
