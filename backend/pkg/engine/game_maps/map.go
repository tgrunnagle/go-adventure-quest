package game_maps

import (
	"fmt"

	"go-ws-server/pkg/engine/constants"
	"go-ws-server/pkg/engine/game_objects"
	"go-ws-server/pkg/engine/geo"
)

type Coords struct {
	X float64
	Y float64
}

type Map interface {
	// Returns the name of the map in its catalog
	GetType() MapType
	// Returns the start of the coordinates in the IDs of what the game puts at marks, which is empty for a map
	// without one (see MapMetadata.IDPrefix)
	GetIDPrefix() string
	// Returns the name of the map
	GetName() string
	// Returns the name of the art the client draws the map with
	GetTheme() string
	// Returns a map of game objects that should be placed on the map, keyed by object ID
	GetObjects() map[string]game_objects.GameObject
	// Returns the map's game objects in a fixed order (the order the map was built in)
	GetOrderedObjects() []game_objects.GameObject
	// Returns the locations a player can spawn at; the room chooses among them
	GetRespawnLocations() []*Coords
	// Returns the size of the map in pixels
	GetSize() (int, int)
	// Returns the size in pixels of the part of the map that a client shows at once: the whole map,
	// unless it is larger than the screen
	GetCanvasSize() (int, int)
	// Returns the cells of the layout with these characters, row by row, for the game to put its own
	// objects there
	GetMarks(cell byte) []Mark
	// Returns the origin coordinates of the map in pixels
	GetOriginCoordinates() *Coords
	// Returns the passages to other maps
	GetPassages() []Passage
	// Returns the gates, which are not among the objects
	GetGates() []Gate
	// Returns the hall that the boss of the map keeps to, in pixels, or nil for a map without one
	GetHall() *geo.Box
}

// Passage is a place from which one comes to a passage of another map.
type Passage struct {
	ID string
	// Center is where it is, and Arrival where who comes from the other map through it stands, in pixels
	Center, Arrival Coords
	// ToMap and ToPassage are the other map and its passage, and ToName is the name of that map
	ToMap     MapType
	ToPassage string
	ToName    string
}

// Gate is a wall that can be opened.
type Gate struct {
	ID string
	// Corners are those of the rectangle that it closes, as those of a block, in pixels
	Corners []*geo.Point
	// Lever is the middle of the cell at which it is opened, in pixels, or nil for a gate that opens as the Boss falls
	Lever *Coords
	// Boss is what the game calls that boss, or "". The map does not know whether there is such a one
	Boss string
}

// Mark is a cell of the layout that is not a block.
type Mark struct {
	// Column and Row are the cell, which no other mark has
	Column, Row int
	// Center is the middle of the cell in pixels
	Center Coords
}

type BaseMap struct {
	Type              MapType
	IDPrefix          string
	Name              string
	Theme             string
	Objects           map[string]game_objects.GameObject
	orderedObjects    []game_objects.GameObject
	RespawnLocations  []*Coords
	CanvasSizeX       int32
	CanvasSizeY       int32
	OriginCoordinates *Coords
	// SizeX and SizeY are the size of the map, which a canvas that is smaller shows a part of
	SizeX, SizeY int32
	// layout has the rows of the layout, for the marks
	layout   []string
	passages []Passage
	gates    []Gate
	hall     *geo.Box
}

// NewBaseMap returns a map that fits on its canvas.
func NewBaseMap(name string, theme string, objects []game_objects.GameObject, respawnLocations []*Coords, canvasSizeX int32, canvasSizeY int32, originCoordinates *Coords) *BaseMap {
	// Convert slice of objects to map keyed by object ID
	objectMap := make(map[string]game_objects.GameObject)
	for _, obj := range objects {
		objectMap[obj.GetID()] = obj
	}

	return &BaseMap{
		Name:              name,
		Theme:             theme,
		Objects:           objectMap,
		orderedObjects:    append([]game_objects.GameObject(nil), objects...),
		RespawnLocations:  respawnLocations,
		CanvasSizeX:       canvasSizeX,
		CanvasSizeY:       canvasSizeY,
		OriginCoordinates: originCoordinates,
		SizeX:             canvasSizeX,
		SizeY:             canvasSizeY,
	}
}

func (m *BaseMap) GetSize() (int, int) {
	return int(m.SizeX), int(m.SizeY)
}

func (m *BaseMap) GetMarks(cell byte) []Mark {
	var marks []Mark
	for row, line := range m.layout {
		for column := range len(line) {
			if line[column] == cell {
				marks = append(marks, Mark{Column: column, Row: row, Center: cellCenter(column, row)})
			}
		}
	}
	return marks
}

// MarkID returns the ID of the object of a kind, such as an item, that a game puts at a cell of a map, with what
// Map.GetIDPrefix returns.
func MarkID(kind, idPrefix string, column, row int) string {
	return fmt.Sprintf("%s-%s%d-%d", kind, idPrefix, column, row)
}

// cellCenter returns the middle of a cell in pixels.
func cellCenter(column, row int) Coords {
	return Coords{X: (float64(column) + 0.5) * constants.BlockSizeUnitPixels, Y: (float64(row) + 0.5) * constants.BlockSizeUnitPixels}
}

func (m *BaseMap) GetPassages() []Passage {
	return m.passages
}

func (m *BaseMap) GetGates() []Gate {
	return m.gates
}

func (m *BaseMap) GetHall() *geo.Box {
	return m.hall
}

func (m *BaseMap) GetType() MapType {
	return m.Type
}

func (m *BaseMap) GetIDPrefix() string {
	return m.IDPrefix
}

func (m *BaseMap) GetName() string {
	return m.Name
}

func (m *BaseMap) GetTheme() string {
	return m.Theme
}

func (m *BaseMap) GetObjects() map[string]game_objects.GameObject {
	return m.Objects
}

func (m *BaseMap) GetOrderedObjects() []game_objects.GameObject {
	return m.orderedObjects
}

func (m *BaseMap) GetRespawnLocations() []*Coords {
	return m.RespawnLocations
}

func (m *BaseMap) GetCanvasSize() (int, int) {
	return int(m.CanvasSizeX), int(m.CanvasSizeY)
}

func (m *BaseMap) GetOriginCoordinates() *Coords {
	return m.OriginCoordinates
}
