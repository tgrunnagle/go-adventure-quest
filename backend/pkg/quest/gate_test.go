package quest

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
)

// gateRows is a layout of 40x21 cells with a wall in the column of x = 400 to 420, and in it a gap from y = 180 to
// 240 for a gate.
func gateRows() []string {
	rows := with(empty(40, 21), 30, 19, '@')
	for y := range rows {
		if y < 9 || y > 11 {
			rows = with(rows, 20, y, 'B')
		}
	}
	return rows
}

const gapGate = `{"id": "gap", "cells": [{"x": 20, "y": 9}, {"x": 20, "y": 10}, {"x": 20, "y": 11}], "lever": {"x": 22, "y": 10}}`

// gateRoom returns a room with gates, given as JSON, on a map with the rows of a layout, whose start is at (600, 380).
func gateRoom(t *testing.T, options engine.Options, rows []string, gates ...string) *testRoom {
	t.Helper()
	catalog := game_maps.NewCatalog(fstest.MapFS{
		"test.json": {Data: fmt.Appendf(nil, `{"map_name": "Test", "layout_file": "test.txt", "view_size": {"x": %d, "y": %d},
			"screen_size": {"x": 10, "y": 8}, "spawn_indices": [{"x": 30, "y": 19}], "gates": [%s]}`, len(rows[0]), len(rows), strings.Join(gates, ","))},
		"test.txt": {Data: []byte(strings.Join(rows, "\n"))},
	})
	gameMap, err := catalog.Load("test")
	if err != nil {
		t.Fatal(err)
	}
	return roomOn(t, options, gameMap)
}

// openAll opens the gates of a room without a hero.
func (r *testRoom) openAll() {
	r.rules.setGates(func(*Gate) bool { return true })
}

// enemyOf returns the first enemy of a kind.
func (r *testRoom) enemyOf(kind Kind) *Actor {
	r.t.Helper()
	i := slices.IndexFunc(r.rules.actors, func(a *Actor) bool { return a.kind.ID == kind.ID })
	if i < 0 {
		r.t.Fatalf("no %s", kind.ID)
	}
	return r.rules.actors[i]
}

// AC1.3: a closed gate stops a sweep, a bolt, a charge and the sight of an enemy, and an open one none of them.
// A marauder finds its way through an open one. no e2e because it needs exact places.
func TestGate_ClosedAndOpen(t *testing.T) {
	t.Parallel()
	for name, reaches := range map[string]func(t *testing.T, room *testRoom, hero *Actor) bool{
		"walk": func(_ *testing.T, room *testRoom, hero *Actor) bool {
			room.put(hero, 340, 210)
			room.key(hero, "D", true)
			room.run(time.Second)
			return hero.x > 420
		},
		"sweep": func(_ *testing.T, room *testRoom, hero *Actor) bool {
			enemy := room.enemyOf(Skeleton)
			enemy.kind.SpeedPxPerSec = 0
			room.settle(enemy, 436, 200)
			room.put(hero, 384, 200)
			return len(ofType(room.attack(hero, enemy), EventActorHit)) > 0
		},
		"bolt": func(_ *testing.T, room *testRoom, hero *Actor) bool {
			archer := room.enemyOf(Archer)
			room.settle(archer, 500, 210)
			room.put(hero, 340, 210)
			archer.dir = math.Pi
			room.apply(room.rules.loose(archer, &archer.kind.Attack)[0])
			for len(room.bolts()) > 0 {
				room.run(tick)
			}
			return hero.health < Hero.MaxHealth
		},
		"charge": func(_ *testing.T, room *testRoom, hero *Actor) bool {
			brute := room.enemyOf(Brute)
			room.settle(brute, 480, 210)
			room.put(hero, 340, 210)
			brute.dir = math.Pi
			brute.pressAttack()
			room.run(brute.kind.Attack.Windup + brute.kind.Attack.ChargeTime + 2*tick)
			return hero.health < Hero.MaxHealth && brute.x < 420
		},
		"sight": func(_ *testing.T, room *testRoom, hero *Actor) bool {
			archer := room.enemyOf(Archer)
			room.settle(archer, 500, 210)
			room.put(hero, 340, 210)
			room.run(tick)
			return archer.brain.target == hero
		},
		"way of a marauder": func(t *testing.T, room *testRoom, hero *Actor) bool {
			marauder := room.enemyOf(Marauder)
			room.settle(marauder, 500, 90)
			room.put(hero, 300, 90)
			marauder.brain.pursue(hero)
			for range 4 * time.Second / tick {
				marauder.brain.seenAt = room.clock.Now()
				room.run(tick)
				room.checkFree(marauder)
				if marauder.swing() != "" {
					return marauder.x < 400
				}
			}
			return false
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, isOpen := range []bool{false, true} {
				rows := gateRows()
				// Far from everything, in the order of the kinds
				for i, kind := range enemyKinds {
					rows = with(rows, 39, 1+3*i, kind.Cell)
				}
				room := gateRoom(t, engine.Options{}, rows, gapGate)
				if isOpen {
					room.openAll()
				}
				if got := reaches(t, room, room.join("ann")); got != isOpen {
					t.Errorf("with the gate open: %v, it gets through: %v", isOpen, got)
				}
				if gate := room.rules.gates[0]; gate.isOpen != isOpen {
					t.Errorf("the gate is open: %v, want %v as it was", gate.isOpen, isOpen)
				}
			}
		})
	}
}

