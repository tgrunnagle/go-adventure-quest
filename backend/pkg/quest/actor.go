package quest

import (
	"math"
	"slices"
	"time"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_maps"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
	"go-ws-server/pkg/engine/types"
)

// Actor is a hero or an enemy. The rules move all actors after a tick, in rules.AfterTick: an actor by
// itself only notes its inputs. All its fields are guarded by the simulation lock of
// the room; what clients get is the state of the base object, which publish writes.
type Actor struct {
	*game_objects.BaseGameObject
	kind Kind
	// username and account are those of the player of a hero (see engine.Join), and empty for an enemy. No client
	// gets the account
	username, account string
	// brain is the script of an enemy and what it knows, and is nil for a hero
	brain *brain

	x, y, dx, dy float64
	// dir is where the actor looks and strikes, in radians
	dir float64
	// aim is where the inputs point. An actor that follows them looks there except while it attacks, rolls or is
	// staggered, so that a blow can be dodged
	aim    float64
	health int
	// staminaLeft is the stamina that the actor has until staminaBackFrom. From then on it comes back, for a hero
	// only while its guard is down (see stamina)
	staminaLeft     float64
	staminaBackFrom time.Time
	// manaLeft is the mana that a hero had at manaAt. It comes back all the time since then (see mana)
	manaLeft float64
	manaAt   time.Time
	// guardHeld is whether the button of the guard is down, and guardUp whether the guard is up (see
	// updateGuard)
	guardHeld, guardUp bool
	// guardHeldFrom is since when the button is held, and guardFrom since when the guard is up
	guardHeldFrom, guardFrom time.Time
	// guardBroken is that a blow has broken the guard and its player has not touched the button since
	guardBroken bool
	// guardPressedAt is when its button was last pressed
	guardPressedAt time.Time

	// Of a hero (see hold.go). delays are how late its inputs came, of which inputs is the number. unsettled are the
	// blows that have touched it and are not settled, in the order in which they fell, and defences is what it did
	// meanwhile. freeFrom is since when it could begin a roll or raise its guard, or zero if it cannot
	delays    []inputDelay
	inputs    int
	unsettled []*contact
	defences  defences
	freeFrom  time.Time

	// ack is what the player of a hero is told of its inputs
	ack inputAck

	// held are the movement keys that are down, in the order they were pressed
	held []string
	// pressed is the last press of an attack, a skill or a roll, if that has not begun
	pressed *press

	// equipped is the item that a hero fights with, or nil for the default weapon, and itemAction what it
	// wants to do with an item as soon as it neither attacks nor rolls
	equipped   *Item
	itemAction *itemAction
	// talk is the conversation that a hero is in, or nil, and talksTo the ID of the NPC with whom it wants to begin one
	// in the next tick (see npcs.go)
	talk    *conversation
	talksTo string
	// answered is the ID of the choice that it has made since the last tick, or "", and leavesTalk whether it has left the
	// conversation since
	answered   string
	leavesTalk bool
	// facts are the IDs of what a hero remembers of conversations, in the order in which it got them
	facts []string
	// goal is where the main quest leads a hero next, or "" in a training room
	goal string
	// intn draws a number in [0, n) from the random source of the room, for a hero (engine.Room.Intn)
	intn func(n int) int
	// begun is the attack that a hero began last, with the numbers that it had then, its damage among them
	begun *Attack
	// cooldowns are when active skills of a hero can start again, by their places in the file (see active.go)
	cooldowns map[int]time.Time

	// doing is the one thing that keeps the actor busy, until doingUntil: a part of an attack (SwingWindup,
	// SwingStrike or SwingRecovery) or of a roll (ActRoll or ActRecover), a stagger (ActStagger), or "". What
	// clients get of it is swing and act
	doing      string
	doingUntil time.Time
	// attackFrom is when the pause of an enemy is over (see pause)
	attackFrom time.Time
	// rollX and rollY are the direction of a roll, and rollLeftPx is how far it still goes
	rollX, rollY, rollLeftPx float64
	// chargeLeftPx is how far a charge still goes, chargeFromX and chargeFromY are where it was before
	// this tick, and trampled is whom it has touched
	chargeLeftPx             float64
	chargeFromX, chargeFromY float64
	trampled                 []*Actor
	// slowUntil is when the slow of an enemy ends, or zero without one (see slow.go)
	slowUntil time.Time

	// diedAt is when the actor died, if it is dead
	dead   bool
	diedAt time.Time
	// harmedBy are the IDs of those that harmed it since it came to life, in the order they first did
	harmedBy []string

	// checkpoint is where a hero comes back to life, or nil for the start of the world. It may be in another zone
	checkpoint *Checkpoint
	// fires are all checkpoints that a hero has touched, also in other zones, in the order in which it first did. Its
	// checkpoint is among them
	fires []fire
	// travels are those between its fires (see travel.go)
	travels travels
	// xp is the experience of a hero in all, from which its level follows (see progression.go)
	xp int
	// spent are the attribute points of a hero that it has spent, by the places of the attributes in the file, and
	// ranks its skill points by those of the skills. hasMovedPoints is whether it has moved any since the last tick (see
	// attributes.go and skills.go)
	spent, ranks   []int
	hasMovedPoints bool
	// slots are where its player uses its active skills from (see hotbar.go). A change of them counts as a moved point
	slots hotbar
	// fromX and fromY are where the actor was before it moved in this tick
	fromX, fromY float64
	// onPassage is whether a hero has come through a passage and not been off all of them since
	onPassage bool
	// hasChanged is whether what is saved of a hero has changed since the last Save
	hasChanged bool
	stats      actorStats

	clock game_objects.Clock
}

