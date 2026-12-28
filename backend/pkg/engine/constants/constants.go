// Package constants holds what the engine and every game share: units, the size of a map cell, and
// the state keys that any object may have.
package constants

// Physics constants
const (
	PxPerMeter = 20.0
)

// Room constants
const (
	RoomWrapDistanceMeters = 2.0
	RoomWrapDistancePx     = RoomWrapDistanceMeters * PxPerMeter
)

// Object types
const (
	ObjectTypeBlock = "block"
)

// Object state keys
// Note these are sent to the client, so short names are preferred
const (
	StateID                = "id"
	StateName              = "name"
	StateX                 = "x"
	StateY                 = "y"
	StateDx                = "dx"
	StateDy                = "dy"
	StateLastLocUpdateTime = "llut"
	StateDir               = "dir"  // direction in radians, 0 is right
	StateRadius            = "rad"  // radius of the object bounding circle
	StatePoints            = "pts"  // array of points for polygon objects
	StateHealth            = "h"    // health of the object
	StateDead              = "dead" // dead state (boolean)
)

// Block constants
const (
	BlockSizeUnitMeters float64 = 1.0
	BlockSizeUnitPixels float64 = BlockSizeUnitMeters * PxPerMeter
)
