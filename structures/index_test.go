package structures

import (
	"bytes"
	"testing"
)

func TestIndexRetainsFirstName(t *testing.T) {
	idx := NewIndex()
	for i := int64(100); i >= 0; i-- {
		idx.AddDocument(i, "primary")
		idx.AddDocument(i, "alternate")
	}
	var buf bytes.Buffer
	if err := idx.Save(&buf); err != nil {
		t.Fatal(err)
	}
	var loaded Index
	if err := loaded.Load(buf.Bytes()); err != nil {
		t.Fatal(err)
	}
	for i := int64(0); i <= 100; i++ {
		if s := loaded.findDocText(i); s != "primary" {
			t.Fatalf("doc %d: %q", i, s)
		}
	}
}
