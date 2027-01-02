package quest

import (
	"time"

	"go-ws-server/pkg/engine/game_objects"
)

// Object types.
const (
	ObjectTypeHero       = "hero"
	ObjectTypeEnemy      = "enemy"
	ObjectTypeCheckpoint = "checkpoint"
	ObjectTypeBolt       = "bolt"
	ObjectTypeItem       = "item"
	ObjectTypePassage    = "passage"
	ObjectTypeGate       = "gate"
	ObjectTypeNPC        = "npc"
)

// State keys, besides those of the engine.
const (
	StateMaxHealth = "mh"
	// StateFaction is the side of an actor, and of a bolt that of its shooter
	StateFaction = "fac"
	// StateKind is the kind of an enemy, as kinds.json names it, or of an item, as items.json does
	StateKind = "kind"
	// StateSwing is where the actor is in its attack: "", SwingWindup, SwingStrike or SwingRecovery
	StateSwing = "sw"
	// StateAttack is the mechanic of the attack that a boss is in, or "". Other enemies have one attack, and not this key.
	// Heroes have the same key for StateUsedSkill
	StateAttack = "atk"
	// StateEngaged is whether an enemy has a target, so that it follows inputs if it gets any and
	// is not script-only
	StateEngaged = "eng"
	// StateControlled is whether inputs move an enemy now: it gets some and has a target
	StateControlled = "ctl"
	// StateSlow is the sim time in milliseconds at which the slow of an enemy ends, or 0 without one (see slow.go)
	StateSlow = "slow"
	// StateKills is how many enemies a hero has helped to kill since the reset
	StateKills = "kills"
	// StateLevel is the level of a hero, and StateXP its experience in all (see progression.go)
	StateLevel = "lvl"
	StateXP    = "xp"
	// StateAttributes are the attribute points that a hero has spent (see attributesText)
	StateAttributes = "attrs"
	// StateSkills are the ranks of the skills that a hero has learned (see skillsText)
	StateSkills = "skills"
	// StateBar are the active skills in the slots of a hero (see slotsText)
	StateBar = "bar"
	// StateUsedSkill is the ID of the active skill whose attack a hero is in, or that has shot a bolt, or "", and
	// StateCooldowns are the skills that cool down (see cooldownsText)
	StateUsedSkill = "atk"
	StateCooldowns = "cd"
	// StateTimes is how long the attacks of a hero take now with each weapon that it holds (see timesText)
	StateTimes = "times"
	// StateAct is what an actor does besides attacks: "", ActRoll, ActRecover, ActGuard or ActStagger. An enemy
	// never rolls
	StateAct = "act"
	// StateStamina is the stamina that a hero or an enemy with a guard has left, and StateMaxStamina its full
	// stamina
	StateStamina    = "st"
	StateMaxStamina = "mst"
	// StateMana is the mana that a hero has, rounded down, and StateMaxMana its full mana (see mana.go)
	StateMana    = "mp"
	StateMaxMana = "mmp"
	// Of a hero, for a client that shows what its inputs do before the server has answered. They change with
	// inputs and moves, not with every tick. StateAck is the number of the newest input that has arrived, 0
	// before the first, and StateAckMs the sim time of the tick that applied it. StateWait is the number of a press that
	// waits for it to be free, or for stamina or mana, or 0
	StateAck   = "ack"
	StateAckMs = "ackMs"
	StateWait  = "wait"
	// StateEndMs is when the part of an attack or a roll, or the stagger, that an actor is in ends, and StatePartMs how
	// long that part takes in all. Both are 0 without one and in a charge, and StatePartMs in a stagger too. They
	// change only with the part, or when a stagger gets another end
	StateEndMs  = "endMs"
	StatePartMs = "partMs"
	// StateCheckpoint is the ID of the checkpoint where a hero comes back to life, "" for the start
	StateCheckpoint = "cp"
	// StateFires are the IDs of the checkpoints that a hero has touched, in all zones (see Actor.firesText)
	StateFires = "fires"
	// StateHunted is whether an enemy has a hero as its target, so that it cannot travel
	StateHunted = "hunted"
	// StateWeapon is the weapon of a hero, as items.json names it, and StateEquipped the ID of the item
	// that it is, "" for the default weapon
	StateWeapon   = "wpn"
	StateEquipped = "eq"
	// StateZ is how high over the ground a bolt is drawn. It decides nothing
	StateZ = "z"
	// StateOwner is the ID of the hero that holds an item, "" on the ground
	StateOwner = "own"
	// StateOpen is whether a gate is open, and StateLever the place of its lever, which one that opens as a boss falls has
	// not
	StateOpen  = "open"
	StateLever = "lever"
	// StateGoal is where the main quest leads next, of a hero (see story.go). A training room has none
	StateGoal = "goal"
	// StateLook is the picture of an NPC
	StateLook = "look"
	// StateTalk is the line of the conversation that a hero is in, as a text with JSON (see talkState), or ""
	StateTalk = "talk"
)

