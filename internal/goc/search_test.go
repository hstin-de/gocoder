package goc

import (
	"bytes"
	"math/rand"
	"testing"
)

func TestBand(t *testing.T) {
	rng := rand.New(rand.NewSource(27))
	random := func() []byte {
		b := make([]byte, rng.Intn(20))
		for j := range b {
			b[j] = byte('a' + rng.Intn(3))
		}
		return b
	}
	for i := 0; i < 50000; i++ {
		a, b := random(), random()
		dp := make([]int, len(b)+1)
		for j := range dp {
			dp[j] = j
		}
		for j, x := range a {
			diag := dp[0]
			dp[0] = j + 1
			for z, y := range b {
				cost := 0
				if x != y {
					cost = 1
				}
				diag, dp[z+1] = dp[z+1], min(dp[z+1]+1, dp[z]+1, diag+cost)
			}
		}
		for k := 1; k <= 2; k++ {
			if min(editDistance(string(a), b, k), k+1) != min(dp[len(b)], k+1) {
				t.Fatalf("%q %q %d", a, b, k)
			}
		}
	}
}

func TestBound(t *testing.T) {
	g := &DB{}
	for i := 0; i < 131; i++ {
		if i%blockSize == 0 {
			g.d.ref(lexRef, len(g.d[lex]))
			g.d.ref(lexRef, i)
		}
		g.d[lex] = put(g.d[lex], 0)
		g.d[lex] = text(g.d[lex], []byte{byte(i), 97})
		g.d[lex] = put(g.d[lex], 1)
		g.d.ref(docs, i)
	}
	for i := 0; i <= 255; i++ {
		for _, v := range [][]byte{{byte(i)}, {byte(i), 97}, {byte(i), 96}, {byte(i), 98}, {}} {
			l, h := 0, 0
			for j := 0; j < 131; j++ {
				k := []byte{byte(j), 97}
				if bytes.Compare(k, v) < 0 {
					l++
				}
				if bytes.Compare(k, v) < 0 || bytes.HasPrefix(k, v) {
					h++
				}
			}
			lo, count := g.bound(v, false)
			hi, _ := g.bound(v, true)
			exact := 0
			if len(v) == 2 && v[0] < 131 && v[1] == 97 {
				exact = 1
			}
			if lo != l || hi != h || count != exact {
				t.Fatal(v, l, h)
			}
		}
	}
}
