package quest

import (
	"cmp"
	"encoding/json"
	"math"
	"slices"
	"time"

	"go-ws-server/pkg/engine"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
	"go-ws-server/pkg/engine/grid"
	"go-ws-server/pkg/engine/movement"
)

// RoomState is the state of the rules that every update carries.
type RoomState struct {
	// TotalKills is how many enemies have died since the last reset
	TotalKills int `json:"totalKills"`
}

// rules are the rules of one room (see engine.Ruleset).
type rules struct {
	room   engine.Room
	solids *movement.Solids
	// actors are the heroes and enemies in the order they were added, and places finds them by where
	// they are
	actors      []*Actor
	places      *grid.Grid[*Actor]
	checkpoints []*Checkpoint
	// passages are those of the map, or none in a room whose world has no other zone
	passages []*Passage
	// gates are those of the map. A closed one is among the solids
	gates []*Gate
	// bolts are those in flight, in the order they were shot, and boltsLoosed counts them since the reset
	bolts       []*Bolt
	boltsLoosed int
	lastTick    time.Time
	enemyDeaths int
	// enemyIDs are the IDs of the map's enemies. They never change, so ParseAction can read them
	enemyIDs map[string]bool
	// isTraining is whether the room is a training room. It never changes either
	isTraining bool
	// items are those on the ground and those that a hero in the room holds
	items []*Item
	npcs  []*NPC
	// paths finds the ways of script-only enemies, and is nil in a room without one. raiders are those with a
	// sweep that are after each hero
	paths   *paths
	raiders map[*Actor][]*Actor
	// left are what the heroes have that left with a change that no Save has returned yet
	left map[engine.Owner]json.RawMessage
	// bossesLeft are the IDs of the kinds of bosses that have left their item, in the order they did
	bossesLeft []string
	// fallenElsewhere are the IDs of the kinds of bosses that have fallen in the other zones of the world, and
	// zonesRevision the number of the saved zones that they were read from (see readFallen)
	fallenElsewhere []string
	zonesRevision   int64
	// worldFires are the checkpoints of all zones of the world, or nil before they are read (see isFire)
	worldFires map[fire]bool
	// zoneChanged is whether what SaveZone returns has changed since the last Save
	zoneChanged bool
}

func newRules(room engine.Room) *rules {
	r := &rules{
		room: room, places: grid.New[*Actor](gridCellPx), lastTick: room.Clock().Now(),
		enemyIDs: make(map[string]bool), isTraining: room.Options().Training,
	}

	var shapes []*geo.Polygon
	for _, block := range room.Map().GetOrderedObjects() {
		if shape, ok := block.GetBoundingShape().(*geo.Polygon); ok {
			shapes = append(shapes, shape)
		}
	}
	r.solids = movement.NewSolids(shapes)
	r.placeGates()

	for _, mark := range room.Map().GetMarks(cellCheckpoint) {
		checkpoint := newCheckpoint(room.Map().GetType(), markID(room.Map(), "checkpoint", mark), mark.Center.X, mark.Center.Y)
		r.checkpoints = append(r.checkpoints, checkpoint)
		room.AddObject(checkpoint)
	}
	r.placePassages()
	for _, kind := range enemyKinds {
		for _, mark := range room.Map().GetMarks(kind.Cell) {
			enemy := newActor(markID(room.Map(), "enemy", mark), kind.Name, kind, room.Clock())
			enemy.brain = &brain{homeX: mark.Center.X, homeY: mark.Center.Y}
			if kind.Boss != nil {
				hall := r.hall()
				enemy.brain.within = &hall
			}
			enemy.dir = math.Pi / 2
			enemy.live(mark.Center.X, mark.Center.Y)
			r.place(enemy)
			enemy.publish(nil)
			r.actors = append(r.actors, enemy)
			r.enemyIDs[enemy.GetID()] = true
			room.AddObject(enemy)
		}
	}
	if scriptOnly := slices.DeleteFunc(slices.Clone(r.actors), func(a *Actor) bool { return !a.kind.ScriptOnly }); len(scriptOnly) > 0 {
		r.paths = r.newPaths(scriptOnly)
	}
	r.placeItems()
	r.placeNPCs(npcEntries[room.Map().GetType()])
	return r
}