// actorStats are the statistics of an actor since the last reset.
type actorStats struct {
	kills, deaths, damage int
}

func newActor(id, name string, kind Kind, clock game_objects.Clock) *Actor {
	a := &Actor{BaseGameObject: game_objects.NewBaseGameObject(id, kind.ObjectType), kind: kind, clock: clock}
	a.SetStates(map[string]interface{}{
		constants.StateID:     id,
		constants.StateName:   name,
		constants.StateRadius: kind.RadiusPx,
		StateFaction:          string(kind.Faction),
	})
	if kind.ObjectType == ObjectTypeEnemy {
		a.SetState(StateKind, kind.ID)
	}
	return a
}

// weapon returns what a hero fights with.
func (a *Actor) weapon() *Weapon {
	if a.equipped != nil {
		return a.equipped.weapon
	}
	return defaultWeapon
}

// numbers are those of an actor that can change while it plays.
type numbers struct {
	maxHealth, maxStamina, maxMana int
	// damagePercent is what a hero does in percent of the damage that its weapon draws. An enemy does that of its attack
	damagePercent int
	// staminaPerDamage is what a blow that it blocks costs for each point of its damage
	staminaPerDamage float64
	// manaPerSec is how much mana comes back in a second. Enemies have none
	manaPerSec float64
}

// numbers returns the numbers of the actor as they are now. Whatever makes a hero better than its kind and its weapon
// belongs here or, for its active skills, in use, and the rules read these numbers nowhere else.
func (a *Actor) numbers() numbers {
	n := numbers{
		maxHealth: a.kind.MaxHealth, maxStamina: a.kind.Stamina.Max,
		staminaPerDamage: a.kind.Guard.StaminaPerDamage,
	}
	if a.brain == nil {
		n.maxMana = levels.Mana.Max
		levels.improve(&n, a.spent, a.ranks, a.weapon().AttackSet)
	}
	return n
}

