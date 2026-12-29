package game_maps

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// MapType names a map of a catalog: its metadata file without the extension.
type MapType string

// metadataExtension is the extension of the maps' metadata files.
const metadataExtension = ".json"

// Catalog holds the maps of a game: a metadata file for each, and the layout files they name.
type Catalog struct {
	files fs.FS
}

// NewCatalog returns the catalog of the maps in the top directory of files.
func NewCatalog(files fs.FS) *Catalog {
	return &Catalog{files: files}
}

// Load builds a new copy of a map.
func (c *Catalog) Load(mapType MapType) (*BaseMap, error) {
	metadata, err := c.readMetadata(string(mapType) + metadataExtension)
	if err != nil {
		return nil, err
	}
	layout, err := c.readLayout(metadata)
	if err != nil {
		return nil, err
	}
	return buildMap(metadata, layout), nil
}

// Metadata returns the metadata of every map, by their order (see MapMetadata.Order).
func (c *Catalog) Metadata() ([]*MapMetadata, error) {
	files, err := fs.ReadDir(c.files, ".")
	if err != nil {
		return nil, fmt.Errorf("failed to read the map directory: %w", err)
	}

	var all []*MapMetadata
	for _, file := range files {
		if file.IsDir() || path.Ext(file.Name()) != metadataExtension {
			continue
		}
		metadata, err := c.readMetadata(file.Name())
		if err != nil {
			return nil, err
		}
		all = append(all, metadata)
	}
	// The files come by name, which a stable sort keeps for maps of the same order
	slices.SortStableFunc(all, func(a, b *MapMetadata) int { return cmp.Compare(a.Order, b.Order) })
	return all, nil
}

// Has reports whether the catalog has a map of this name. Only a name that it lists is one, so
// no name can lead out of its directory.
func (c *Catalog) Has(name string) bool {
	names, err := c.Names()
	if err != nil {
		return false
	}
	for _, known := range names {
		if known == name {
			return true
		}
	}
	return false
}

// Names returns the names of the maps.
func (c *Catalog) Names() ([]string, error) {
	metadata, err := c.Metadata()
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(metadata))
	for _, md := range metadata {
		names = append(names, string(md.MapType))
	}
	return names, nil
}

// ViewLayout returns the part of a map's layout that the room shows: ViewSize.Y rows of
// ViewSize.X cells from the origin, each 'B' for a block or '.' for open space. A cell past the
// end of the layout is open.
func (c *Catalog) ViewLayout(md *MapMetadata) ([]string, error) {
	layout, err := c.readLayout(md)
	if err != nil {
		return nil, err
	}

	grid := layoutRows(layout)
	rows := make([]string, md.ViewSize.Y)
	for y := range rows {
		var row strings.Builder
		for x := 0; x < md.ViewSize.X; x++ {
			gridX, gridY := md.Origin.X+x, md.Origin.Y+y
			cell := byte('.')
			if gridY >= 0 && gridY < len(grid) && gridX >= 0 && gridX < len(grid[gridY]) && grid[gridY][gridX] == cellBlock {
				cell = cellBlock
			}
			row.WriteByte(cell)
		}
		rows[y] = row.String()
	}
	return rows, nil
}

func (c *Catalog) readMetadata(file string) (*MapMetadata, error) {
	data, err := fs.ReadFile(c.files, file)
	if err != nil {
		return nil, fmt.Errorf("failed to read map file: %w", err)
	}
	var metadata MapMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return nil, fmt.Errorf("failed to parse map file %s: %w", file, err)
	}
	metadata.MapType = MapType(strings.TrimSuffix(file, metadataExtension))
	return &metadata, nil
}

func (c *Catalog) readLayout(md *MapMetadata) (string, error) {
	data, err := fs.ReadFile(c.files, md.LayoutFile)
	if err != nil {
		return "", fmt.Errorf("failed to read layout file: %w", err)
	}
	return string(data), nil
}