// NewPlayer returns the hero of a join, with what was saved for its player: at its checkpoint, or at the
// start of the map before it has one here. One that comes from another zone has with it what it had there, and one
// that came through a passage is beside that.
func (r *rules) NewPlayer(join engine.Join) game_objects.GameObject {
	r.readFallen() // The room may not have ticked since a boss fell in another zone
	hero := newActor(join.PlayerID, join.Name, Hero, r.room.Clock())
	hero.intn = r.room.Intn
	hero.username, hero.account = join.Username, join.Account
	hero.dir, hero.aim = math.Pi/2, math.Pi/2
	saved := r.readSaved(join.Saved)
	hero.checkpoint, hero.fires = r.savedCheckpoint(saved), r.savedFires(saved)
	hero.xp, hero.spent, hero.ranks = saved.XP, saved.Attributes.spent(), saved.Skills.ranks()
	hero.slots = readSlots(saved.Slots)
	hero.facts = saved.Facts
	// The cooldowns that ran as it left. A hero that comes from another zone has its cooldowns in its luggage (see unpack)
	if join.Keepsake != nil {
		if left, ok := join.Keepsake.What.(cooldownsLeft); ok {
			hero.goOnCoolingDown(left, join.KeptFor)
		}
	}
	hero.live(r.spawnPlace(hero))
	if join.Arrival != nil {
		if x, y, exists := r.arrivalPlace(hero, join.Arrival.Passage); exists {
			hero.live(x, y)
			hero.onPassage = true
		}
		if had, ok := join.Arrival.Luggage.(luggage); ok {
			hero.unpack(had)
		}
	}
	r.giveBack(hero, saved)
	hero.goal = r.goal()
	// Such as one that the account has just got, or whose player has another name now
	hero.hasChanged = join.Saved != nil && saved.Username != savedName(hero)
	r.place(hero)
	hero.publish(r.items)
	r.actors = append(r.actors, hero)
	return hero
}

// PlayerLeft takes out the hero of a player that left, with what it holds. In a training room, that stays where it
// was. It returns the cooldowns that still run.
func (r *rules) PlayerLeft(playerID string) *engine.Keepsake {
	i := slices.IndexFunc(r.actors, func(a *Actor) bool { return a.GetID() == playerID })
	if i < 0 {
		return nil
	}
	hero := r.actors[i]
	if r.room.Options().Training {
		r.dropAll(hero)
	} else {
		r.keepUnsaved(hero)
		r.putAway(hero)
	}
	hero.dropUnsettled()
	r.places.Remove(hero)
	r.actors = slices.Delete(r.actors, i, i+1)
	return hero.cooldownsLeft().keepsake()
}

// Controls reports whether object is a hero or an enemy that is not script-only. Only a training step and
// the room's enemy controller can name an enemy: the inputs of a player always go to its own hero.
func (r *rules) Controls(object game_objects.GameObject) bool {
	a, ok := object.(*Actor)
	return ok && !a.kind.ScriptOnly
}

// blow is what is due in a tick from an actor: a part of its attack or, if bolt is set, the flight of a bolt
// that it shot. The attack goes with it, so that nothing that a hero does with its weapon in this tick changes it.
type blow struct {
	by     *Actor
	attack *Attack
	bolt   *Bolt
}