// attack returns the attack of the actor: that of its kind for an enemy, for a boss the one that it chose last, and for a
// hero the one that it is in, or else that of its weapon. The latter has the times of the next strike, but no damage, which
// is drawn as it begins (see startPressed).
func (a *Actor) attack() *Attack {
	switch {
	case a.kind.Boss != nil && a.brain.boss.chosen != nil:
		return a.brain.boss.chosen
	case a.kind.Boss != nil:
		return &a.kind.Boss.Attacks[0]
	case a.brain != nil:
		return &a.kind.Attack
	case a.swing() != "" && a.begun != nil:
		return a.begun
	default:
		return &a.weapon().Primary
	}
}

// drawDamage draws the damage of an attack of a hero from the range of its weapon. percent is that of a skill, or 100 for a
// strike. It multiplies with what the attributes and the passive skills of the hero give, and the result is rounded once, as in
// percentOf.
func (a *Actor) drawDamage(percent int) int {
	damage := a.weapon().Damage
	drawn := damage.Min + a.intn(damage.Max-damage.Min+1)
	return (drawn*a.numbers().damagePercent*percent + 5000) / 10000
}

// begin starts the wind-up of an attack, which for a boss is the one that it chose last. From here on nothing changes
// what its blow does.
func (a *Actor) begin(attack Attack) {
	if a.brain == nil {
		a.begun = &attack
	}
	a.doing = SwingWindup
	a.doingUntil = a.clock.Now().Add(attack.Windup)
}

// live puts the actor at a place, unharmed, rested and doing nothing. Keys that are held stay held, and so does
// the button of the guard.
func (a *Actor) live(x, y float64) {
	a.x, a.y, a.dx, a.dy = x, y, 0, 0
	full := a.numbers()
	a.health, a.staminaLeft = full.maxHealth, float64(full.maxStamina)
	a.setMana(float64(full.maxMana))
	a.dead = false
	a.slowUntil = time.Time{}
	a.stop()
	if a.brain != nil {
		a.brain.wasEngaged = false
		a.brain.boss = bossBrain{}
		a.brain.tauntedUntil = time.Time{}
	}
	a.harmedBy = nil
	a.endTalk()
}

// die ends the actor's life now.
func (a *Actor) die() {
	a.dead = true
	a.diedAt = a.clock.Now()
	a.health = 0
	a.dx, a.dy = 0, 0
	a.slowUntil = time.Time{}
	a.stop()
	a.endTalk()
	a.itemAction = nil
	a.travels.to, a.travels.isLeaving = "", false
}

// stop ends an attack, a roll or a stagger, lowers the guard, and forgets the press of an attack, a skill or
// a roll and the blows that are not settled.
func (a *Actor) stop() {
	a.lowerGuard()
	a.doing, a.rollLeftPx, a.pressed = "", 0, nil
	a.dropUnsettled()
	a.defences, a.freeFrom = defences{}, time.Time{}
}

// swing returns the part of an attack that the actor is in, or "".
func (a *Actor) swing() string {
	if a.act() != "" {
		return ""
	}
	return a.doing
}

// act returns what the actor does besides an attack: the part of a roll that it is in, a stagger, or holding up
// its guard, or "".
func (a *Actor) act() string {
	if a.doing == ActRoll || a.doing == ActRecover || a.doing == ActStagger {
		return a.doing
	}
	if a.guardUp {
		return ActGuard
	}
	return ""
}

