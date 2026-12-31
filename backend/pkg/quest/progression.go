package quest

import (
	"bytes"
	_ "embed" // for progression.json
	"encoding/json"
	"errors"
	"fmt"
)

// progression is how experience gives levels. A hero begins at level 1.
type progression struct {
	// LastLevel is the highest level
	LastLevel int `json:"lastLevel"`
	// XPFactor times L times (L + 1) is the experience from level L to the next
	XPFactor int `json:"xpFactor"`
}

//go:embed progression.json
var progressionFile []byte

var levels = mustParseProgression(progressionFile)

func mustParseProgression(file []byte) progression {
	p, err := parseProgression(file)
	if err != nil {
		panic(err) // The file is part of the build, and TestProgression_DataFile reads it
	}
	return p
}

// parseProgression reads the data file of the levels. An error names the entry it is about.
func parseProgression(file []byte) (progression, error) {
	var p progression
	decoder := json.NewDecoder(bytes.NewReader(file))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&p); err != nil {
		return progression{}, fmt.Errorf("read the progression: %w", err)
	}
	if p.LastLevel < 2 {
		return progression{}, errors.New("progression: lastLevel must be given and at least 2")
	}
	if p.XPFactor <= 0 {
		return progression{}, errors.New("progression: xpFactor must be given and more than 0")
	}
	return p, nil
}

// start returns the experience in all with which a level begins.
func (p progression) start(level int) int {
	xp := 0
	for l := 1; l < level; l++ {
		xp += p.XPFactor * l * (l + 1)
	}
	return xp
}

// level returns the level that a hero with some experience has.
func (p progression) level(xp int) int {
	level, next := 1, 0
	for level < p.LastLevel {
		if next += p.XPFactor * level * (level + 1); xp < next {
			break
		}
		level++
	}
	return level
}

// most returns the experience at which it stops: that of the last level.
func (p progression) most() int {
	return p.start(p.LastLevel)
}

// gain gives a hero experience, but no more than the last level needs.
func (a *Actor) gain(xp int) {
	if next := min(a.xp+xp, levels.most()); next != a.xp {
		a.xp = next
		a.hasChanged = true
	}
}