// AfterTick moves the world on: the dead whose time has come return, everyone moves, gates open, and then the blows
// are settled whose hold has passed, the bolts fly, the blows fall that are due, and heroes taunt. Nobody dies before all
// of them have, so two actors can kill each other.
func (r *rules) AfterTick([]game_objects.GameObject) engine.TickResult {
	now := r.room.Clock().Now()
	step := now.Sub(r.lastTick).Seconds()
	r.lastTick = now

	r.readFallen()
	r.NoteChanges()
	var blows, taunts []blow
	if r.paths != nil {
		r.shareSides()
	}
	for _, a := range r.actors {
		if a.brain == nil {
			a.acknowledge()
		}
		if a.dead {
			r.returnToLife(a, now)
			a.fromX, a.fromY = a.x, a.y
			continue
		}
		a.fromX, a.fromY = a.x, a.y
		steerX, steerY := 0.0, 0.0
		if a.brain != nil {
			steerX, steerY = r.decide(a, step)
			a.noteEngaged()
		} else {
			steerX, steerY = a.steer()
		}
		attack := a.attack()
		if a.advanceSwing() {
			if attack.Mechanic == MechanicTaunt {
				taunts = append(taunts, blow{by: a, attack: attack})
			} else {
				blows = append(blows, blow{by: a, attack: attack})
			}
		}
		a.advanceAct()
		if a.brain == nil {
			a.noteFree()
			a.forgetDefences()
			if a.doing == "" {
				r.applyItemAction(a)
			}
		}
		a.startPressed()
		a.updateGuard()
		r.move(a, steerX, steerY, step)
		if a.brain == nil {
			r.touchCheckpoint(a)
			r.converse(a)
			r.beginTravel(a)
		}
	}

	r.pullLevers()
	if r.paths != nil {
		r.searchWays()
	}

	var result engine.TickResult
	result.Events = slices.Concat(r.settleHeld(), r.fall(blows, step), r.challenge(taunts), r.bury())
	result.Departures = r.departures()
	goal := r.goal()
	for _, a := range r.actors {
		if a.brain == nil {
			a.goal = goal
			a.travels.isHunted = r.isHunted(a)
		}
		if a.publish(r.items) {
			result.Updated = append(result.Updated, a)
		}
	}
	for _, b := range r.bolts {
		result.Updated = append(result.Updated, b)
	}
	for _, item := range r.items {
		if item.changed {
			item.changed = false
			result.Updated = append(result.Updated, item)
		}
	}
	for _, gate := range r.gates {
		if gate.changed {
			gate.changed = false
			result.Updated = append(result.Updated, gate)
		}
	}
	return result
}

// fall lets the bolts fly for step seconds and the blows fall, one after the other, in the order in which
// their attackers came to the room: so a guard meets the second with what the first has left. The bolts of one
// attacker come in the order in which it shot them, and before its blow. Those of heroes that have left are first.
func (r *rules) fall(blows []blow, step float64) []*game_objects.GameEvent {
	due := make([]blow, 0, len(r.bolts)+len(blows))
	for _, b := range r.bolts {
		due = append(due, blow{by: b.shooter, bolt: b})
	}
	due = append(due, blows...)
	if len(r.bolts) > 0 && len(due) > 1 {
		turns := make(map[*Actor]int, len(r.actors))
		for i, a := range r.actors {
			turns[a] = i + 1
		}
		slices.SortStableFunc(due, func(a, b blow) int { return cmp.Compare(turns[a.by], turns[b.by]) })
	}
	var events []*game_objects.GameEvent
	for _, b := range due {
		if b.bolt != nil {
			events = append(events, r.fly(b.bolt, step)...)
		} else {
			events = append(events, r.strike(b.by, b.attack)...)
		}
	}
	return events
}

// move walks an actor for step seconds in a direction. It stands still while it attacks, recovers from a
// roll or is staggered, but for a charge and the roll itself.
func (r *rules) move(a *Actor, steerX, steerY, step float64) {
	if a.doing == SwingStrike {
		r.charge(a, step)
		return
	}
	if a.rollLeftPx > 0 {
		r.roll(a, step)
		return
	}
	if a.doing != "" {
		steerX, steerY = 0, 0
	}
	a.dx, a.dy = steerX*a.speed(), steerY*a.speed()
	moveX, moveY := a.dx*step, a.dy*step
	if a.brain != nil {
		apartX, apartY := r.apart(a)
		moveX, moveY = moveX+apartX, moveY+apartY
	}
	if moveX == 0 && moveY == 0 {
		return
	}
	r.slide(a, moveX, moveY, step)
}

// slide moves an actor by (moveX, moveY) in step seconds, along the walls that are in its way.
func (r *rules) slide(a *Actor, moveX, moveY, step float64) {
	x, y := r.solids.Slide(a.x, a.y, a.kind.RadiusPx, moveX, moveY)
	// Clients go on moving the actor by its velocity: into a wall it has none
	if step > 0 && a.dx != 0 && math.Abs(x-a.x) < 1e-6 {
		a.dx = 0
	}
	if step > 0 && a.dy != 0 && math.Abs(y-a.y) < 1e-6 {
		a.dy = 0
	}
	if keptX, keptY := r.keepInHall(a, x, y); keptX != x || keptY != y {
		if keptX != x {
			a.dx = 0
		}
		if keptY != y {
			a.dy = 0
		}
		x, y = keptX, keptY
	}
	a.x, a.y = x, y
	r.place(a)
}