// publish writes what clients get of the actor, and reports whether that changed. items are those of its room.
func (a *Actor) publish(items []*Item) bool {
	checkpoint := ""
	if a.checkpoint != nil {
		checkpoint = a.checkpoint.GetID()
	}
	full := a.numbers()
	next := map[string]interface{}{
		constants.StateX:      a.x,
		constants.StateY:      a.y,
		constants.StateDx:     a.dx,
		constants.StateDy:     a.dy,
		constants.StateDir:    a.dir,
		constants.StateHealth: a.health,
		StateMaxHealth:        full.maxHealth,
		constants.StateDead:   a.dead,
		StateSwing:            a.swing(),
		StateAct:              a.act(),
		StateEndMs:            a.endMs(),
		StatePartMs:           a.partMs(),
	}
	if a.brain == nil {
		next[StateKills] = a.stats.kills
		next[StateMana], next[StateMaxMana] = a.shownMana(), full.maxMana
		next[StateUsedSkill], next[StateCooldowns] = a.usedSkill(), a.cooldownsText()
		next[StateLevel], next[StateXP] = levels.level(a.xp), a.xp
		next[StateAttributes], next[StateSkills] = a.attributesText(), a.skillsText()
		next[StateBar] = a.slotsText()
		next[StateTimes] = a.timesText(items)
		next[StateTalk] = a.talkText()
		if a.goal != "" {
			next[StateGoal] = a.goal
		}
		next[StateCheckpoint] = checkpoint
		next[StateFires] = a.firesText()
		next[StateHunted] = a.travels.isHunted
		next[StateWeapon] = a.weapon().ID
		next[StateEquipped] = ""
		if a.equipped != nil {
			next[StateEquipped] = a.equipped.GetID()
		}
		next[StateAck], next[StateAckMs] = a.ack.shown, a.ack.shownAtMs
		next[StateWait] = a.waiting()
	} else {
		next[StateEngaged] = a.brain.target != nil
		next[StateControlled] = a.followsInputs()
		next[StateSlow] = a.slowMs()
	}
	if a.kind.Boss != nil {
		next[StateAttack] = ""
		if a.swing() != "" {
			next[StateAttack] = string(a.attack().Mechanic)
		}
	}
	if a.kind.Stamina != (Stamina{}) {
		next[StateStamina], next[StateMaxStamina] = a.shownStamina(), full.maxStamina
	}
	changed := false
	for key, value := range next {
		if old, exists := a.GetStateValue(key); !exists || old != value {
			changed = true
		}
	}
	if changed {
		a.SetStates(next)
	}
	return changed
}

// GetBoundingShape returns the circle that the actor takes up.
func (a *Actor) GetBoundingShape() geo.Shape {
	return geo.NewCircle(geo.NewPoint(a.x, a.y), a.kind.RadiusPx)
}

// GetEventTypes returns the inputs, which heroes and enemies take alike.
func (a *Actor) GetEventTypes() []game_objects.EventType {
	return []game_objects.EventType{EventMoveInput, EventTurnInput, EventAttackInput, EventInputReleased, EventItemInput, EventDodgeInput, EventGuardInput, EventAttributeInput, EventSkillInput, EventUseSkillInput, EventAssignInput, EventTalkInput, EventTravelInput}
}

