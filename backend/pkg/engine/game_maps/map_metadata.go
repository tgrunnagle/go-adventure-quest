package game_maps

import "go-ws-server/pkg/engine/constants"

// index in the layout
type LayoutIndex struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// size of the map in blocks
type ViewSize struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// PassageMetadata is a place of a map from which one comes to a passage of another map.
type PassageMetadata struct {
	// ID is unique on the map
	ID   string      `json:"id"`
	Cell LayoutIndex `json:"cell"`
	To   struct {
		Map     MapType `json:"map"`
		Passage string  `json:"passage"`
	} `json:"to"`
	// Arrival is where who comes through this passage from the other map stands
	Arrival LayoutIndex `json:"arrival"`
}

// GateMetadata is a wall across a way of a map that can be opened.
type GateMetadata struct {
	// ID is unique on the map. Saved worlds name their open gates by it, so a gate with a new ID is closed in them again
	ID string `json:"id"`
	// Cells are open ones of the layout, which fill a rectangle
	Cells []LayoutIndex `json:"cells"`
	// Lever is the cell at which it is opened, or nil for a gate with a Boss
	Lever *LayoutIndex `json:"lever"`
	// Boss says that it opens as a boss of the map falls: the one that the game knows by this name. Without one it has a
	// Lever
	Boss string `json:"boss"`
}

// FireMetadata is the name of a checkpoint, which players read as a fire.
type FireMetadata struct {
	Cell LayoutIndex `json:"cell"`
	Name string      `json:"name"`
}

// HallMetadata is a rectangle of cells of a map.
type HallMetadata struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type MapMetadata struct {
	MapName        string        `json:"map_name"`
	Theme          string        `json:"theme"` // Art the client draws the map with: a key of ROOM_THEMES in frontend/public/RoomThemes.js
	LayoutFile     string        `json:"layout_file"`
	Origin         LayoutIndex   `json:"origin_index"`
	SpawnLocations []LayoutIndex `json:"spawn_indices"`
	ViewSize       ViewSize      `json:"view_size"` // The size of the map
	// ScreenSize is how much of the map a client may show at once, for a map larger than the
	// screen. Without it a client may show the whole map
	ScreenSize *ViewSize `json:"screen_size"`
	// Order is the place of the map in the list of its game: a smaller one comes first, and maps of the
	// same order go by name. A world begins on the first map unless its create names another
	Order int `json:"order"`
	// IDPrefix goes into the IDs of what the game puts on the map, such as items, so that no other map of a world
	// gives the same. A map without one gives those of its cells alone. It must never change (see
	// docs/architecture/backend/maps.md)
	IDPrefix string `json:"id_prefix"`
	// Passages lead to other maps, which with this one are the zones of a world (see Catalog.Zones)
	Passages []PassageMetadata `json:"passages"`
	// Gates are closed when the map is new
	Gates []GateMetadata `json:"gates"`
	// Fires are the names of the checkpoints of the map, in the order in which clients list them. The game says which
	// cells of the layout are checkpoints
	Fires []FireMetadata `json:"fires"`
	// Hall is the part of the map that its boss keeps to
	Hall    *HallMetadata `json:"hall"`
	MapType MapType       `json:"-"` // The name of the file, not read from it
}

// SizePx returns the size of the map in pixels.
func (m *MapMetadata) SizePx() (int, int) {
	return m.ViewSize.px()
}

// CanvasSizePx returns in pixels how much of the map a client may show at once.
func (m *MapMetadata) CanvasSizePx() (int, int) {
	if m.ScreenSize != nil {
		return m.ScreenSize.px()
	}
	return m.ViewSize.px()
}

func (s ViewSize) px() (int, int) {
	return int(float64(s.X) * constants.BlockSizeUnitPixels), int(float64(s.Y) * constants.BlockSizeUnitPixels)
}

// objectIDPrefix returns what the IDs of the objects of the map have before their cell (see Map.GetIDPrefix).
func (m *MapMetadata) objectIDPrefix() string {
	if m.IDPrefix == "" {
		return ""
	}
	return m.IDPrefix + "-"
}

// FireID returns the ID of the checkpoint that a name of the map is for.
func (m *MapMetadata) FireID(fire FireMetadata) string {
	return MarkID("checkpoint", m.objectIDPrefix(), fire.Cell.X, fire.Cell.Y)
}