// charge moves an actor in its charge for step seconds: straight on, through everybody, and no further
// than the first wall, which ends the charge, as the edge of its hall does for a boss.
func (r *rules) charge(a *Actor, step float64) {
	attack := a.attack()
	distance := min(attack.ChargeSpeedPxPerSec*step, a.chargeLeftPx)
	wayX, wayY := math.Cos(a.dir), math.Sin(a.dir)
	x, y, free := r.travel(a.x, a.y, a.kind.RadiusPx, wayX*distance, wayY*distance)
	if keptX, keptY := r.keepInHall(a, x, y); keptX != x || keptY != y {
		x, y, free = keptX, keptY, false
	}
	a.chargeLeftPx -= distance
	if !free || a.chargeLeftPx < 1e-6 {
		a.chargeLeftPx = 0
	}
	// Clients go on moving the actor by its velocity: at the end of the charge it has none
	a.dx, a.dy = 0, 0
	if a.chargeLeftPx > 0 {
		a.dx, a.dy = wayX*attack.ChargeSpeedPxPerSec, wayY*attack.ChargeSpeedPxPerSec
	}
	a.chargeFromX, a.chargeFromY = a.x, a.y
	a.x, a.y = x, y
	r.place(a)
}

// travel moves something round straight on by (moveX, moveY) and returns where it ends: there, or where
// it touches the first wall. free is whether no wall was in the way.
func (r *rules) travel(x, y, radius, moveX, moveY float64) (endX, endY float64, free bool) {
	// In steps shorter than the radius nothing is passed through
	steps := max(1, int(math.Ceil(math.Hypot(moveX, moveY)/(radius/2))))
	for i := range steps {
		from, to := float64(i)/float64(steps), float64(i+1)/float64(steps)
		if !r.solids.Overlaps(x+moveX*to, y+moveY*to, radius) {
			continue
		}
		for range 20 { // Halvings, to far less than a pixel
			if middle := (from + to) / 2; r.solids.Overlaps(x+moveX*middle, y+moveY*middle, radius) {
				to = middle
			} else {
				from = middle
			}
		}
		return x + moveX*from, y + moveY*from, false
	}
	return x + moveX, y + moveY, true
}

// touchesAt reports whether something round that goes straight from one point to another touches an
// actor on its way, and which part of the way it has gone then, from 0 to 1. What it touches at the
// start, but goes away from, is not in its way.
func touchesAt(fromX, fromY, toX, toY, radius float64, other *Actor) (float64, bool) {
	moveX, moveY := toX-fromX, toY-fromY
	offX, offY := other.x-fromX, other.y-fromY
	ahead := offX*moveX + offY*moveY
	reach := radius + other.kind.RadiusPx
	apart := offX*offX + offY*offY - reach*reach
	if ahead < 0 {
		return 0, false
	}
	if apart <= 0 {
		return 0, true
	}
	// The first solution of |off - at*move| = reach
	length := moveX*moveX + moveY*moveY
	root := ahead*ahead - length*apart
	if length == 0 || root < 0 {
		return 0, false
	}
	at := (ahead - math.Sqrt(root)) / length
	return at, at <= 1
}

// apart returns how far an enemy moves away from the other enemies that it stands in, so that a group
// that chases one hero does not become a single spot. Heroes walk through everybody.
func (r *rules) apart(a *Actor) (float64, float64) {
	var x, y float64
	for _, other := range r.actorsNear(a.x, a.y, a.kind.RadiusPx) {
		if other == a || other.dead || other.brain == nil {
			continue
		}
		offX, offY := a.x-other.x, a.y-other.y
		overlap := a.kind.RadiusPx + other.kind.RadiusPx - math.Hypot(offX, offY)
		if overlap <= 0 {
			continue
		}
		wayX, wayY := unit(offX, offY)
		if wayX == 0 && wayY == 0 {
			// In the same place: the IDs say who goes which way
			wayX = 1
			if a.GetID() < other.GetID() {
				wayX = -1
			}
		}
		x += wayX * overlap / 2
		y += wayY * overlap / 2
	}
	return x, y
}

