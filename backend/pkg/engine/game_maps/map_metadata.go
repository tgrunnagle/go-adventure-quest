package game_maps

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

type MapMetadata struct {
	MapName        string        `json:"map_name"`
	Theme          string        `json:"theme"` // Art the client draws the map with: a key of ROOM_THEMES in frontend/public/RoomThemes.js
	LayoutFile     string        `json:"layout_file"`
	Origin         LayoutIndex   `json:"origin_index"`
	SpawnLocations []LayoutIndex `json:"spawn_indices"`
	ViewSize       ViewSize      `json:"view_size"`
	MapType        MapType       `json:"-"` // The name of the file, not read from it
}
