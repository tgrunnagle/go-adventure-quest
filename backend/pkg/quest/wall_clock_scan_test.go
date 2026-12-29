package quest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestGameObjects_NoDirectWallClockUse keeps simulation code on the room's sim
// clock: no file of this package or of the engine's objects may read the wall clock directly, nor wait on
// or schedule by real time. Tests may: one measures how long searches take.
func TestGameObjects_NoDirectWallClockUse(t *testing.T) {
	t.Parallel()

	forbidden := map[string]bool{
		"Now": true, "Since": true, "Until": true, "AfterFunc": true,
		"Sleep": true, "After": true, "Tick": true, "NewTimer": true, "NewTicker": true,
	}

	var files []string
	for _, dir := range []string{".", "../engine/game_objects"} {
		found, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil {
			t.Fatalf("failed to list the files of %s: %v", dir, err)
		}
		found = slices.DeleteFunc(found, func(file string) bool { return strings.HasSuffix(file, "_test.go") })
		if len(found) == 0 {
			t.Fatalf("found no Go files to scan in %s", dir)
		}
		files = append(files, found...)
	}

	fset := token.NewFileSet()
	for _, file := range files {
		parsed, err := parser.ParseFile(fset, file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("failed to parse %s: %v", file, err)
		}

		// Find the name the file imports the time package under, if any.
		timeName := ""
		for _, imp := range parsed.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil || path != "time" {
				continue
			}
			timeName = "time"
			if imp.Name != nil {
				timeName = imp.Name.Name
			}
		}
		if timeName == "." {
			// A dot-import makes Now() and Since() bare identifiers this scan cannot attribute.
			t.Errorf("%s: dot-imports time; import it by name so the wall-clock scan can see its uses", file)
			continue
		}
		if timeName == "" || timeName == "_" {
			continue
		}

		ast.Inspect(parsed, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := selector.X.(*ast.Ident)
			if !ok || pkg.Name != timeName {
				return true
			}
			name := selector.Sel.Name
			if forbidden[name] {
				t.Errorf("%s: references time.%s; use the room's sim clock instead", fset.Position(selector.Pos()), name)
			}
			return true
		})
	}
}