// strike lets the blow of an actor fall, by the mechanic of its attack.
func (r *rules) strike(a *Actor, attack *Attack) []*game_objects.GameEvent {
	switch attack.Mechanic {
	case MechanicShot:
		return r.loose(a, attack)
	case MechanicCharge:
		return r.trample(a, attack)
	case MechanicChain:
		return r.chain(a, attack)
	default:
		return r.sweep(a, attack)
	}
}

// sweep reaches everyone that the sweep of an actor touches and that no wall hides.
func (r *rules) sweep(a *Actor, attack *Attack) []*game_objects.GameEvent {
	var events []*game_objects.GameEvent
	for _, other := range r.actorsNear(a.x, a.y, a.kind.RadiusPx+attack.ReachPx) {
		if other.dead || !a.canHarm(other) || !a.strikesAt(other, attack) || r.solids.Blocks(a.x, a.y, other.x, other.y) {
			continue
		}
		events = append(events, r.land(a, other, attack, a.x, a.y)...)
	}
	return events
}

// trample reaches everyone in the way that a charging actor has gone in this tick. That is settled once
// for each in a charge, as it first touches them: whoever evades it then is not hurt by the rest of it.
func (r *rules) trample(a *Actor, attack *Attack) []*game_objects.GameEvent {
	var events []*game_objects.GameEvent
	for _, other := range r.actorsAlong(a.chargeFromX, a.chargeFromY, a.x, a.y, a.kind.RadiusPx) {
		if other.dead || !a.canHarm(other) || slices.Contains(a.trampled, other) {
			continue
		}
		if _, touches := touchesAt(a.chargeFromX, a.chargeFromY, a.x, a.y, a.kind.RadiusPx, other); touches {
			a.trampled = append(a.trampled, other)
			// From before this tick: by now it may be past the other
			events = append(events, r.land(a, other, attack, a.chargeFromX, a.chargeFromY)...)
		}
	}
	return events
}

// harm takes the damage of an attack that came from (fromX, fromY) from another actor and returns the
// hit, or nothing if a blow of the same tick has killed it.
func (r *rules) harm(a, other *Actor, damage int, fromX, fromY float64) []*game_objects.GameEvent {
	damage = min(damage, other.health)
	if damage == 0 {
		return nil
	}
	other.health -= damage
	other.endTalk()
	a.stats.damage += damage
	if !slices.Contains(other.harmedBy, a.GetID()) {
		other.harmedBy = append(other.harmedBy, a.GetID())
	}
	if other.brain != nil && other.kind.Boss == nil && other.brain.target == nil && !a.dead && r.isActor(a) {
		// Struck from behind or from afar, it turns on who did it, and goes where the attack came from. A boss knows of
		// everybody in its hall, and lets the others be
		other.brain.pursue(a)
		other.brain.seenX, other.brain.seenY = fromX, fromY
		other.brain.seenAt = r.room.Clock().Now()
	}
	return []*game_objects.GameEvent{r.event(EventActorHit, map[string]interface{}{
		"objectID": other.GetID(), "attackerID": a.GetID(), "damage": damage, "x": other.x, "y": other.y,
	})}
}

// bury ends the life of those without health and counts it: everyone who harmed one has killed it. The experience
// of an enemy goes to each of them and to all heroes here that live on, but to nobody in a training room. A boss gives it,
// and its item, only the first time in the life of the world, and says its last words.
func (r *rules) bury() []*game_objects.GameEvent {
	var events []*game_objects.GameEvent
	for _, a := range r.actors {
		if a.dead || a.health > 0 {
			continue
		}
		a.die()
		a.stats.deaths++
		gives := a.brain != nil && !r.isTraining
		var words []*game_objects.GameEvent
		if a.kind.Boss != nil {
			hadFallen := r.hasFallen(a.kind.ID)
			if !r.leaveItem(a) {
				gives = false
			}
			if !hadFallen {
				words = r.speakLast(a)
			}
		}
		for _, killer := range r.actors {
			hasKilled := slices.Contains(a.harmedBy, killer.GetID())
			if hasKilled {
				killer.stats.kills++
			}
			// Who dies in this tick has no health any more, buried or not
			if gives && killer.brain == nil && (hasKilled || killer.health > 0) {
				killer.gain(a.kind.XP)
			}
		}
		if a.brain != nil {
			a.brain.pursue(nil)
			r.enemyDeaths++
		} else {
			r.room.ReportDeath(a.GetID(), "")
		}
		events = append(events, r.event(EventActorDied, map[string]interface{}{
			"objectID": a.GetID(), "killerIDs": slices.Clone(a.harmedBy), "x": a.x, "y": a.y,
		}))
		events = append(events, words...)
	}
	r.openBossGates()
	return events
}

