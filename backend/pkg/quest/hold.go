package quest

import (
	"math"
	"slices"
	"time"

	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

const (
	// maxDelay is how far back the press of a player can count, and the longest hold
	maxDelay = 200 * time.Millisecond
	// holdSpare is how much longer a hold is than the longest delay: a tick, since what a press starts at once
	// is known from the next tick on
	holdSpare = 20 * time.Millisecond
	// A hold goes by the last delaysKept inputs, and by all those of the last delaysFor
	delaysKept = 10
	delaysFor  = 5 * time.Second
	// minRecovery is the shortest recovery of an enemy: longer than any hold, so that a parry finds the attacker
	// in it
	minRecovery = 250 * time.Millisecond
)

// inputDelay is how late an input came: its arrival less its seen time.
type inputDelay struct {
	// number counts the inputs of the hero, from 1
	number int
	at     time.Time
	delay  time.Duration
}

// seenTime returns when the player of an input did it: the time that its page showed then (dataSeenMs), but not
// later than now nor more than maxDelay ago. It reports false, with the time of the arrival, for an input that
// does not say it and for one of an enemy.
func (a *Actor) seenTime(event *game_objects.GameEvent) (time.Time, bool) {
	now := a.clock.Now()
	seenMs, isSeen := event.Data[dataSeenMs].(float64)
	if !isSeen || a.brain != nil {
		return now, false
	}
	agoMs := float64(now.UnixNano())/float64(time.Millisecond) - seenMs
	if !(agoMs > 0) { // Not a number is not more than 0 either
		return now, true
	}
	// In milliseconds, since a huge number does not fit into a time.Duration
	agoMs = min(agoMs, float64(maxDelay/time.Millisecond))
	return now.Add(-time.Duration(agoMs * float64(time.Millisecond))), true
}

// noteDelay remembers how late an input came that comes now. Of the delays it keeps only those that can still be
// the longest: each is shorter than the one before it.
func (a *Actor) noteDelay(delay time.Duration) {
	a.inputs++
	for len(a.delays) > 0 && a.delays[len(a.delays)-1].delay <= delay {
		a.delays = a.delays[:len(a.delays)-1]
	}
	a.delays = append(a.delays, inputDelay{a.inputs, a.clock.Now(), delay})
}

// hold returns how long a blow that touches the actor now waits before it is settled: 0 for an enemy, and for
// a hero whose inputs have no seen time.
func (a *Actor) hold() time.Duration {
	for len(a.delays) > 0 && a.delays[0].number <= a.inputs-delaysKept && a.clock.Now().Sub(a.delays[0].at) > delaysFor {
		a.delays = a.delays[1:]
	}
	if len(a.delays) == 0 {
		return 0
	}
	return min(a.delays[0].delay+holdSpare, maxDelay)
}

// span is a time in which a defence counts, without its end.
type span struct {
	from, until time.Time
}

func (s span) has(t time.Time) bool {
	return !t.Before(s.from) && t.Before(s.until)
}

func anyHas(spans []span, t time.Time) bool {
	return slices.ContainsFunc(spans, func(s span) bool { return s.has(t) })
}

// cut ends spans at a time, and takes out those that begin then or later.
func cut(spans []span, at time.Time) []span {
	spans = slices.DeleteFunc(spans, func(s span) bool { return !s.from.Before(at) })
	for i := range spans {
		if at.Before(spans[i].until) {
			spans[i].until = at
		}
	}
	return spans
}

// payment is stamina that a hero has spent on an attack, a skill or a roll.
type payment struct {
	at     time.Time
	amount float64
}

// defences are what a hero has done against blows, for as long as one may be settled by it.
type defences struct {
	// iframes are those of its rolls. guarded are the times in which its guard was up, without the one that
	// still is, and parries those in which it parries if it is up
	iframes, guarded, parries []span
	// spent is the stamina for its attacks and rolls
	spent []payment
}

// forget drops what ended before any blow that is still to be settled.
func (d *defences) forget(before time.Time) {
	isOver := func(s span) bool { return !before.Before(s.until) }
	d.iframes = slices.DeleteFunc(d.iframes, isOver)
	d.guarded = slices.DeleteFunc(d.guarded, isOver)
	d.parries = slices.DeleteFunc(d.parries, isOver)
	d.spent = slices.DeleteFunc(d.spent, func(p payment) bool { return p.at.Before(before) })
}

// cut ends every defence at a time, as if the hero had begun none since.
func (d *defences) cut(at time.Time) {
	d.iframes, d.guarded, d.parries = cut(d.iframes, at), cut(d.guarded, at), cut(d.parries, at)
}

// evadedAt reports whether the actor was in the i-frames of a roll, in which nothing hurts it.
func (a *Actor) evadedAt(t time.Time) bool {
	return anyHas(a.defences.iframes, t)
}

// guardedAt reports whether the guard of the actor was up.
func (a *Actor) guardedAt(t time.Time) bool {
	return (a.guardUp && !t.Before(a.guardFrom)) || anyHas(a.defences.guarded, t)
}

// spentSince returns the stamina that the actor has spent on attacks and rolls after a time.
func (a *Actor) spentSince(t time.Time) float64 {
	sum := 0.0
	for _, p := range a.defences.spent {
		if p.at.After(t) {
			sum += p.amount
		}
	}
	return sum
}

// takeSpent takes an amount off what the actor has spent on attacks and rolls after a time, as far as it goes.
func (a *Actor) takeSpent(t time.Time, amount float64) {
	for i := range a.defences.spent {
		if p := &a.defences.spent[i]; p.at.After(t) && amount > 0 {
			taken := min(amount, p.amount)
			p.amount -= taken
			amount -= taken
		}
	}
}

// noteFree notes since when a hero could begin a roll or raise its guard: it does nothing and has some stamina.
func (a *Actor) noteFree() {
	now := a.clock.Now()
	switch {
	case a.doing != "" || a.stamina() <= 0:
		a.freeFrom = time.Time{}
	case a.freeFrom.IsZero():
		a.freeFrom = now
	}
}

// forgetDefences drops what the hero has done that no blow can be settled by any more.
func (a *Actor) forgetDefences() {
	oldest := a.clock.Now()
	if len(a.unsettled) > 0 {
		oldest = a.unsettled[0].at
	}
	a.defences.forget(oldest)
}

// sinceFree returns when what was pressed at a time began to count: not before the hero was free for it.
func (a *Actor) sinceFree(pressedAt time.Time) time.Time {
	if pressedAt.Before(a.freeFrom) {
		return a.freeFrom
	}
	return pressedAt
}

// contact is a blow that has touched an actor. It is settled when its hold has passed, by what the actor did as
// it fell, and by where it is by then (see hasLeft).
type contact struct {
	by     *Actor
	attack *Attack
	// bolt is set for the blow of a bolt, which waits where it touched the actor
	bolt *Bolt
	// source is where the blow comes from for a guard, if that is not where the attacker stands: the centre of an explosion,
	// or the enemy that a chain has struck before. Else it is nil
	source *geo.Point
	// fromX and fromY are where the attacker stands, for a charge where it was before the tick, and for a bolt and its
	// explosion where it was shot. direction is the way from where the actor was to there, or to source
	fromX, fromY, direction float64
	// attackerX, attackerY and attackerDir are the attacker as the blow fell. For a bolt attackerDir is where it flies
	attackerX, attackerY, attackerDir float64
	// at is when it fell, and due when it is settled
	at, due time.Time
	// isStopped is whether a guard has stopped it, so that it goes on to nobody else
	isStopped bool
}

// touch lets a blow reach another actor. It settles it at once if the actor has no hold, and else notes it. It
// returns the events of it.
func (r *rules) touch(other *Actor, c *contact) []*game_objects.GameEvent {
	now := r.room.Clock().Now()
	c.direction = math.Atan2(c.fromY-other.y, c.fromX-other.x)
	if c.source != nil {
		c.direction = math.Atan2(c.source.Y-other.y, c.source.X-other.x)
	}
	c.attackerX, c.attackerY, c.attackerDir = c.by.x, c.by.y, c.by.dir
	if c.bolt != nil {
		c.attackerDir = math.Atan2(c.bolt.dy, c.bolt.dx)
	}
	c.at, c.due = now, now.Add(other.hold())
	// Never before one that fell earlier
	if n := len(other.unsettled); n > 0 && c.due.Before(other.unsettled[n-1].due) {
		c.due = other.unsettled[n-1].due
	}
	if !c.due.After(now) {
		events, _ := r.settleContact(other, c)
		return events
	}
	other.unsettled = append(other.unsettled, c)
	if c.bolt != nil {
		c.bolt.isHeld = true
	}
	return nil
}

// settleHeld settles the blows whose hold has passed, for each hero in the order in which they fell. It comes
// after all inputs until now have begun what they can.
func (r *rules) settleHeld() []*game_objects.GameEvent {
	now := r.room.Clock().Now()
	var events []*game_objects.GameEvent
	for _, a := range r.actors {
		for len(a.unsettled) > 0 && !a.unsettled[0].due.After(now) {
			c := a.unsettled[0]
			a.unsettled = a.unsettled[1:]
			settled, hasPassed := r.settleContact(a, c)
			events = append(events, settled...)
			switch {
			case c.bolt == nil:
			case hasPassed:
				c.bolt.flyPast(a)
			default:
				events = append(events, r.endBolt(c.bolt))
			}
		}
	}
	return events
}

// dropUnsettled forgets the blows that wait to be settled for the actor. Bolts among them fly on.
func (a *Actor) dropUnsettled() {
	for _, c := range a.unsettled {
		if c.bolt != nil {
			c.bolt.flyPast(a)
		}
	}
	a.unsettled = nil
}

// hasLeft reports whether an actor has stepped out of the way of a blow since it fell: a sweep would not reach it any
// more where it is now, or it is out of the lane of a bolt or a charge. That lane goes on without an end, so nobody
// leaves it who flees straight ahead. An explosion and a chain harm enemies only, for whom no blow waits.
func (r *rules) hasLeft(other *Actor, c *contact) bool {
	if !r.room.Clock().Now().After(c.at) {
		return false
	}
	radius := c.by.kind.RadiusPx
	switch c.attack.Mechanic {
	case MechanicShot:
		radius = c.attack.BoltRadiusPx
	case MechanicCharge:
	default:
		return !c.by.strikesFrom(c.attackerX, c.attackerY, c.attackerDir, other, c.attack) ||
			r.solids.Blocks(c.attackerX, c.attackerY, other.x, other.y)
	}
	aside := (other.x-c.fromX)*math.Sin(c.attackerDir) - (other.y-c.fromY)*math.Cos(c.attackerDir)
	return math.Abs(aside) > radius+other.kind.RadiusPx
}

// settleContact decides what a blow does to the actor that it has touched, by what that one did as it fell and since.
// It goes past one in its i-frames, or one that a blow before it has killed. A guard turns it away for nothing in the
// time of a parry. It goes past one that has stepped out of its way (see hasLeft). A guard stops it for stamina, and
// else it does harm, and staggers or slows the actor if the attack does that and it lives. A parry staggers whoever struck it,
// but not one that shot from afar. It returns the events of it, and whether the blow went past.
func (r *rules) settleContact(other *Actor, c *contact) (events []*game_objects.GameEvent, hasPassed bool) {
	if other.health == 0 || other.evadedAt(c.at) {
		return nil, true
	}
	a, damage := c.by, c.attack.Damage
	isGuarded := other.guardedAt(c.at) && other.covers(c.direction)
	if isGuarded && anyHas(other.defences.parries, c.at) {
		if c.attack.Mechanic != MechanicShot && !a.dead {
			a.stagger(other.kind.Guard.ParryStagger)
		}
		c.isStopped = true
		return []*game_objects.GameEvent{r.defended(a, other, DefenceParry)}, false
	}
	if r.hasLeft(other, c) {
		return nil, true
	}
	if isGuarded {
		var isBroken bool
		if damage, isBroken = other.block(damage, c.at); !isBroken {
			c.isStopped = true
			return []*game_objects.GameEvent{r.defended(a, other, DefenceBlock)}, false
		}
		events = append(events, r.defended(a, other, DefenceBreak))
	}
	events = append(events, r.harm(a, other, damage, c.fromX, c.fromY)...)
	if d := c.attack.Stagger; d > 0 && other.health > 0 && !other.reelsFor(d) {
		other.stagger(d)
	}
	if other.health > 0 {
		other.slow(c.attack.Slow)
	}
	return events, false
}
