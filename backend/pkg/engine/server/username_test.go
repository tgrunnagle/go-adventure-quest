package server

import "testing"

func TestUsername_SameNames(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		a, b string
		same bool
	}{
		{"Ann", "aNN", true},
		{"Ann", " \tann\u00a0 ", true},
		{"Ann Lee", "ann lee", true},
		{"Ann Lee", "ann  lee", false},
		{"Ann", "Anna", false},
		{"Ann", "Änn", false},
		{"Änn", "ÄNN", true},
		// Three letters that differ only in case
		{"ΣΟΦΟΣ", "σοφος", true},
		{"σοφοσ", "σοφος", true},
		{"  ", "", true},
	} {
		if got := username(tt.a) == username(tt.b); got != tt.same {
			t.Errorf("whether %q and %q are the same name is %v, want %v", tt.a, tt.b, got, tt.same)
		}
	}
}