// Handle notes an input of the hero's player, or of whoever controls the enemy, or does it at once. It shows in the
// next tick.
func (a *Actor) Handle(event *game_objects.GameEvent, _ []game_objects.GameObject) *game_objects.GameObjectHandleEventResult {
	unchanged := game_objects.NewGameObjectHandleEventResult(false, nil)
	if event.Data[dataPlayerID] != a.GetID() || a.kind.ScriptOnly {
		return unchanged
	}
	at, isSeen := a.seenTime(event)
	if isSeen {
		a.noteDelay(a.clock.Now().Sub(at))
	}
	number, _ := event.Data[dataNumber].(types.InputNumber)
	if a.brain == nil {
		a.ack.arrived = max(a.ack.arrived, number)
	}
	if event.EventType == EventItemInput {
		// Only the living carry items, and enemies never do
		if a.brain == nil && !a.dead {
			name, _ := event.Data[dataAction].(string)
			target, _ := event.Data[dataTarget].(string)
			a.itemAction = &itemAction{name: name, target: target}
		}
		return unchanged
	}
	if event.EventType == EventAttributeInput {
		// The dead can move points too
		if a.brain == nil {
			a.moveAttributes(event)
		}
		return unchanged
	}
	if event.EventType == EventSkillInput {
		if a.brain == nil {
			a.moveSkills(event)
		}
		return unchanged
	}
	if event.EventType == EventAssignInput {
		if a.brain == nil {
			a.assign(event)
		}
		return unchanged
	}
	if event.EventType == EventTalkInput {
		// Nor do enemies talk
		if a.brain == nil && !a.dead {
			target, _ := event.Data[dataTarget].(string)
			if event.Data[dataAction] == actionChoose {
				a.answer(target)
			} else {
				a.noteTalk(target)
			}
		}
		return unchanged
	}
	if event.EventType == EventTravelInput {
		// Nor do enemies travel
		if a.brain == nil && !a.dead {
			a.noteTravel(event)
		}
		return unchanged
	}
	if event.EventType == EventUseSkillInput {
		// Nor do enemies have skills. For a skill that the hero has not learned the press does not count
		target, _ := event.Data[dataTarget].(string)
		if i := levels.skill(target); a.brain == nil && !a.dead && i >= 0 && levels.skills[i].Active != nil && a.ranks[i] > 0 {
			height, _ := event.Data[dataHeight].(float64)
			a.pressed = &press{at: at, isSeen: isSeen, number: number, isSkill: true, skill: i, height: height}
		}
		return unchanged
	}
	if event.EventType == EventDodgeInput {
		// Nor do enemies roll
		if a.brain == nil && !a.dead {
			direction, _ := event.Data[dataDirection].(float64)
			a.pressed = &press{at: at, isSeen: isSeen, number: number, isRoll: true, direction: direction}
			if isSeen && !a.freeFrom.IsZero() && a.itemAction == nil {
				// Not with the next tick: a press that comes before that would take its place
				a.startPressed()
			}
		}
		return unchanged
	}
	isDown, _ := event.Data[dataIsDown].(bool)
	if event.EventType == EventGuardInput {
		// Nor does an input raise or lower the guard of an enemy (see wantsGuard)
		if a.brain == nil {
			isRepeat, _ := event.Data[dataIsRepeat].(bool)
			a.holdGuard(isDown, isRepeat, at)
			if isDown && isSeen && !a.freeFrom.IsZero() && a.pressed == nil {
				// Not with the next tick: the button can be let go before that
				a.updateGuard()
			}
		}
		return unchanged
	}
	if a.brain != nil {
		a.takeControl()
	}
	switch event.EventType {
	case EventMoveInput:
		key, _ := event.Data[dataKey].(string)
		if held := slices.Index(a.held, key); held >= 0 && !isDown {
			a.held = slices.Delete(a.held, held, held+1)
		} else if held < 0 && isDown {
			a.held = append(a.held, key)
		}
	case EventTurnInput:
		a.aim, _ = event.Data[dataDirection].(float64)
		a.turn()
	case EventAttackInput:
		if !isDown || a.dead {
			return unchanged
		}
		if x, clicked := event.Data["x"].(float64); clicked {
			y, _ := event.Data["y"].(float64)
			a.aim = math.Atan2(y-a.y, x-a.x)
			a.turn()
		}
		if a.isTaunted() {
			return unchanged // Its script attacks for it
		}
		height, _ := event.Data[dataHeight].(float64)
		a.pressed = &press{at: at, isSeen: isSeen, number: number, height: height}
	case EventInputReleased:
		a.held = nil
		a.pressed = nil
		a.guardHeld = false
		if a.brain == nil {
			a.forgetNumbers()
		}
	}
	return unchanged
}

// followsInputs reports whether the actor does what its inputs say: a hero always, an enemy while it is
// controlled and has a target, but not for a time after a taunt.
func (a *Actor) followsInputs() bool {
	return a.brain == nil || (a.brain.controlled && a.brain.target != nil && !a.isTaunted())
}

// turn lets an actor that follows its inputs look where they point, unless it is dead, attacks, rolls or
// is staggered.
func (a *Actor) turn() {
	if a.followsInputs() && !a.dead && a.doing == "" {
		a.dir = a.aim
	}
}