// A hero opens a gate from 36 px on, in the same tick for everybody. The dead and enemies open none.
func TestGate_OpensAtTheLever(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		x, y   float64
		isDead bool
		want   bool
	}{
		"in reach":     {450 + LeverTouchPx, 210, false, true},
		"out of reach": {450 + LeverTouchPx + 0.5, 210, false, false},
		"dead":         {450, 210, true, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			room := gateRoom(t, engine.Options{}, with(gateRows(), 22, 10, 'M'), gapGate)
			hero, gate := room.join("ann"), room.rules.gates[0]
			hero.dead, hero.diedAt = tt.isDead, room.clock.Now()
			room.put(hero, tt.x, tt.y)
			room.save()
			room.clock.Advance(tick)
			result := room.rules.AfterTick(room.objects)
			if state, _ := gate.GetStateValue(StateOpen); state != tt.want || gate.isOpen != tt.want {
				t.Errorf("the gate is open: %v, and its state says %v, want %v", gate.isOpen, state, tt.want)
			}
			if isSent := slices.Contains(result.Updated, game_objects.GameObject(gate)); isSent != tt.want {
				t.Errorf("the update has the gate: %v, want %v", isSent, tt.want)
			}
			if room.rules.solids.Overlaps(410, 210, 5) == tt.want {
				t.Errorf("the gate is a wall: %v", !tt.want)
			}
			if changes := room.save(); (changes.Zone != nil) != tt.want {
				t.Errorf("the zone is saved: %v, want %v", changes.Zone != nil, tt.want)
			}
			room.clock.Advance(tick)
			if slices.Contains(room.rules.AfterTick(room.objects).Updated, game_objects.GameObject(gate)) {
				t.Error("the gate is in the next update again")
			}
			// One without a place is in the view of every player
			if gate.GetBoundingShape() != nil {
				t.Error("the gate has a place")
			}
		})
	}
}