// The parts of an attack. The blow falls between the wind-up and the recovery: at once, or for a charge
// all through SwingStrike.
const (
	SwingWindup   = "windup"
	SwingStrike   = "strike"
	SwingRecovery = "recovery"
)

// The parts of a roll: first it moves, and then it stands.
const (
	ActRoll    = "roll"
	ActRecover = "recover"
)

const (
	// ActGuard is that an actor has its guard up. It can walk and turn in it
	ActGuard = "guard"
	// ActStagger is that an actor stands still and can do nothing
	ActStagger = "stagger"
)

// How an actor met a blow with its guard up.
const (
	// DefenceBlock is that the blow took stamina instead of health
	DefenceBlock = "block"
	// DefenceBreak is that it cost more stamina than was left, and broke the guard
	DefenceBreak = "break"
	// DefenceParry is that the guard was raised just before the blow, which took nothing
	DefenceParry = "parry"
)

// Faction is the side of an actor. Those of one side cannot harm each other.
type Faction string

const (
	FactionHeroes   Faction = "heroes"
	FactionMonsters Faction = "monsters"
)

// The events of the game. The inputs stay on the server; the others go to the clients.
const (
	EventMoveInput      game_objects.EventType = "move_input"
	EventTurnInput      game_objects.EventType = "turn_input"
	EventAttackInput    game_objects.EventType = "attack_input"
	EventInputReleased  game_objects.EventType = "input_released"
	EventItemInput      game_objects.EventType = "item_input"
	EventDodgeInput     game_objects.EventType = "dodge_input"
	EventGuardInput     game_objects.EventType = "guard_input"
	EventAttributeInput game_objects.EventType = "attribute_input"
	EventSkillInput     game_objects.EventType = "skill_input"
	EventUseSkillInput  game_objects.EventType = "use_skill_input"
	EventAssignInput    game_objects.EventType = "assign_input"
	EventTalkInput      game_objects.EventType = "talk_input"
	EventTravelInput    game_objects.EventType = "travel_input"

	// EventActorHit is a blow that hit: objectID, attackerID, damage, x and y
	EventActorHit game_objects.EventType = "actor_hit"
	// EventActorDefended is a blow that a guard met: objectID, attackerID, how (DefenceBlock,
	// DefenceBreak or DefenceParry), x and y. After one that broke the guard comes the EventActorHit of what got through
	EventActorDefended game_objects.EventType = "actor_defended"
	// EventActorDied is a death: objectID, killerIDs (everyone who harmed it in this life), x and y
	EventActorDied game_objects.EventType = "actor_died"
	// EventActorTaunted is an enemy that a hero has taunted: objectID, attackerID, x and y, which are those of the enemy
	EventActorTaunted game_objects.EventType = "actor_taunted"
	// EventExploded is a bolt that has exploded: attackerID is who shot it, x and y are the centre, and radius is how far
	// it reaches
	EventExploded game_objects.EventType = "exploded"
	// EventChained is one use of a chain, also if it strikes nobody: attackerID, x and y, which are those of the hero, and
	// points, the places [x, y] that it goes to one after the other, from the hero to the last enemy that it reaches
	EventChained game_objects.EventType = "chained"
	// EventActorSpoke is what an actor says to everybody in its zone: objectID and text
	EventActorSpoke game_objects.EventType = "actor_spoke"
)

// The keys of the data of the input events.
const (
	dataPlayerID  = "playerId"
	dataKey       = "key"
	dataIsDown    = "isDown"
	dataIsRepeat  = "isRepeat"
	dataDirection = "direction"
	dataAction    = "action"
	dataTarget    = "target"
	// dataSlot is the number of a slot, from 1 on
	dataSlot = "slot"
	// dataHeight is how high the bolts of a click or a skill are drawn (see shotHeight)
	dataHeight = "height"
	// dataSeenMs is the seen time of the input, in milliseconds of the sim clock, if the client says it
	dataSeenMs = "seenMs"
	// dataNumber is the number of the input (types.InputNumber), if it has one
	dataNumber = "n"
)

