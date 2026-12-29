package search

import (
	"bytes"
	"iter"
	"math"
	"strings"
)

// Base scores population at read time. Legacy generators added the same
// 750 points to nearly all places, so only rank differences are useful.
// Each tenfold increase in population adds 50 points. A capital adds 71.
// Discard implausible OSM values and avoid boosting tiny settlements.
func Base(rank int, population uint32) int {
	score := rank / 7
	if population >= 1000 && population <= 50000000 {
		score += int(50 * math.Log10(float64(population)/100))
	}
	return score
}

type Match struct {
	Kind        Kind
	keys        []string
	Weight      int
	preferLocal bool
}

// A literal local name should beat a translation of similar importance.
// The extra weight must also be included when pruning the candidate list.
const localBonus = 30

func (m Match) UpperBound() int {
	if m.preferLocal {
		return m.Weight + localBonus
	}
	return m.Weight
}

// Bonus separates visible names, stored translations and other aliases.
func (m Match) Bonus(display, local []byte, translations iter.Seq[[]byte]) int {
	if m.Kind == Fuzzy {
		return m.Weight
	}
	same := bytes.Equal(display, local)
	display = cleanName(display)
	if same {
		local = display
	} else {
		local = cleanName(local)
	}
	if m.preferLocal {
		for _, key := range m.keys {
			if bytes.EqualFold(local, []byte(key)) {
				return m.Weight + localBonus
			}
		}
	}
	if m.Kind == Correction {
		for _, key := range m.keys {
			if bytes.EqualFold(display, []byte(key)) {
				return m.Weight
			}
		}
		return m.Weight - 30
	}
	best := m.visible(display, true)
	if !same && best < m.Weight {
		best = max(best, m.visible(local, false))
	}
	if best > 0 {
		return best
	}
	if m.Weight == 330 {
		return 80
	}
	for name := range translations {
		name = cleanName(name)
		for _, key := range m.keys {
			if len(name) >= len(key) && bytes.EqualFold(name[:len(key)], []byte(key)) {
				if m.Kind == Exact && len(name) == len(key) {
					return m.Weight - 35
				}
				best = 235
			}
		}
	}
	if m.Kind == Exact {
		// Short aliases in unrelated languages frequently collide with the
		// first few letters of the name shown to the user.
		return m.Weight - 150
	}
	return max(best, 80)
}

func (m Match) visible(name []byte, display bool) int {
	best := 0
	for _, key := range m.keys {
		if len(name) < len(key) {
			continue
		}
		if bytes.EqualFold(name[:len(key)], []byte(key)) {
			if len(name) == len(key) || separator(name[len(key)]) {
				return m.Weight
			}
			best = max(best, 330)
		} else if start := len(name) - len(key); len(key) >= 4 && start > 0 && separator(name[start-1]) && bytes.EqualFold(name[start:], []byte(key)) {
			// Some indexed aliases are the last word of the displayed name.
			best = max(best, m.Weight-10)
		}
	}
	if best != 0 || len(m.keys[0]) < 3 || !isASCII(m.keys[0]) || isASCII(string(name)) {
		return best
	}
	plain := fold(strings.ToLower(string(name)))
	for _, key := range m.keys {
		if strings.HasPrefix(plain, key) {
			if len(plain) == len(key) {
				return m.Weight - 50
			}
			if separator(plain[len(key)]) {
				return m.Weight - 15
			}
			// A different local spelling that also needs accent folding
			// is weaker than a literal prefix in the requested language.
			best = 290
			if display {
				best = 315
			}
		}
	}
	return best
}

func separator(b byte) bool { return b == ' ' || b == '-' || b == ',' || b == '(' }

// Keep the stored spelling for display. Only compare canonical forms.
func cleanName(name []byte) []byte {
	if clean := canonical(string(name)); clean != string(name) {
		return []byte(clean)
	}
	return name
}