// isDue reports whether an actor has been dead for its time.
func (r *rules) isDue(a *Actor, now time.Time) bool {
	options := r.room.Options()
	return !options.NoRespawn && (now.Sub(a.diedAt) >= a.kind.Respawn || options.InstantRespawn)
}

// returnToLife brings back an actor that has been dead for its time: a hero at its checkpoint, an
// enemy at its home. A hero whose checkpoint is in another zone goes there (see departures). A boss comes back in a
// training room only: elsewhere it is dead until the world has slept, and then a new room has it.
func (r *rules) returnToLife(a *Actor, now time.Time) {
	if !r.isDue(a, now) || a.brain == nil && r.homeZone(a) != r.room.Map().GetType() {
		return
	}
	if a.kind.Boss != nil && !r.isTraining {
		return
	}
	if a.brain != nil {
		a.live(a.brain.homeX, a.brain.homeY)
	} else {
		a.live(r.spawnPlace(a))
	}
	r.place(a)
}

// touchCheckpoint makes the checkpoint that a hero is at the one where it comes back to life, and one of those to which it
// can travel. For one that is about to leave for a fire in another zone, that stays its checkpoint.
func (r *rules) touchCheckpoint(hero *Actor) {
	if hero.travels.isLeaving {
		return
	}
	touched := hero.checkpoint
	for _, checkpoint := range r.checkpoints {
		if hero.isBeside(checkpoint) {
			touched = checkpoint
			hero.touchFire(fireOf(checkpoint))
		}
	}
	if touched != hero.checkpoint {
		hero.checkpoint = touched
		hero.hasChanged = true
	}
}

// spawnPlace returns where a hero comes to life: at its checkpoint or, before it has one on this map, at the
// start of the map.
func (r *rules) spawnPlace(hero *Actor) (float64, float64) {
	start := r.room.Map().GetRespawnLocations()[0]
	x, y := start.X, start.Y
	if hero.checkpoint != nil && hero.checkpoint.zone == r.room.Map().GetType() {
		x, y = hero.checkpoint.x, hero.checkpoint.y
	}
	return r.freePlace(hero, x, y)
}

// freePlace returns the first free place for a hero in rings around a place, or that place if there is none.
func (r *rules) freePlace(hero *Actor, x, y float64) (float64, float64) {
	const rings, places = 3, 8
	for i := range rings * places {
		distance := SpawnSpacingPx * float64(1+i/places)
		angle := 2 * math.Pi * float64(i%places) / places
		placeX, placeY := x+distance*math.Cos(angle), y+distance*math.Sin(angle)
		if r.isFree(hero, placeX, placeY) && !r.solids.Blocks(x, y, placeX, placeY) {
			return placeX, placeY
		}
	}
	return x, y
}

// isFree reports whether a hero can come to life at a place without standing in a wall or in somebody.
func (r *rules) isFree(hero *Actor, x, y float64) bool {
	if r.solids.Overlaps(x, y, hero.kind.RadiusPx) {
		return false
	}
	return !slices.ContainsFunc(r.actorsNear(x, y, hero.kind.RadiusPx), func(other *Actor) bool {
		return other != hero && !other.dead && other.distanceTo(x, y) < hero.kind.RadiusPx+other.kind.RadiusPx
	})
}

// place tells the grid where an actor is now.
func (r *rules) place(a *Actor) {
	r.places.Set(a, geo.BoxAround(a.x, a.y, a.kind.RadiusPx))
}

// actorsNear returns the actors, dead ones too, that may be within reach of a place, in the order they
// first came.
func (r *rules) actorsNear(x, y, reach float64) []*Actor {
	return r.places.Near(geo.BoxAround(x, y, reach))
}

