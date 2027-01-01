package quest

import "go-ws-server/pkg/engine/game_objects"

// challenge settles the taunts whose wind-up ends in this tick, in the order in which their heroes came to the room. It
// comes after all blows of the tick: a hero that one of them has killed or staggered is not healed and taunts nobody.
func (r *rules) challenge(taunts []blow) []*game_objects.GameEvent {
	var events []*game_objects.GameEvent
	for _, taunt := range taunts {
		hero, attack := taunt.by, taunt.attack
		if hero.health <= 0 || hero.act() == ActStagger {
			continue
		}
		hero.health = min(hero.health+attack.Heal, hero.numbers().maxHealth)
		for _, enemy := range r.actorsNear(hero.x, hero.y, attack.TauntRadiusPx) {
			if !r.isTauntedBy(enemy, hero, attack) {
				continue
			}
			r.taunt(enemy, hero, attack)
			events = append(events, r.event(EventActorTaunted, map[string]interface{}{
				"objectID": enemy.GetID(), "attackerID": hero.GetID(), "x": enemy.x, "y": enemy.y,
			}))
		}
	}
	return events
}

// isTauntedBy reports whether a taunt of a hero reaches an actor: a living enemy, near enough, that no wall hides, and that
// would not lose the hero at once: the hero is not too far from its home, or for a boss in its hall.
func (r *rules) isTauntedBy(enemy, hero *Actor, attack *Attack) bool {
	if enemy.brain == nil || enemy.health <= 0 || enemy.distanceTo(hero.x, hero.y) > attack.TauntRadiusPx {
		return false
	}
	if r.solids.Blocks(hero.x, hero.y, enemy.x, enemy.y) {
		return false
	}
	if enemy.kind.Boss != nil {
		return r.hall().Contains(hero.x, hero.y)
	}
	return hero.distanceTo(enemy.brain.homeX, enemy.brain.homeY) <= LeashPx
}

// taunt makes a hero the target of an enemy, as if the enemy had seen it now. An attack that it has begun goes on, but one
// that waits is dropped.
func (r *rules) taunt(enemy, hero *Actor, attack *Attack) {
	now, b := r.room.Clock().Now(), enemy.brain
	b.pursue(hero)
	b.seenX, b.seenY, b.seenAt = hero.x, hero.y, now
	b.tauntedUntil = now.Add(attack.TauntFor)
	enemy.pressed = nil
}

// isTaunted reports whether an enemy was taunted so short a time ago that it does not follow inputs, and a boss fights only
// who taunted it.
func (a *Actor) isTaunted() bool {
	return a.brain != nil && a.clock.Now().Before(a.brain.tauntedUntil)
}