// press is what an actor wants to do as soon as it can: attack, use a skill, or roll in a direction.
type press struct {
	at time.Time
	// isSeen is whether at is a seen time, and not that of the arrival
	isSeen bool
	// number is that of the input, or 0 if it has none
	number    types.InputNumber
	isRoll    bool
	direction float64
	// isSkill is whether it is of the active skill at the place skill in the file
	isSkill bool
	skill   int
	// height is how high the bolts of a shot are drawn (see shotHeight), or 0 for a press without one
	height float64
}

func (a *Actor) pressAttack() {
	a.pressed = &press{at: a.clock.Now()}
}

// pause keeps an enemy from its next attack for the pause of its kind, from now on. That of a boss depends on the health
// that it has now.
func (a *Actor) pause() {
	pause := a.kind.Pause
	if a.kind.Boss != nil && 2*a.health <= a.numbers().maxHealth {
		pause = a.kind.Boss.LowHealthPause
	}
	a.attackFrom = a.clock.Now().Add(pause)
}

// isPausing reports whether the pause of an enemy still runs.
func (a *Actor) isPausing() bool {
	return a.clock.Now().Before(a.attackFrom)
}

// startPressed starts the attack, the skill or the roll that was pressed last, unless the actor does something. One for
// which there is no stamina, or for a spell too little mana, that comes in the pause of an enemy, or for whose skill the
// hero has the wrong weapon or a cooldown, stays due for as long as a press counts.
func (a *Actor) startPressed() {
	if a.doing != "" || a.pressed == nil {
		return
	}
	now, pressed := a.clock.Now(), a.pressed
	if now.Sub(pressed.at) > pressBuffer {
		a.pressed = nil
		return
	}
	if a.isPausing() {
		return
	}
	attack := *a.attack()
	// An enemy pays nothing for an attack, also if it has stamina
	if a.brain == nil {
		var use skillUse
		cost, isSpell, percent := float64(a.weapon().Stamina), false, 100
		switch {
		case pressed.isRoll:
			cost = float64(a.kind.Roll.Stamina)
		case pressed.isSkill:
			if !a.canUse(pressed.skill) {
				return
			}
			use = a.use(pressed.skill, a.weapon())
			cost, attack, percent, isSpell = use.cost, use.attack, use.damagePercent, levels.skills[pressed.skill].Active.isSpell()
		}
		attack.BoltHeightPx = pressed.height
		if !a.payFor(cost, isSpell) {
			return
		}
		if pressed.isSkill {
			a.coolDown(pressed.skill, use.cooldown)
		}
		if !pressed.isRoll && percent > 0 {
			attack.Damage = a.drawDamage(percent)
		}
	}
	a.pressed = nil
	if pressed.isRoll {
		iframesFrom := now
		if pressed.isSeen {
			iframesFrom = a.sinceFree(pressed.at)
		}
		a.startRoll(pressed.direction, iframesFrom)
	} else {
		a.begin(attack)
	}
}

// payFor pays what a hero starts, a spell with mana and all else with stamina, and reports whether it can start.
func (a *Actor) payFor(cost float64, isSpell bool) bool {
	if isSpell {
		return a.spendMana(cost)
	}
	before := a.stamina()
	if !a.spend(cost) {
		return false
	}
	a.defences.spent = append(a.defences.spent, payment{a.clock.Now(), before - a.staminaLeft})
	return true
}

// speed returns how fast the actor walks now.
func (a *Actor) speed() float64 {
	speed := a.kind.SpeedPxPerSec
	if a.guardUp {
		speed = a.kind.Guard.SpeedPxPerSec
	}
	if a.isSlow() {
		speed *= slowSpeed
	}
	return speed
}