// actorsAlong returns the actors, dead ones too, that something round may touch on its way from one
// point to another, in the order they first came.
func (r *rules) actorsAlong(fromX, fromY, toX, toY, radius float64) []*Actor {
	return r.places.Near(geo.Box{
		Left: min(fromX, toX), Top: min(fromY, toY), Right: max(fromX, toX), Bottom: max(fromY, toY),
	}.Grow(radius))
}

// isActor reports whether an actor is still in the room.
func (r *rules) isActor(a *Actor) bool {
	return slices.Contains(r.actors, a)
}

// AfterEvent does nothing: the rules count where things happen.
func (r *rules) AfterEvent(*game_objects.GameEvent) {}

// Reset puts the enemies back to their homes and the heroes, in the order they joined, to the start of
// the map, all alive and without items, experience, points of either kind or facts, and all items to where the map has
// them, also those of players that are away. It takes away what bosses have left and heroes got as rewards, removes the
// bolts, closes the gates, and sets all counts to 0.
func (r *rules) Reset() {
	for _, b := range r.bolts {
		r.room.RemoveObject(b.GetID())
	}
	r.bolts, r.boltsLoosed = nil, 0
	r.enemyDeaths = 0
	r.lastTick = r.room.Clock().Now()
	r.takeNotOfMap()
	for _, item := range r.items {
		item.lie(item.homeX, item.homeY)
	}
	r.placeItems()
	r.zoneChanged = true
	r.raiders, r.left = nil, nil
	r.setGates(func(*Gate) bool { return false })
	// Nobody is in the way of those placed before them
	for _, a := range r.actors {
		a.dead = true
		a.dir, a.aim = math.Pi/2, math.Pi/2
		a.stats = actorStats{}
		a.checkpoint, a.fires = nil, nil
		a.travels = travels{}
		a.hasChanged = true
	}
	for _, a := range r.actors {
		if a.brain != nil {
			a.endControl()
			a.brain.pursue(nil)
			// Else an episode would depend on the one before it
			a.brain.searchedAt = time.Time{}
			a.live(a.brain.homeX, a.brain.homeY)
		} else {
			a.held, a.equipped, a.itemAction, a.guardHeld = nil, nil, nil, false
			a.xp, a.hasMovedPoints = 0, false
			clear(a.spent)
			clear(a.ranks)
			a.slots = hotbar{}
			a.facts = nil
			a.cooldowns = nil
			a.guardPressedAt, a.guardBroken = time.Time{}, false
			a.forgetNumbers() // Its player holds nothing any more
			a.goal = r.goal()
			a.live(r.spawnPlace(a))
		}
		r.place(a)
		a.publish(r.items)
	}
}

// IsPublicEvent reports whether clients get events of a type.
func (r *rules) IsPublicEvent(eventType game_objects.EventType) bool {
	return eventType == EventActorHit || eventType == EventActorDefended || eventType == EventActorDied ||
		eventType == EventActorTaunted || eventType == EventExploded || eventType == EventChained ||
		eventType == EventActorSpoke
}

// RoomState returns the RoomState.
func (r *rules) RoomState() any {
	return RoomState{TotalKills: r.enemyDeaths}
}

// Stats returns the statistics of each hero and enemy.
func (r *rules) Stats() map[string]engine.Stats {
	all := make(map[string]engine.Stats)
	for _, a := range r.actors {
		all[a.GetID()] = engine.Stats{
			"kills": float64(a.stats.kills), "deaths": float64(a.stats.deaths), "damage": float64(a.stats.damage),
		}
	}
	return all
}

// ViewArea returns the square around the hero of a player with what its screen shows, with a margin: the client
// keeps the hero in the middle of the screen, also at an edge of the map (see frontend/public/Camera.js). In the hall of a
// boss it has all of that too.
func (r *rules) ViewArea(playerID string) *geo.Box {
	i := slices.IndexFunc(r.actors, func(a *Actor) bool { return a.GetID() == playerID })
	if i < 0 {
		return nil
	}
	x, y := r.actors[i].x, r.actors[i].y
	area := r.hallAround(geo.BoxAround(x, y, viewReachPx), x, y)
	return &area
}

// EpisodeOver reports whether as many enemies have died as the room's MaxKills.
func (r *rules) EpisodeOver() bool {
	maxKills := r.room.Options().MaxKills
	return maxKills > 0 && r.enemyDeaths >= maxKills
}
