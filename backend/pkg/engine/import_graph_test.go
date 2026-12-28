package engine_test

import (
	"go/build"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	module      = "go-ws-server/"
	enginePath  = module + "pkg/engine"
	gamePath    = module + "pkg/game"
	questPath   = module + "pkg/quest"
	backendRoot = "../.."
)

// importsOf returns every package of this module that pkg imports, directly or not, from its code
// without the tests.
func importsOf(t *testing.T, pkg string) []string {
	t.Helper()
	var found []string
	var visit func(pkg string)
	visit = func(pkg string) {
		parsed, err := build.ImportDir(filepath.Join(backendRoot, strings.TrimPrefix(pkg, module)), 0)
		if err != nil {
			t.Fatalf("read the imports of %s: %v", pkg, err)
		}
		for _, imported := range parsed.Imports {
			if strings.HasPrefix(imported, module) && !slices.Contains(found, imported) {
				found = append(found, imported)
				visit(imported)
			}
		}
	}
	visit(pkg)
	return found
}

func isGame(pkg string) bool {
	for _, game := range []string{gamePath, questPath} {
		if pkg == game || strings.HasPrefix(pkg, game+"/") {
			return true
		}
	}
	return false
}

// The engine runs any game, so no package of it may need one. Its tests may: those of the server
// play the archery.
func TestEngine_DoesNotImportGame(t *testing.T) {
	t.Parallel()
	var packages []string
	err := filepath.WalkDir(".", func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if code, _ := filepath.Glob(filepath.Join(path, "*.go")); entry.IsDir() && len(code) > 0 {
			packages = append(packages, strings.TrimSuffix(enginePath+"/"+filepath.ToSlash(path), "/."))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// Else the test would show nothing
	for _, want := range []string{enginePath, enginePath + "/server"} {
		if !slices.Contains(packages, want) {
			t.Fatalf("found packages %v, want also %s", packages, want)
		}
	}
	if !slices.Contains(importsOf(t, enginePath+"/server"), enginePath) || !slices.ContainsFunc(importsOf(t, gamePath), func(pkg string) bool { return pkg == enginePath }) {
		t.Fatal("neither the server nor the game was found to import the seam")
	}

	for _, pkg := range packages {
		for _, imported := range importsOf(t, pkg) {
			if isGame(imported) {
				t.Errorf("%s imports %s", pkg, imported)
			}
		}
	}
}
