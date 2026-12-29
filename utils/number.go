package utils

import (
	"hstin/gocoder/mapping"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Grouped digits ("29,113", "1 234 567", "12,34,567") or a plain number.
var firstNumber = regexp.MustCompile(`\d{1,3}(?:[., '\x{a0}\x{202f}]\d{2,3})*[., '\x{a0}\x{202f}]\d{3}|\d+`)

// ParseStringAsNumber reads only the first number. Values such as
// "4600;5374" or "5550 (2019)" must not merge into one huge population.
func ParseStringAsNumber(s string) int64 {
	number := firstNumber.FindString(s)
	if number == "" {
		for word, num := range mapping.NumberWords {
			if strings.EqualFold(strings.TrimSpace(s), word) {
				return int64(num)
			}
		}
		return 0
	}
	digits := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, number)
	n, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0
	}
	return n
}
