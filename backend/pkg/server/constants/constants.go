package constants

import "math"

// Physics constants
const (
	AccelerationDueToGravityMetersPerSec2 = 20.0 // for arrows; players have PlayerGravityMetersPerSec2
	MaxVelocityMetersPerSec               = 30.0 // on each axis; arrows have ArrowMaxVelocityMetersPerSec
	PxPerMeter                            = 20.0
	CollisionAngleThreshold               = math.Pi * 0.2
)

// Room constants
const (
	RoomSizeMetersX        = 40.0
	RoomSizeMetersY        = 40.0
	RoomSizePixelsX        = RoomSizeMetersX * PxPerMeter
	RoomSizePixelsY        = RoomSizeMetersY * PxPerMeter
	RoomWrapDistanceMeters = 2.0
	RoomWrapDistancePx     = RoomWrapDistanceMeters * PxPerMeter
)

// Object types
const (
	ObjectTypePlayer = "player"
	ObjectTypeBlock  = "block"
	ObjectTypeArrow  = "arrow"
	// The cells of a map that do something to a player who touches them. Neither is solid
	ObjectTypeJumpPad = "jump_pad" // throws a player up
	ObjectTypeSpikes  = "spikes"   // kills a player
	// A run of cells of a map in one row that is solid until a player has rested on it for a
	// while, then goes, and comes back
	ObjectTypeCrumble = "crumble"
)

// Object state keys
// Note these are sent to the client, so short names are preferred
const (
	StateID                 = "id"
	StateName               = "name"
	StateX                  = "x"
	StateY                  = "y"
	StateWidth              = "w"
	StateHeight             = "h"
	StateDx                 = "dx"
	StateDy                 = "dy"
	StateLastLocUpdateTime  = "llut"
	StateDir                = "dir"  // direction in radians, 0 is right
	StateRadius             = "rad"  // radius of the object bounding circle
	StatePoints             = "pts"  // array of points for polygon objects
	StateHealth             = "h"    // health of the object
	StateDestroyed          = "d"    // destroyed state (boolean)
	StateDestroyedAtX       = "dAtX" // x position when destroyed
	StateDestroyedAtY       = "dAtY" // y position when destroyed
	StateDead               = "dead" // dead state (boolean)
	StateArrowGrounded      = "ag"   // arrow grounded state (boolean)
	StateShooting           = "sht"  // shooting state (boolean)
	StateShootingStartTime  = "shts" // shooting start time (float64)
	StateJumpCount          = "jc"   // air moves used, jumps and dashes; touching ground or a stomp resets it to 0 and a wall jump sets it to 1 (int)
	StateArrowCount         = "ac"   // arrow count (int)
	StateArrowOwner         = "own"  // arrow owner player ID (string)
	StateDashing            = "dsh"  // dashing state (boolean), worked out when the state is read
	StateDashCooldownUntil  = "dcd"  // sim time in ms, same unit as shcd, at which the current or last dash cooldown ends (float64)
	StateCatching           = "cth"  // whether the catch window is open (boolean), worked out when the state is read
	StateCatchCooldownUntil = "ccd"  // sim time in ms, same unit as shcd, at which the current or last catch cooldown ends (float64)
	StateShotCooldownUntil  = "shcd" // sim time in ms, same unit as shts, at which the current or last shot cooldown ends (float64)
	StateTeam               = "team" // of a player in a match room or a stepped room with teams, its team, 1 or 2; players of other rooms have none (int)
)

// State keys of a crumbling platform, besides its pts
const (
	StateGone   = "gone"   // whether it has gone and is not solid (boolean)
	StateGoesMs = "goesMs" // sim time in ms, same unit as shcd, at which it goes, or 0 while nobody has set it off (int64)
)

// Player constants
const (
	PlayerRadius                   = 20.0
	PlayerSpeedXMetersPerSec       = 15.0
	PlayerJumpSpeedMetersPerSec    = 26.5
	PlayerGravityMetersPerSec2     = 35.0
	PlayerDashSpeedMetersPerSec    = 30.0
	PlayerDashDurationSec          = 0.15
	PlayerDashCooldownSec          = 0.5  // from the start of the dash
	PlayerWallJumpReachPx          = 4.0  // the widest gap between a player's side and a wall it can kick off
	PlayerWallJumpLockSec          = 0.2  // after a wall jump, A and D do not steer for this long
	PlayerCatchWindowSec           = 0.15 // from the right click
	PlayerCatchCooldownSec         = 0.75 // from the right click, after a window without a catch
	PlayerStartingHealth           = 100
	PlayerMaxJumps                 = 2    // air moves, a jump or a dash each, before the player must land, on the ground or on another player, or kick off a wall
	PlayerStompMinHeightPx         = 28.0 // how far above the victim a stomper is at first contact, within about 45 degrees of straight up
	PlayerStompMinFallMetersPerSec = 5.0  // the slowest fall that stomps
	PlayerStompBounceMetersPerSec  = 20.0 // up, after a stomp
	PlayerRespawnTimeSec           = 5.0
	PlayerMassKg                   = 50.0
	PlayerStartingArrows           = 4 // also after each respawn
	PlayerMaxArrows                = 4
	SpawnOccupiedDistancePx        = 100.0 // a living player this close to a spawn location occupies it
)

// Arrow constants
const (
	ArrowMinLaunchSpeedMetersPerSec = 15.0 // of a shot released at the press time
	ArrowMaxLaunchSpeedMetersPerSec = 40.0 // of a shot at full charge
	ArrowMaxPowerTimeSec            = 0.8  // the time to full charge
	ArrowOverchargeBreakSec         = 1.0  // a shot held this long past full charge breaks
	ArrowBreakCooldownSec           = 1.0  // after a break, a new shot cannot start for this long
	ArrowShotCooldownSec            = 0.5  // after a release that fires, likewise; keep under 0.98 s for the game client's isShotBreak()
	ArrowMassKg                     = 0.1
	ArrowMaxVelocityMetersPerSec    = ArrowMaxLaunchSpeedMetersPerSec // on each axis; a lower cap would turn the fastest shots off their aim
	ArrowLengthMeters               = 1.0
	ArrowLengthPx                   = ArrowLengthMeters * PxPerMeter
	ArrowDestroyDistanceMeters      = 5.0
	ArrowDestroyDistancePx          = ArrowDestroyDistanceMeters * PxPerMeter
	ArrowGroundedRadiusMeters       = 0.5
	ArrowGroundedRadiusPx           = ArrowGroundedRadiusMeters * PxPerMeter
	ArrowLandedLifetimeSec          = 15.0 // how long a landed arrow lies before it vanishes
)

// Block constants
const (
	BlockSizeUnitMeters float64 = 1.0
	BlockSizeUnitPixels float64 = BlockSizeUnitMeters * PxPerMeter
)

// Jump pad and spikes constants
const (
	JumpPadSpeedMetersPerSec = MaxVelocityMetersPerSec // up, of a player that a jump pad throws
	SpikesInsetPx            = 4.0                     // the part of each side of a spikes cell that does not kill
)

// Crumbling platform constants
const (
	CrumbleGoSec    = 0.5 // from when a living player first rests on a crumbling platform until it goes
	CrumbleBackSec  = 5.0 // from when a crumbling platform goes until it comes back, once no living player is in its place
	CrumbleMinCells = 4   // the fewest cells of a crumbling platform: a player never falls through a gap of 1 cell, and only from the middle of one of 2
)