// AC1.4: a hero that a gate or a wall separates from the lever cannot open the gate, however near it stands. no e2e
// because AC1.1 shows the usual case.
func TestGate_WrongSide(t *testing.T) {
	t.Parallel()
	// Straight through a gate a hero gets no nearer than 44 px to the lever: half a cell, the gate and its own radius.
	// Past a corner of the gate it gets within 36 px, with nothing but this gate in between
	own := gateRoom(t, engine.Options{}, empty(40, 21), `{"id": "own", "cells": [{"x": 11, "y": 10}], "lever": {"x": 10, "y": 10}}`)
	ann, ownGate := own.join("ann"), own.rules.gates[0]
	own.put(ann, 236, 234.5)
	if own.rules.solids.Overlaps(ann.x, ann.y, ann.kind.RadiusPx) || ann.distanceTo(ownGate.leverX, ownGate.leverY) > LeverTouchPx {
		t.Fatalf("a hero at (%v, %v) does not stand free and within reach of the lever", ann.x, ann.y)
	}
	if own.run(tick); ownGate.isOpen {
		t.Error("a hero opens a gate that is between it and the lever")
	}

	// At a corner a hero can stand within 36 px of a lever that is on the other side of two walls or other gates that
	// touch there
	corner := func(isFirstWall, isSecondWall bool) (*testRoom, *Gate) {
		rows, gates := empty(40, 21), []string{`{"id": "far", "cells": [{"x": 35, "y": 3}], "lever": {"x": 10, "y": 10}}`}
		for i, isWall := range []bool{isFirstWall, isSecondWall} {
			x, y := 11-i, 10+i
			if isWall {
				rows = with(rows, x, y, 'B')
			} else {
				gates = append(gates, fmt.Sprintf(`{"id": "near-%d", "cells": [{"x": %d, "y": %d}], "lever": {"x": 30, "y": 3}}`, i, x, y))
			}
		}
		room := gateRoom(t, engine.Options{}, rows, gates...)
		return room, room.rules.gates[0]
	}
	for _, isWall := range [][2]bool{{true, true}, {true, false}, {false, true}, {false, false}} {
		room, gate := corner(isWall[0], isWall[1])
		hero := room.join("ann")
		at := place{234.2, 234.2}
		if room.rules.solids.Overlaps(at.x, at.y, hero.kind.RadiusPx) {
			t.Fatal("no hero can stand at the corner")
		}
		room.put(hero, at.x, at.y)
		if hero.distanceTo(gate.leverX, gate.leverY) > LeverTouchPx {
			t.Fatalf("the hero is %v px from the lever", hero.distanceTo(gate.leverX, gate.leverY))
		}
		if room.run(tick); gate.isOpen {
			t.Errorf("walls %v: a hero opens the gate around the corner", isWall)
		}
		// Without what is between them it does
		if !isWall[0] && !isWall[1] {
			room.rules.setGates(func(other *Gate) bool { return other != gate })
			if room.run(tick); !gate.isOpen {
				t.Error("the hero does not open the gate with nothing between it and the lever")
			}
		}
	}
}

// Only a reset closes a gate again, for walks and for path finding, and for a hero that stands in it.
func TestGate_ResetCloses(t *testing.T) {
	t.Parallel()
	rows := with(gateRows(), 5, 5, 'M')
	room, fresh := gateRoom(t, engine.Options{Training: true}, rows, gapGate), gateRoom(t, engine.Options{Training: true}, rows, gapGate)
	hero, gate := room.join("ann"), room.rules.gates[0]
	room.put(hero, 450, 210)
	room.run(tick)
	if !gate.isOpen || reflect.DeepEqual(room.rules.paths.free, fresh.rules.paths.free) || len(room.rules.paths.walls) != len(fresh.rules.paths.walls)-1 {
		t.Fatalf("the gate is open: %v, and path finding does not know", gate.isOpen)
	}
	room.put(hero, 410, 210)
	if room.run(10 * time.Second); !gate.isOpen {
		t.Error("the gate closes by itself")
	}
	room.rules.Reset()
	if state, _ := gate.GetStateValue(StateOpen); gate.isOpen || state != false {
		t.Errorf("after the reset the gate is open: %v, and its state says %v", gate.isOpen, state)
	}
	if !reflect.DeepEqual(room.rules.paths.free, fresh.rules.paths.free) || !reflect.DeepEqual(room.rules.paths.walls, fresh.rules.paths.walls) {
		t.Error("after the reset path finding has other walls than in a new room")
	}
	if !room.rules.solids.Overlaps(410, 210, 5) || room.rules.solids.Overlaps(hero.x, hero.y, hero.kind.RadiusPx) {
		t.Errorf("after the reset the gate is no wall, or the hero stands in one at (%v, %v)", hero.x, hero.y)
	}
}
