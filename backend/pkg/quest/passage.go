package quest

import (
	"math"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

// Passage is a place where a hero goes into another zone. It is an object so that clients can draw it.
type Passage struct {
	*game_objects.BaseGameObject
	at game_maps.Passage
}

func newPassage(id string, at game_maps.Passage) *Passage {
	p := &Passage{BaseGameObject: game_objects.NewBaseGameObject(id, ObjectTypePassage), at: at}
	p.SetStates(map[string]interface{}{
		constants.StateID: id, constants.StateX: at.Center.X, constants.StateY: at.Center.Y, constants.StateName: at.ToName,
	})
	return p
}

// GetBoundingShape returns the place of the passage. It is not solid.
func (p *Passage) GetBoundingShape() geo.Shape {
	return geo.NewCircle(geo.NewPoint(p.at.Center.X, p.at.Center.Y), 0)
}

// luggage is what a hero has with it on its way into another zone, besides what is saved of it. Each room has a
// clock of its own, so it has no times, only how long before or after the departure they were.
type luggage struct {
	// isDead is whether the hero comes to life where it arrives, and so has nothing below but its stats, delays and cooldowns
	isDead bool
	stats  actorStats
	// inputs and delays are what the hold goes by (see hold.go): the player is as far from the server as before
	inputs int
	delays []packedDelay
	// cooldowns are how long those of its skills still last, by their places in the file
	cooldowns       cooldownsLeft
	health          int
	stamina         float64
	staminaBackIn   time.Duration
	mana            float64
	guardBroken     bool
	hasPressedGuard bool
	guardPressedAgo time.Duration
	dir, aim        float64
	// travelsAgainIn is how long it cannot travel yet
	travelsAgainIn time.Duration
}

// packedDelay is an inputDelay with how long ago its input came.
type packedDelay struct {
	inputDelay
	ago time.Duration
}

func (a *Actor) pack() luggage {
	now := a.clock.Now()
	delays := make([]packedDelay, 0, len(a.delays))
	for _, d := range a.delays {
		delays = append(delays, packedDelay{d, now.Sub(d.at)})
	}
	return luggage{
		isDead: a.dead, stats: a.stats, inputs: a.inputs, delays: delays, cooldowns: a.cooldownsLeft(), health: a.health,
		stamina: a.stamina(), staminaBackIn: max(0, a.staminaBackFrom.Sub(now)), mana: a.mana(),
		guardBroken: a.guardBroken, hasPressedGuard: !a.guardPressedAt.IsZero(), guardPressedAgo: now.Sub(a.guardPressedAt),
		dir: a.dir, aim: a.aim, travelsAgainIn: max(0, a.travels.againFrom.Sub(now)),
	}
}

// unpack gives a hero that has just come to life what it had when it left the other zone.
func (a *Actor) unpack(had luggage) {
	now := a.clock.Now()
	a.stats, a.inputs = had.stats, had.inputs
	for _, d := range had.delays {
		d.at = now.Add(-d.ago)
		a.delays = append(a.delays, d.inputDelay)
	}
	a.goOnCoolingDown(had.cooldowns, 0)
	a.travels.againFrom = now.Add(had.travelsAgainIn)
	if had.isDead {
		return
	}
	a.health = had.health
	a.staminaLeft, a.staminaBackFrom = had.stamina, now.Add(had.staminaBackIn)
	a.setMana(had.mana)
	a.guardBroken = had.guardBroken
	if had.hasPressedGuard {
		a.guardPressedAt = now.Add(-had.guardPressedAgo)
	}
	a.dir, a.aim = had.dir, had.aim
}

// placePassages puts the passages in the room that lead anywhere.
func (r *rules) placePassages() {
	for _, at := range r.room.Passages() {
		passage := newPassage("passage-"+at.ID, at)
		r.passages = append(r.passages, passage)
		r.room.AddObject(passage)
	}
}

// passageBetween returns the passage that a hero touches on its way straight from one place to another, or nil.
func (r *rules) passageBetween(fromX, fromY, toX, toY float64) *Passage {
	wayX, wayY := toX-fromX, toY-fromY
	for _, passage := range r.passages {
		x, y := passage.at.Center.X-fromX, passage.at.Center.Y-fromY
		// The part of the way after which the hero is nearest to the passage
		part := 0.0
		if length := wayX*wayX + wayY*wayY; length > 0 {
			part = min(max((x*wayX+y*wayY)/length, 0), 1)
		}
		if math.Hypot(x-part*wayX, y-part*wayY) <= PassageTouchPx {
			return passage
		}
	}
	return nil
}

// departures returns the heroes that go into another zone now. Of the living, those are the ones that travel to a fire
// there, and the ones that touch a passage, or did on their way in this tick, which is long when the server was slow. One
// that has come through a passage has to get off all of them first. Of the dead, those are the ones whose time has come
// and whose checkpoint is in another zone. If the room does not let a hero go, it is due in the next tick again.
func (r *rules) departures() []engine.Departure {
	var departures []engine.Departure
	for _, a := range r.actors {
		if a.brain != nil {
			continue
		}
		if a.dead {
			if home := r.homeZone(a); home != r.room.Map().GetType() && r.isDue(a, r.lastTick) {
				departures = append(departures, engine.Departure{PlayerID: a.GetID(), To: home, Luggage: a.pack()})
			}
			continue
		}
		if a.travels.isLeaving {
			a.travels.againFrom = r.lastTick.Add(TravelEvery)
			departures = append(departures, engine.Departure{PlayerID: a.GetID(), To: a.checkpoint.zone, Luggage: a.pack()})
			continue
		}
		if a.onPassage {
			a.onPassage = r.passageBetween(a.x, a.y, a.x, a.y) != nil
		} else if passage := r.passageBetween(a.fromX, a.fromY, a.x, a.y); passage != nil {
			departures = append(departures, engine.Departure{
				PlayerID: a.GetID(), To: passage.at.ToMap, Passage: passage.at.ToPassage, Luggage: a.pack(),
			})
		}
	}
	return departures
}

// homeZone returns the zone where a hero comes back to life: that of its checkpoint or, before it has one, the
// first of the world. Without passages that is always this one.
func (r *rules) homeZone(hero *Actor) game_maps.MapType {
	switch {
	case len(r.passages) == 0:
		return r.room.Map().GetType()
	case hero.checkpoint != nil:
		return hero.checkpoint.zone
	default:
		return r.room.FirstMap()
	}
}

// arrivalPlace returns where a hero comes in that has come through a passage, and false if there is no such
// passage here.
func (r *rules) arrivalPlace(hero *Actor, passageID string) (x, y float64, exists bool) {
	for _, passage := range r.passages {
		if passage.at.ID == passageID {
			x, y = r.freePlace(hero, passage.at.Arrival.X, passage.at.Arrival.Y)
			return x, y, true
		}
	}
	return 0, 0, false
}