// steer returns the direction that the held keys give, as a vector of length 1 or 0. Of two opposite
// keys the one pressed last counts.
func (a *Actor) steer() (float64, float64) {
	var x, y float64
	for _, key := range a.held {
		switch key {
		case "A":
			x = -1
		case "D":
			x = 1
		case "W":
			y = -1
		case "S":
			y = 1
		}
	}
	return unit(x, y)
}

// unit returns the vector with the length 1, or 0 if it has none.
func unit(x, y float64) (float64, float64) {
	length := math.Hypot(x, y)
	if length == 0 {
		return 0, 0
	}
	return x / length, y / length
}

// advanceSwing takes a running attack further. It returns whether its blow falls now, which that of a
// charge does in each tick of it.
func (a *Actor) advanceSwing() bool {
	now, attack := a.clock.Now(), a.attack()
	strikes := false
	switch {
	case a.doing == SwingWindup && !now.Before(a.doingUntil):
		strikes = true
		if attack.Mechanic == MechanicCharge {
			a.doing = SwingStrike
			a.chargeLeftPx = attack.ChargePx()
			a.trampled = nil
		} else {
			a.doing = SwingRecovery
			a.doingUntil = a.doingUntil.Add(attack.Recovery)
		}
	case a.doing == SwingStrike && a.chargeLeftPx > 0:
		strikes = true
	case a.doing == SwingStrike:
		a.doing = SwingRecovery
		a.doingUntil = now.Add(attack.Recovery)
	}
	if a.doing == SwingRecovery && !now.Before(a.doingUntil) {
		a.doing = ""
		a.pause()
		a.turn()
	}
	return strikes
}

// canHarm reports whether an actor can harm another: not itself, nor one of its faction.
func (a *Actor) canHarm(other *Actor) bool {
	return a.kind.Faction != other.kind.Faction
}

// strikesAt reports whether a sweep of the actor reaches another one, walls aside.
func (a *Actor) strikesAt(other *Actor, attack *Attack) bool {
	return a.strikesFrom(a.x, a.y, a.dir, other, attack)
}

// strikesFrom is strikesAt for a sweep from another place in another direction. The sweep covers a sector, from the middle of
// the actor to the end of its reach, and hits whoever has a point of its circle in it.
func (a *Actor) strikesFrom(x, y, dir float64, other *Actor, attack *Attack) bool {
	offX, offY := other.x-x, other.y-y
	distance, reach := math.Hypot(offX, offY), a.kind.RadiusPx+attack.ReachPx
	// How far the middle of the other one is outside of the arc
	outside := math.Abs(math.Remainder(math.Atan2(offY, offX)-dir, 2*math.Pi)) - attack.HalfArcRad
	if outside <= 0 {
		return distance <= reach+other.kind.RadiusPx
	}
	// The nearest point of the sector is then on the edge at that side
	along, aside := distance*math.Cos(outside), distance*math.Sin(outside)
	past := along - min(max(along, 0), reach)
	return math.Hypot(past, aside) <= other.kind.RadiusPx
}

func (a *Actor) distanceTo(x, y float64) float64 {
	return math.Hypot(x-a.x, y-a.y)
}

// Checkpoint is a place where heroes that touched it come back to life.
type Checkpoint struct {
	*game_objects.BaseGameObject
	// zone is the map that it is on. Of one on another map than the room's, the rules know no more than its ID
	zone game_maps.MapType
	x, y float64
}

func newCheckpoint(zone game_maps.MapType, id string, x, y float64) *Checkpoint {
	c := &Checkpoint{BaseGameObject: game_objects.NewBaseGameObject(id, ObjectTypeCheckpoint), zone: zone, x: x, y: y}
	c.SetStates(map[string]interface{}{constants.StateID: id, constants.StateX: x, constants.StateY: y})
	return c
}

// GetBoundingShape returns the place of the checkpoint. It is not solid.
func (c *Checkpoint) GetBoundingShape() geo.Shape {
	return geo.NewCircle(geo.NewPoint(c.x, c.y), 0)
}
