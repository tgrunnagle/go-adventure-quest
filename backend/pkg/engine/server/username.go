package server

import (
	"strings"
	"unicode"
)

// username returns a player's name in the form that names have in common if they differ only in case or
// in spaces around them. Such names stand for one hero of a game.
func username(name string) string {
	return strings.Map(func(r rune) rune {
		// The smallest of the letters that differ only in case, as strings.EqualFold compares them
		least := r
		for other := unicode.SimpleFold(r); other != r; other = unicode.SimpleFold(other) {
			least = min(least, other)
		}
		return least
	}, strings.TrimSpace(name))
}