// actionDodge is the type of the action that rolls.
const actionDodge = "dodge"

// actionGuard is the type of the action that holds the guard up, or lets go of it.
const actionGuard = "guard"

// The types of the actions with items.
const (
	actionPickup = "pickup"
	actionEquip  = "equip"
	actionDrop   = "drop"
)

// The types of the actions that spend an attribute point, take one back, and take all back.
const (
	actionRaise           = "raise"
	actionLower           = "lower"
	actionResetAttributes = "resetAttributes"
)

// The types of the actions that spend a skill point, take one back, and take all back.
const (
	actionLearn       = "learn"
	actionUnlearn     = "unlearn"
	actionResetSkills = "resetSkills"
)

// actionSkill is the type of the action that uses an active skill.
const actionSkill = "skill"

// actionAssign is the type of the action that puts an active skill in a slot, or empties one.
const actionAssign = "assign"

// The types of the actions that begin or end a conversation with an NPC, and pick a choice in it.
const (
	actionTalk   = "talk"
	actionChoose = "choose"
)

// actionTravel is the type of the action that lets a hero travel to a fire that it has touched.
const actionTravel = "travel"

const (
	// SightPx is how far away an enemy sees a hero that no wall hides
	SightPx = 260.0
	// LeashPx is how far from its home an enemy follows a hero
	LeashPx = 520.0
	// controlFor is how long an input controls an enemy, and forgetAfter how long a controlled or a
	// script-only enemy keeps a target that it does not see
	controlFor  = 500 * time.Millisecond
	forgetAfter = 3 * time.Second
	// CheckpointTouchPx is how near to a checkpoint a hero has to be to touch it
	CheckpointTouchPx = 36.0
	// TravelEvery is how long after a hero has travelled it can do that again, so that no page can send two zones full
	// updates all the time
	TravelEvery = 3 * time.Second
	// LeverTouchPx is how near to a lever a hero has to be to open its gate
	LeverTouchPx = 36.0
	// PassageTouchPx is how near to a passage a hero has to be to go through it
	PassageTouchPx = 24.0
	// PickupPx is how near to an item a hero has to be to pick it up
	PickupPx = 40.0
	// TalkPx is how near to an NPC a hero has to be to begin a conversation, and TalkEndPx how far away it can go until
	// that ends
	TalkPx    = 60.0
	TalkEndPx = 90.0
	// SpawnSpacingPx is how far apart heroes come to life at one place
	SpawnSpacingPx = 36.0
	// pressBuffer is how long the press of an attack, a skill or a roll waits until it can begin: for the attack,
	// roll or stagger before it to end, for stamina or mana, or for the weapon or the end of the cooldown of its skill
	pressBuffer = 250 * time.Millisecond
	// boltHeightPx is how high over the ground a bolt is drawn, the middle of a body, unless the player of its shooter
	// pointed at an enemy. Then it is as high as that, from minBoltHeightPx to maxBoltHeightPx, which is lower than every
	// standing figure, so that no bolt seems to fly over somebody that it hits
	boltHeightPx    = 18.0
	minBoltHeightPx = 4.0
	maxBoltHeightPx = 32.0
	// viewRightPerPx and viewDownPerPx are how far a client moves a place on the screen to the right and down for
	// each pixel along x and y on the map: right = viewRightPerPx * (x - y), down = viewDownPerPx * (x + y). They, and
	// the largest part of the map in viewSizeXPx and viewSizeYPx that a client shows, are those of
	// frontend/public/Camera.js and frontend/public/Constants.js
	viewRightPerPx = 0.7
	viewDownPerPx  = 0.35
	viewSizeXPx    = 800.0
	viewSizeYPx    = 450.0
	// viewMarginPx is how far past the edge of the screen a player gets updates, so that what comes
	// in is there before it is seen
	viewMarginPx = 100.0
	// viewReachPx is how far from its hero along x and y a player gets updates: as far as a corner of the screen
	// shows, about 607 px, and the margin
	viewReachPx = (viewSizeXPx/2/viewRightPerPx+viewSizeYPx/2/viewDownPerPx)/2 + viewMarginPx
	// gridCellPx is the size of the cells in which actors are looked up
	gridCellPx = 100.0
)
