package game

import (
	"embed"
	"io/fs"

	"go-ws-server/pkg/engine/game_maps"
)

//go:embed maps
var mapFiles embed.FS

// MapDefault is the map of the game.
const MapDefault game_maps.MapType = "default"

// Maps are the maps of the game. Their files are part of the binary.
var Maps = newMaps()

func newMaps() *game_maps.Catalog {
	files, err := fs.Sub(mapFiles, "maps")
	if err != nil {
		panic(err) // Only for a path that is not valid, and it is a constant
	}
	return game_maps.NewCatalog(files)
}
